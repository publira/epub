// SPDX-License-Identifier: Apache-2.0

package epub_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/publira/epub"
)

// markupEPUB builds a publication in which only the named file is larger than
// 1000 bytes. The page "page.xhtml" is 300 bytes and appears in the spine twice.
func markupEPUB(t testing.TB, layout, large string) *bytes.Reader {
	t.Helper()
	pad := func(name, body string) string {
		size := 300
		if name == large {
			size = 2000
		}
		return body + strings.Repeat(" ", max(0, size-len(body)))
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, file := range [][2]string{
		{"mimetype", "application/epub+zip"},
		{"META-INF/container.xml", `<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`},
		{"book.opf", `<package version="3.0"><metadata><meta property="rendition:layout">` + layout + `</meta></metadata>` +
			`<manifest>` +
			`<item id="nav" href="nav.xhtml" properties="nav" media-type="application/xhtml+xml"/>` +
			`<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>` +
			`<item id="page" href="page.xhtml" media-type="application/xhtml+xml"/>` +
			`<item id="image" href="image.png" media-type="image/png"/>` +
			`</manifest><spine toc="ncx"><itemref idref="page"/><itemref idref="page"/></spine></package>`},
		{"nav.xhtml", `<html/>`},
		{"toc.ncx", `<ncx/>`},
		{"page.xhtml", `<html><head><meta name="viewport" content="width=10, height=20"/></head></html>`},
		{"image.png", "image"},
	} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: file[0], Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, pad(file[0], file[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

func TestDecode_WithMaxMarkupFileSize(t *testing.T) {
	for _, tt := range []struct {
		layout, large string
		exceeded      bool
	}{
		{"pre-paginated", "mimetype", true},
		{"pre-paginated", "META-INF/container.xml", true},
		{"pre-paginated", "book.opf", true},
		{"pre-paginated", "nav.xhtml", true},
		{"pre-paginated", "toc.ncx", true},
		{"pre-paginated", "page.xhtml", true},
		{"pre-paginated", "image.png", false},
		{"pre-paginated", "", false},
		{"reflowable", "nav.xhtml", true},
		{"reflowable", "page.xhtml", false},
	} {
		t.Run(tt.layout+"/"+tt.large, func(t *testing.T) {
			data := markupEPUB(t, tt.layout, tt.large)
			for _, limit := range []int64{-1, 0, 2000} {
				if _, err := epub.Decode(data, data.Size(), epub.WithMaxMarkupFileSize(limit)); err != nil {
					t.Fatalf("limit %d: %v", limit, err)
				}
			}

			_, err := epub.Decode(data, data.Size(), epub.WithMaxMarkupFileSize(1999))
			if !tt.exceeded {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var decodeErr *epub.DecodeError
			if !errors.As(err, &decodeErr) || decodeErr.Rule != "max-markup-file-size" || decodeErr.Path != tt.large {
				t.Fatalf("error = %#v, want a DecodeError for %q", err, tt.large)
			}
			var limitErr *epub.MaxMarkupFileSizeExceededError
			if !errors.As(err, &limitErr) {
				t.Fatalf("error = %v, want MaxMarkupFileSizeExceededError", err)
			}
			if want := (epub.MaxMarkupFileSizeExceededError{Name: tt.large, Limit: 1999, Actual: 2000}); *limitErr != want {
				t.Fatalf("error = %+v, want %+v", *limitErr, want)
			}
		})
	}
}

func TestDecode_WithMaxSpineMarkupSize(t *testing.T) {
	// The page counts twice because two spine entries refer to it.
	data := markupEPUB(t, "pre-paginated", "")
	for _, limit := range []int64{-1, 0, 600} {
		if _, err := epub.Decode(data, data.Size(), epub.WithMaxSpineMarkupSize(limit)); err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
	}

	_, err := epub.Decode(data, data.Size(), epub.WithMaxSpineMarkupSize(599))
	var decodeErr *epub.DecodeError
	if !errors.As(err, &decodeErr) || decodeErr.Rule != "max-spine-markup-size" || decodeErr.Path != "page.xhtml" {
		t.Fatalf("error = %#v, want a DecodeError for the page", err)
	}
	var limitErr *epub.MaxSpineMarkupSizeExceededError
	if !errors.As(err, &limitErr) {
		t.Fatalf("error = %v, want MaxSpineMarkupSizeExceededError", err)
	}
	if want := (epub.MaxSpineMarkupSizeExceededError{Limit: 599, Actual: 600}); *limitErr != want {
		t.Fatalf("error = %+v, want %+v", *limitErr, want)
	}

	data = markupEPUB(t, "reflowable", "")
	if _, err := epub.Decode(data, data.Size(), epub.WithMaxSpineMarkupSize(1)); err != nil {
		t.Fatalf("reflowable: %v", err)
	}
}

// A page whose content does not match its checksum cannot be read without an
// error, so a limit error shows that Decode did not read it.
func TestDecode_ChecksMarkupLimitsBeforeReading(t *testing.T) {
	const viewport = `content="width=10, height=20"`
	for _, large := range []string{"nav.xhtml", "toc.ncx", "page.xhtml"} {
		t.Run(large, func(t *testing.T) {
			src := markupEPUB(t, "pre-paginated", large)
			raw := make([]byte, src.Size())
			if _, err := src.ReadAt(raw, 0); err != nil {
				t.Fatal(err)
			}
			raw = bytes.Replace(raw, []byte(viewport), []byte(strings.Replace(viewport, "10", "11", 1)), 1)
			data := bytes.NewReader(raw)

			if _, err := epub.Decode(data, data.Size()); !errors.Is(err, zip.ErrChecksum) {
				t.Fatalf("error without limits = %v, want %v", err, zip.ErrChecksum)
			}
			if _, err := epub.Decode(data, data.Size(), epub.WithMaxMarkupFileSize(1000)); !errors.Is(err, &epub.MaxMarkupFileSizeExceededError{}) {
				t.Fatalf("error = %v, want MaxMarkupFileSizeExceededError", err)
			}
			if _, err := epub.Decode(data, data.Size(), epub.WithMaxSpineMarkupSize(500)); !errors.Is(err, &epub.MaxSpineMarkupSizeExceededError{}) {
				t.Fatalf("error = %v, want MaxSpineMarkupSizeExceededError", err)
			}
		})
	}
}

func ExampleWithMaxMarkupFileSize() {
	epubData := minimalValidEPUB()

	_, err := epub.Decode(
		bytes.NewReader(epubData), int64(len(epubData)),
		epub.WithMaxMarkupFileSize(100),
		epub.WithMaxSpineMarkupSize(16<<20),
	)
	var tooLarge *epub.MaxMarkupFileSizeExceededError
	if errors.As(err, &tooLarge) {
		fmt.Println(tooLarge.Name, "exceeds", tooLarge.Limit, "bytes")
	}
	// Output:
	// META-INF/container.xml exceeds 100 bytes
}
