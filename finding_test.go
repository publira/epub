// SPDX-License-Identifier: Apache-2.0

package epub_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"slices"
	"testing"

	"github.com/publira/epub"
	"github.com/publira/epub/profile/ebpaj"
	"github.com/publira/epub/profile/kadokawa"
	"github.com/publira/epub/profile/kindle"
)

func is[E error](err error) bool {
	_, ok := errors.AsType[E](err)
	return ok
}

func jpegAsset(t *testing.T, width, height int, progressive bool) *epub.Asset {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height)), nil); err != nil {
		t.Fatal(err)
	}
	if progressive {
		// The validators look for the SOF2 marker anywhere in the file, and
		// image/jpeg cannot encode a progressive JPEG.
		buf.Write([]byte{0xFF, 0xC2})
	}
	return &epub.Asset{
		MimeType: "image/jpeg",
		Size:     uint64(buf.Len()),
		Open:     func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(buf.Bytes())), nil },
	}
}

func TestProfileFindingsHaveTypes(t *testing.T) {
	const imageHref = "item/image/p-001.jpg"
	largeImage := &epub.Asset{MimeType: "image/jpeg", Size: 6 << 20}
	largeXHTML := &epub.Asset{MimeType: "application/xhtml+xml", Size: 300 << 10}
	style := &epub.Asset{MimeType: "text/css"}
	const xhtmlMessage = "XHTML file item/xhtml/p-001.xhtml exceeds 256KB (300.0KB), may cause RS performance issues"
	const rootMessage = `asset path "style.css" must be under item/xhtml, item/image, or item/style`
	const otherMessage = `asset path "other/style.css" must be under item/xhtml, item/image, or item/style`
	const sizeMessage = `image "item/image/p-001.jpg" file size exceeds limit: 6291456 > 4194304 bytes`
	const pixelMessage = `image "item/image/p-001.jpg" pixel count exceeds limit: 4002000 > 4000000`
	const progressiveMessage = `image "item/image/p-001.jpg": progressive JPEG is not allowed`

	for _, tt := range []struct {
		name      string
		validator epub.Validator
		href      string
		asset     *epub.Asset
		is        func(error) bool
		warning   bool
		message   string
	}{
		{"ebpaj root asset", ebpaj.New(), "style.css", style, is[*epub.InvalidAssetPathError], false, rootMessage},
		{"ebpaj other directory", ebpaj.New(), "other/style.css", style, is[*epub.InvalidAssetPathError], false, otherMessage},
		{"ebpaj image name", ebpaj.New(), "item/image/cover.png", &epub.Asset{MimeType: "image/png"}, is[*epub.InvalidImageNameError], false, `image path "item/image/cover.png" must follow item/image/p-000.(jpg|png) format`},
		{"ebpaj image size", ebpaj.New(), imageHref, largeImage, is[*epub.ImageFileSizeTooLargeError], false, sizeMessage},
		{"ebpaj image pixels", ebpaj.New(), imageHref, jpegAsset(t, 2001, 2000, false), is[*epub.ImagePixelCountExceededError], false, pixelMessage},
		{"ebpaj progressive JPEG", ebpaj.New(), imageHref, jpegAsset(t, 2, 2, true), is[*epub.ProgressiveJPEGNotAllowedError], false, progressiveMessage},
		{"ebpaj XHTML size", ebpaj.New(), "item/xhtml/p-001.xhtml", largeXHTML, is[*epub.XHTMLFileSizeTooLargeError], true, xhtmlMessage},

		{"kadokawa root asset", kadokawa.New(), "style.css", style, is[*epub.InvalidAssetPathError], false, rootMessage},
		{"kadokawa other directory", kadokawa.New(), "other/style.css", style, is[*epub.InvalidAssetPathError], false, otherMessage},
		{"kadokawa image name", kadokawa.New(), "item/image/1.png", &epub.Asset{MimeType: "image/png"}, is[*epub.InvalidImageNameError], false, `image path "item/image/1.png" does not match KADOKAWA naming rules`},
		{"kadokawa image size", kadokawa.New(), imageHref, largeImage, is[*epub.ImageFileSizeTooLargeError], false, sizeMessage},
		{"kadokawa image pixels", kadokawa.New(), imageHref, jpegAsset(t, 2001, 2000, false), is[*epub.ImagePixelCountExceededError], false, pixelMessage},
		{"kadokawa progressive JPEG", kadokawa.New(), imageHref, jpegAsset(t, 2, 2, true), is[*epub.ProgressiveJPEGNotAllowedError], false, progressiveMessage},
		{"kadokawa XHTML size", kadokawa.New(), "item/xhtml/p-001.xhtml", largeXHTML, is[*epub.XHTMLFileSizeTooLargeError], true, xhtmlMessage},

		{"kindle image size", kindle.New(), imageHref, largeImage, is[*epub.ImageFileSizeTooLargeError], true, `image "item/image/p-001.jpg" file size 6.0MB exceeds Kindle 5.0MB limit`},
		{"kindle progressive JPEG", kindle.New(), imageHref, jpegAsset(t, 2, 2, true), is[*epub.ProgressiveJPEGNotAllowedError], true, `image "item/image/p-001.jpg" is a progressive JPEG, which is not supported by Kindle`},
		{"kindle XHTML size", kindle.New(), "item/xhtml/p-001.xhtml", largeXHTML, is[*epub.XHTMLFileSizeTooLargeError], true, xhtmlMessage},
	} {
		t.Run(tt.name, func(t *testing.T) {
			errs := tt.validator.ValidateAsset(tt.href, tt.asset)
			if len(errs) != 1 {
				t.Fatalf("findings = %v, want exactly one", errs)
			}
			if !tt.is(errs[0]) {
				t.Errorf("finding %T does not have the expected type", errs[0])
			}
			if got := is[*epub.ValidationWarningError](errs[0]); got != tt.warning {
				t.Errorf("warning = %t, want %t", got, tt.warning)
			}
			if got := errs[0].Error(); got != tt.message {
				t.Errorf("message = %q, want %q", got, tt.message)
			}
		})
	}
}

func archiveEPUB(t *testing.T, manifest, spine string, files ...[2]string) []byte {
	t.Helper()
	files = append([][2]string{
		{"mimetype", "application/epub+zip"},
		{"META-INF/container.xml", `<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`},
		{"book.opf", `<package version="3.0"><manifest>` + manifest + `</manifest>` + spine + `</package>`},
	}, files...)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, file := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: file[0], Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, file[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDecodeWarningErrors(t *testing.T) {
	const page = `<item id="page" href="page.xhtml" media-type="application/xhtml+xml"/>`
	const spine = `<spine><itemref idref="page"/></spine>`
	for _, tt := range []struct {
		name     string
		manifest string
		spine    string
		files    [][2]string
		is       func(error) bool
		message  string
	}{
		{
			"duplicate manifest ID", page + `<item id="page" href="other.xhtml" media-type="application/xhtml+xml"/>`, spine, nil,
			is[*epub.DuplicateManifestIDError], `duplicate manifest id "page": href "other.xhtml" ignored (already defined as "page.xhtml")`,
		},
		{
			"duplicate manifest href", page + `<item id="other" href="page.xhtml" media-type="application/xhtml+xml"/>`, spine, nil,
			is[*epub.DuplicateManifestHrefError], `duplicate manifest href "page.xhtml": id "other" ignored (already defined as "page")`,
		},
		{
			"undeclared file", page, spine, [][2]string{{"extra.txt", "extra"}},
			is[*epub.UndeclaredFileError], `archive file "extra.txt" is not declared in manifest`,
		},
		{
			"unreadable navigation document", page + `<item id="nav" href="nav.xhtml" properties="nav" media-type="application/xhtml+xml"/>`, spine,
			[][2]string{{"nav.xhtml", "<html><nav"}},
			is[*epub.UnreadableTOCError], `could not read table of contents in "nav.xhtml": XML syntax error on line 1: unexpected EOF`,
		},
		{
			"unreadable NCX", page + `<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>`, `<spine toc="ncx"><itemref idref="page"/></spine>`,
			[][2]string{{"toc.ncx", "<ncx"}},
			is[*epub.UnreadableTOCError], `could not read table of contents in "toc.ncx": XML syntax error on line 1: unexpected EOF`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data := archiveEPUB(t, tt.manifest, tt.spine, append([][2]string{{"page.xhtml", "<html/>"}}, tt.files...)...)
			doc, err := epub.Decode(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{tt.message}; !slices.Equal(doc.Warnings, want) {
				t.Fatalf("Warnings = %q, want %q", doc.Warnings, want)
			}
			if len(doc.WarningErrors) != 1 || !tt.is(doc.WarningErrors[0]) {
				t.Fatalf("WarningErrors = %#v, want one error of the expected type", doc.WarningErrors)
			}
			if got := doc.WarningErrors[0].Error(); got != tt.message {
				t.Fatalf("WarningErrors[0] = %q, want %q", got, tt.message)
			}
		})
	}
}

type documentFindings []error

func (v documentFindings) ValidateDocument(*epub.Document) []error   { return v }
func (v documentFindings) ValidateAsset(string, *epub.Asset) []error { return nil }

func TestDecodeWarningErrorsFromValidators(t *testing.T) {
	page := `<item id="page" href="page.xhtml" media-type="application/xhtml+xml"/>`
	data := archiveEPUB(t, page, `<spine><itemref idref="page"/></spine>`,
		[2]string{"page.xhtml", "<!--" + string(bytes.Repeat([]byte("a"), 300<<10)) + "--><html/>"},
		[2]string{"extra.txt", "extra"},
	)
	cause := errors.New("cause")
	repeated := &epub.ValidationWarningError{Message: "custom"}
	doc, err := epub.Decode(bytes.NewReader(data), int64(len(data)), epub.WithValidator(
		kindle.New(),
		documentFindings{repeated, repeated, &epub.ValidationWarningError{}, &epub.ValidationWarningError{Err: cause}},
	))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Warnings) != 4 || len(doc.WarningErrors) != 4 {
		t.Fatalf("Warnings = %q, WarningErrors = %v, want four entries each", doc.Warnings, doc.WarningErrors)
	}
	for i, err := range doc.WarningErrors {
		if err.Error() != doc.Warnings[i] {
			t.Errorf("WarningErrors[%d] = %q, want %q", i, err, doc.Warnings[i])
		}
	}
	if !is[*epub.UndeclaredFileError](doc.WarningErrors[0]) {
		t.Errorf("WarningErrors[0] = %#v, want an undeclared file", doc.WarningErrors[0])
	}
	if large, ok := errors.AsType[*epub.XHTMLFileSizeTooLargeError](doc.WarningErrors[1]); !ok || large.Href != "page.xhtml" || large.Limit != 256<<10 || large.Actual <= large.Limit {
		t.Errorf("WarningErrors[1] = %#v, want the XHTML size finding", doc.WarningErrors[1])
	}
	if !errors.Is(doc.WarningErrors[3], cause) || doc.Warnings[3] != "cause" {
		t.Errorf("WarningErrors[3] = %#v, want the wrapped cause", doc.WarningErrors[3])
	}
}

func TestDecodeReportsComplianceWarnings(t *testing.T) {
	const (
		pageHref     = "item/xhtml/p-001.xhtml"
		imageHref    = "item/image/p-001.jpg"
		xhtmlMessage = "XHTML file " + pageHref + " exceeds 256KB (300.0KB), may cause RS performance issues"
	)
	image, err := jpegAsset(t, 1, 1, true).Open()
	if err != nil {
		t.Fatal(err)
	}
	progressive, err := io.ReadAll(image)
	if err != nil {
		t.Fatal(err)
	}
	// Trailing bytes make the file exceed the size limit and leave it decodable.
	largeProgressive := string(progressive) + string(make([]byte, 6<<20-len(progressive)))
	largePage := "<html/>" + string(bytes.Repeat([]byte(" "), 300<<10-len("<html/>")))
	page := `<item id="page" href="` + pageHref + `" media-type="application/xhtml+xml"/>`
	spine := `<spine><itemref idref="page"/></spine>`

	for _, tt := range []struct {
		name     string
		level    epub.ComplianceLevel
		manifest string
		files    [][2]string
		want     map[string]func(error) bool
	}{
		{"flexible", epub.LevelFlexible, page, nil, nil},
		{"EBPAJ", epub.LevelEBPAJ, page, nil, map[string]func(error) bool{xhtmlMessage: is[*epub.XHTMLFileSizeTooLargeError]}},
		{"KADOKAWA", epub.LevelKADOKAWA, page, nil, map[string]func(error) bool{xhtmlMessage: is[*epub.XHTMLFileSizeTooLargeError]}},
		{
			"Kindle", epub.LevelKindle, page + `<item id="image" href="` + imageHref + `" media-type="image/jpeg"/>`,
			[][2]string{{imageHref, largeProgressive}},
			map[string]func(error) bool{
				xhtmlMessage: is[*epub.XHTMLFileSizeTooLargeError],
				`image "` + imageHref + `" file size 6.0MB exceeds Kindle 5.0MB limit`:              is[*epub.ImageFileSizeTooLargeError],
				`image "` + imageHref + `" is a progressive JPEG, which is not supported by Kindle`: is[*epub.ProgressiveJPEGNotAllowedError],
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := append([][2]string{{pageHref, largePage}, {"extra.txt", "extra"}}, tt.files...)
			data := archiveEPUB(t, tt.manifest, spine, files...)
			check := func(options ...epub.DecodeOption) {
				t.Helper()
				doc, err := epub.Decode(bytes.NewReader(data), int64(len(data)), options...)
				if err != nil {
					t.Fatal(err)
				}
				// The undeclared file adds one warning at every level.
				if want := len(tt.want) + 1; len(doc.Warnings) != want || len(doc.WarningErrors) != want {
					t.Fatalf("Warnings = %q, WarningErrors = %v, want %d entries each", doc.Warnings, doc.WarningErrors, want)
				}
				for message, matches := range tt.want {
					i := slices.Index(doc.Warnings, message)
					if i < 0 {
						t.Errorf("Warnings = %q, want %q", doc.Warnings, message)
						continue
					}
					if err := doc.WarningErrors[i]; err.Error() != message || !is[*epub.ValidationWarningError](err) || !matches(err) {
						t.Errorf("WarningErrors[%d] = %#v, want the finding of %q", i, err, message)
					}
				}
			}
			check(epub.WithCompliance(tt.level))
			if tt.level == epub.LevelKindle {
				// The profile validator reports the same findings, once.
				check(epub.WithCompliance(tt.level), epub.WithValidator(kindle.New()))
			}
		})
	}
}

func TestDecodeFatalProfileFindingHasType(t *testing.T) {
	page := `<item id="page" href="page.xhtml" media-type="application/xhtml+xml"/>`
	data := archiveEPUB(t, page, `<spine><itemref idref="page"/></spine>`, [2]string{"page.xhtml", "<html/>"})
	_, err := epub.Decode(bytes.NewReader(data), int64(len(data)), epub.WithValidator(ebpaj.New()))
	if !is[*epub.InvalidAssetPathError](err) {
		t.Fatalf("error = %v, want InvalidAssetPathError", err)
	}
}
