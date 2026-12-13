// SPDX-License-Identifier: Apache-2.0

package epub_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/publira/epub"
)

func TestChapterTOCRoundTrip(t *testing.T) {
	for _, nested := range []bool{false, true} {
		name := "Flat"
		if nested {
			name = "Nested"
		}
		t.Run(name, func(t *testing.T) {
			book := chapterPublication(t)
			first := epub.TOCEntry{Title: "第一話 & <序>", Page: book.Pages[0]}
			last := epub.TOCEntry{Title: "Épilogue", Page: book.Pages[2]}
			book.TOC = []epub.TOCEntry{first, last, last}
			if nested {
				book.TOC = []epub.TOCEntry{{Title: "الفصل", Children: []epub.TOCEntry{first, last, last}}}
			}

			data := encodeChapterPublication(t, book, epub.WithLegacyTOC())
			got := decodePublication(t, data)
			checkChapterTOC(t, got.TOC, book.TOC, got.Pages)
			for i, page := range got.Pages {
				if page.AssetID != book.Pages[i].AssetID || page.Order != i {
					t.Fatalf("spine page %d changed: %+v", i, page)
				}
			}
			if got.Pages[1].Type != epub.PageTypeIndex {
				t.Fatal("chapter navigation changed the index landmark")
			}

			var ncx struct {
				Points []testNCXPoint `xml:"navMap>navPoint"`
			}
			if err := xml.Unmarshal(readNavigationEntry(t, data, "item/toc.ncx"), &ncx); err != nil {
				t.Fatal(err)
			}
			points := ncx.Points
			if nested {
				if len(points) != 1 || points[0].Title != "الفصل" || points[0].PlayOrder != 1 ||
					points[0].Content.Source != "xhtml/p-001.xhtml" {
					t.Fatalf("NCX heading = %+v", points)
				}
				points = points[0].Children
			}
			if len(points) != 3 || points[0].Title != first.Title || points[1].Title != last.Title ||
				points[1].Content.Source != "xhtml/p-003.xhtml" || points[1].PlayOrder != 2 ||
				points[2].PlayOrder != points[1].PlayOrder || points[2].ID == points[1].ID {
				t.Errorf("NCX chapter entries = %+v", points)
			}

			reencoded := encodeChapterPublication(t, got, epub.WithLegacyTOC())
			for _, name := range []string{"item/nav.xhtml", "item/toc.ncx"} {
				readNavigationEntry(t, reencoded, name)
			}
			again := decodePublication(t, reencoded)
			checkChapterTOC(t, again.TOC, book.TOC, again.Pages)
		})
	}
}

type testNCXPoint struct {
	ID      string `xml:"id,attr"`
	Title   string `xml:"navLabel>text"`
	Content struct {
		Source string `xml:"src,attr"`
	} `xml:"content"`
	PlayOrder int            `xml:"playOrder,attr"`
	Children  []testNCXPoint `xml:"navPoint"`
}

func TestEncodeDefaultChapterTOC(t *testing.T) {
	for _, toc := range [][]epub.TOCEntry{nil, {}} {
		book := chapterPublication(t)
		book.TOC = toc
		book.Pages[1].Title = "Named page"
		data := encodeChapterPublication(t, book, epub.WithLegacyTOC())
		got := decodePublication(t, data)
		want := []epub.TOCEntry{
			{Title: "Page 1", Page: book.Pages[0]},
			{Title: "Named page", Page: book.Pages[1]},
			{Title: "Page 3", Page: book.Pages[2]},
		}
		checkChapterTOC(t, got.TOC, want, got.Pages)
		ncx := readNavigationEntry(t, data, "item/toc.ncx")
		for _, entry := range want {
			if !bytes.Contains(ncx, []byte("<text>"+entry.Title+"</text>")) {
				t.Errorf("NCX missing automatic label %q", entry.Title)
			}
		}
	}
}

func TestEncodeInvalidChapterTOC(t *testing.T) {
	book := chapterPublication(t)
	first := epub.TOCEntry{Title: "First", Page: book.Pages[0]}
	last := epub.TOCEntry{Title: "Last", Page: book.Pages[2]}
	for _, tc := range []struct {
		name string
		toc  []epub.TOCEntry
	}{
		{"Missing page", []epub.TOCEntry{{Title: "Missing"}}},
		{"Outside spine", []epub.TOCEntry{{Title: "Unknown", Page: &epub.Page{AssetID: first.Page.AssetID}}}},
		{"Blank title", []epub.TOCEntry{{Title: " ", Page: first.Page}}},
		{"Out of order", []epub.TOCEntry{last, first}},
		{"Nested out of order", []epub.TOCEntry{{Title: last.Title, Page: last.Page, Children: []epub.TOCEntry{first}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			book.TOC = tc.toc
			checkInvalidChapterTOC(t, book)
		})
	}

	t.Run("Missing manifest asset", func(t *testing.T) {
		book.TOC = []epub.TOCEntry{first}
		delete(book.Assets, first.Page.Href)
		checkInvalidChapterTOC(t, book)
	})
}

func checkInvalidChapterTOC(t *testing.T, book *epub.Document) {
	t.Helper()
	var out bytes.Buffer
	err := epub.Encode(&out, book)
	var entryErr *epub.InvalidTOCError
	if !errors.Is(err, epub.ErrInvalidTOC) || !errors.As(err, &entryErr) || entryErr.Reason == "" {
		t.Errorf("Encode error = %v, want a descriptive InvalidTOCError", err)
	}
	if out.Len() != 0 {
		t.Errorf("Encode wrote %d bytes for an invalid TOC", out.Len())
	}
}

func TestDecodeChapterTOCLinks(t *testing.T) {
	book := chapterPublication(t)
	original := book.Pages[1].Href
	escaped := "item/xhtml/第二 話.xhtml"
	book.Assets[escaped] = book.Assets[original]
	delete(book.Assets, original)
	book.Pages[1].Href = escaped
	data := encodeChapterPublication(t, book)
	data = rewriteNavigationArchive(t, data, map[string]string{
		"item/nav.xhtml": `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:e="http://www.idpf.org/2007/ops"><body>
<nav e:type="landmarks"><ol><li><a e:type="index" href="./xhtml/第二%20話.xhtml">Index</a></li></ol></nav>
<nav e:type="toc"><ol>
<li><span><strong>Part</strong> one</span><ol>
<li><a href="xhtml/../xhtml/%E7%AC%AC%E4%BA%8C%20%E8%A9%B1.xhtml#%E7%AB%A0"><em>第二話</em> &amp; <img alt="notes" /></a></li>
<li><a href="xhtml/missing.xhtml">Missing leaf</a></li>
</ol></li>
<li><a href="https://example.org/chapter">External parent</a><ol>
<li><a href="xhtml/p-003.xhtml">Final chapter</a></li>
</ol></li>
</ol></nav></body></html>`,
	})
	want := []epub.TOCEntry{
		{Title: "Part one", Children: []epub.TOCEntry{{Title: "第二話 & notes", Page: book.Pages[1], Fragment: "章"}}},
		{Title: "External parent", Children: []epub.TOCEntry{{Title: "Final chapter", Page: book.Pages[2]}}},
	}
	got := decodePublication(t, data)
	checkChapterTOC(t, got.TOC, want, got.Pages)
	if got.Pages[1].Href != escaped || got.Pages[1].Type != epub.PageTypeIndex {
		t.Fatalf("decoded target page = %+v", got.Pages[1])
	}

	reencoded := encodeChapterPublication(t, got)
	again := decodePublication(t, reencoded)
	checkChapterTOC(t, again.TOC, want, again.Pages)
}

func TestDecodeChapterTOCFromNCX(t *testing.T) {
	book := chapterPublication(t)
	book.TOC = []epub.TOCEntry{{Title: "Chapter", Page: book.Pages[0], Children: []epub.TOCEntry{
		{Title: "Section", Page: book.Pages[2]},
	}}}
	data := encodeChapterPublication(t, book, epub.WithLegacyTOC())
	opf := strings.Replace(publicationOPF(t, data), ` properties="nav"`, "", 1)
	data = rewriteNavigationArchive(t, data, map[string]string{"item/standard.opf": opf})
	got := decodePublication(t, data)
	checkChapterTOC(t, got.TOC, book.TOC, got.Pages)
}

func TestReencodeNavigationDocumentInSpine(t *testing.T) {
	book := chapterPublication(t)
	book.Layout = epub.LayoutReflowable
	data := encodeChapterPublication(t, book)
	opf := strings.Replace(publicationOPF(t, data), "</spine>", `<itemref idref="nav"></itemref></spine>`, 1)
	originalNav := readNavigationEntry(t, data, "item/nav.xhtml")
	data = rewriteNavigationArchive(t, data, map[string]string{"item/standard.opf": opf})

	decoded := decodePublication(t, data)
	lastPage := decoded.Pages[len(decoded.Pages)-1]
	decoded.TOC = append(decoded.TOC, epub.TOCEntry{Title: "Contents page", Page: lastPage})
	reencoded := encodeChapterPublication(t, decoded)
	if got := readNavigationEntry(t, reencoded, "item/nav.xhtml"); !bytes.Equal(got, originalNav) {
		t.Fatal("original navigation document was changed as a spine page")
	}
	got := decodePublication(t, reencoded)
	checkChapterTOC(t, got.TOC, decoded.TOC, got.Pages)
}

func TestEncodeChapterTOCEPUBCheck(t *testing.T) {
	if os.Getenv("EPUB_RUN_EPUBCHECK") != "1" {
		t.Skip("set EPUB_RUN_EPUBCHECK=1 to validate with EPUBCheck")
	}
	book := chapterPublication(t)
	book.TOC = []epub.TOCEntry{
		{Title: "第一話 & <序>", Page: book.Pages[0]},
		{Title: "الفصل", Children: []epub.TOCEntry{
			{Title: "Épilogue", Page: book.Pages[2]},
			{Title: "Épilogue", Page: book.Pages[2]},
		}},
	}
	file := filepath.Join(t.TempDir(), "chapter-toc.epub")
	if err := os.WriteFile(file, encodeChapterPublication(t, book, epub.WithLegacyTOC()), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "./scripts/run-epubcheck.sh", file)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("EPUBCheck: %v\n%s", err, out)
	}
	t.Logf("%s", out)
}

func chapterPublication(t *testing.T) *epub.Document {
	t.Helper()
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	book := &epub.Document{
		Metadata: epub.Metadata{Title: "Collected chapters", Language: "ja"},
		Layout:   epub.LayoutPrePaginated,
	}
	for range 3 {
		if _, _, err := book.AddPageWithAsset(bytes.NewReader(picture.Bytes()), int64(picture.Len()), ""); err != nil {
			t.Fatal(err)
		}
	}
	book.Pages[1].Type = epub.PageTypeIndex
	return book
}

func encodeChapterPublication(t *testing.T, book *epub.Document, opts ...epub.EncodeOption) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := epub.Encode(&out, book, opts...); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func checkChapterTOC(t *testing.T, got, want []epub.TOCEntry, pages []*epub.Page) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("TOC = %+v, want %+v", got, want)
	}
	for i, entry := range want {
		var page *epub.Page
		if entry.Page != nil {
			page = pages[entry.Page.Order]
		}
		if got[i].Title != entry.Title || got[i].Page != page || got[i].Fragment != entry.Fragment {
			t.Errorf("TOC entry = %+v, want title %q, page %p and fragment %q", got[i], entry.Title, page, entry.Fragment)
		}
		checkChapterTOC(t, got[i].Children, entry.Children, pages)
	}
}

func readNavigationEntry(t *testing.T, data []byte, name string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var content []byte
	for _, file := range zr.File {
		if file.Name != name {
			continue
		}
		if content != nil {
			t.Fatalf("duplicate archive entry %q", name)
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err = io.ReadAll(rc)
		closeErr := rc.Close()
		if err != nil || closeErr != nil {
			t.Fatal(errors.Join(err, closeErr))
		}
	}
	if content == nil {
		t.Fatalf("missing archive entry %q", name)
	}
	return content
}

func rewriteNavigationArchive(t *testing.T, data []byte, replacements map[string]string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, file := range zr.File {
		if replacement, ok := replacements[file.Name]; ok {
			w, err := zw.Create(file.Name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(w, replacement); err != nil {
				t.Fatal(err)
			}
		} else if err := zw.Copy(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
