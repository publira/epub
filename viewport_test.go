// SPDX-License-Identifier: Apache-2.0

package epub_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/publira/epub"
)

func TestImagePageViewportsRoundTrip(t *testing.T) {
	const width, height = 24, 36
	for _, tc := range []struct {
		name      string
		explicit  bool
		imageSize []image.Point
	}{
		{"Mixed image dimensions", true, []image.Point{image.Pt(30, 20), image.Pt(18, 36), image.Pt(32, 45)}},
		{"Identical image and viewport dimensions", true, []image.Point{image.Pt(width, height), image.Pt(width, height), image.Pt(width, height)}},
		{"Legacy intrinsic viewports", false, []image.Point{image.Pt(30, 20), image.Pt(18, 36), image.Pt(32, 45)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := &epub.Document{
				Metadata:  epub.Metadata{Title: "Image page viewports"},
				Layout:    epub.LayoutPrePaginated,
				Direction: "rtl",
			}
			images := make([][]byte, len(tc.imageSize))
			for i, size := range tc.imageSize {
				images[i] = viewportTestPNG(t, size)
			}
			spreads := []string{"center", "right", "left"}
			for i := 1; i < len(images); i++ {
				r := bytes.NewReader(images[i])
				var page *epub.Page
				var err error
				if tc.explicit {
					page, _, err = doc.AddPageWithAssetViewport(r, r.Size(), width, height, spreads[i])
				} else {
					page, _, err = doc.AddPageWithAsset(r, r.Size(), spreads[i])
				}
				if err != nil {
					t.Fatal(err)
				}
				page.Title = fmt.Sprintf("Body page %d", i)
			}
			doc.Pages[0].Type = epub.PageTypeBodymatter

			r := bytes.NewReader(images[0])
			var cover *epub.Page
			var asset *epub.Asset
			var err error
			if tc.explicit {
				cover, asset, err = doc.SetCoverWithViewport(r, r.Size(), width, height)
			} else {
				cover, asset, err = doc.SetCover(r, r.Size())
			}
			if err != nil {
				t.Fatal(err)
			}
			cover.Title = "Front cover"
			if doc.Pages[0] != cover || doc.Metadata.CoverAssetID != asset.ID {
				t.Fatalf("cover page or image missing from document: %+v, %+v", doc.Pages[0], doc.Metadata)
			}

			wantSizes := tc.imageSize
			if tc.explicit {
				wantSizes = []image.Point{image.Pt(width, height), image.Pt(width, height), image.Pt(width, height)}
			}
			for i, page := range doc.Pages {
				checkViewportPage(t, page, i, wantSizes[i], spreads[i])
			}

			var out bytes.Buffer
			if err := epub.Encode(&out, doc); err != nil {
				t.Fatal(err)
			}
			z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
			if err != nil {
				t.Fatal(err)
			}
			opf := viewportTestEntry(t, z, "item/standard.opf")
			baseline := wantSizes[1]
			for _, want := range []string{
				fmt.Sprintf(`name="original-resolution" content="%dx%d"`, baseline.X, baseline.Y),
				fmt.Sprintf(`id="%s" href="image/%s.png" media-type="image/png" properties="cover-image"`, asset.ID, asset.ID),
				`page-progression-direction="rtl"`,
			} {
				if !strings.Contains(opf, want) {
					t.Errorf("OPF is missing %q", want)
				}
			}
			nav := viewportTestEntry(t, z, "item/nav.xhtml")
			for _, want := range []string{`epub:type="cover"`, "Front cover", "Body page 1", "Body page 2"} {
				if !strings.Contains(nav, want) {
					t.Errorf("navigation is missing %q", want)
				}
			}

			for i, page := range doc.Pages {
				wrapper := viewportTestEntry(t, z, page.Href)
				checkViewportWrapper(t, wrapper, wantSizes[i], tc.explicit)
			}

			decoded, err := epub.Decode(bytes.NewReader(out.Bytes()), int64(out.Len()))
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Layout != doc.Layout || decoded.Direction != doc.Direction ||
				decoded.Metadata.CoverAssetID != asset.ID || len(decoded.Pages) != len(doc.Pages) {
				t.Fatalf("decoded layout, direction, cover or page count differ: %+v", decoded)
			}
			for i, page := range decoded.Pages {
				checkViewportPage(t, page, i, wantSizes[i], spreads[i])
				if page.Type != doc.Pages[i].Type {
					t.Errorf("page %d type = %q, want %q", i, page.Type, doc.Pages[i].Type)
				}
			}
			refs, err := decoded.ExtractReferencedImagesFromSpine()
			if err != nil {
				t.Fatal(err)
			}
			if len(refs) != len(images) {
				t.Fatalf("extracted %d images, want %d", len(refs), len(images))
			}
			for i, ref := range refs {
				if ref.Page != decoded.Pages[i] || !bytes.Equal(readViewportTestAsset(t, ref.Asset), images[i]) {
					t.Errorf("extracted image %d has the wrong page or bytes", i)
				}
			}
		})
	}
}

func TestExplicitImageViewportLeavesCallerXHTMLIntact(t *testing.T) {
	const (
		href   = "item/xhtml/chapter.xhtml"
		source = `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Chapter</title><meta name="viewport" content="width=640, height=800"/></head><body><p>Original chapter</p></body></html>`
	)
	doc := &epub.Document{Layout: epub.LayoutPrePaginated, Metadata: epub.Metadata{Title: "Mixed content"}}
	r := bytes.NewReader(viewportTestPNG(t, image.Pt(18, 36)))
	if _, _, err := doc.AddPageWithAssetViewport(r, r.Size(), 1200, 1800, "right"); err != nil {
		t.Fatal(err)
	}
	page, err := doc.AddPage(640, 800, "left")
	if err != nil {
		t.Fatal(err)
	}
	page.AssetID, page.Href = "chapter", href
	doc.Assets[href] = &epub.Asset{
		ID:       page.AssetID,
		MimeType: "application/xhtml+xml",
		Size:     uint64(len(source)),
		Open:     func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(source)), nil },
	}

	var out bytes.Buffer
	if err := epub.Encode(&out, doc); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if got := viewportTestEntry(t, z, href); got != source {
		t.Errorf("custom XHTML changed: %s", got)
	}
}

func TestExplicitImageViewportValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		layout epub.LayoutType
		size   image.Point
		want   error
	}{
		{"Zero dimensions", epub.LayoutPrePaginated, image.Point{}, &epub.InvalidViewportDimensionsError{}},
		{"Negative width", epub.LayoutPrePaginated, image.Pt(-1, 12), &epub.InvalidViewportDimensionsError{}},
		{"Missing height", epub.LayoutPrePaginated, image.Pt(12, 0), &epub.InvalidViewportDimensionsError{}},
		{"Reflowable", epub.LayoutReflowable, image.Pt(12, 18), &epub.FixedLayoutRequiredError{}},
		{"Unknown layout", epub.LayoutUnknown, image.Pt(12, 18), &epub.FixedLayoutRequiredError{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := &epub.Document{Layout: tc.layout, Metadata: epub.Metadata{CoverAssetID: "existing"}}
			checkRejectedViewport(t, doc, tc.size, tc.want)
		})
	}
	if strconv.IntSize == 64 {
		t.Run("Dimensions exceed the portable limit", func(t *testing.T) {
			doc := &epub.Document{Layout: epub.LayoutPrePaginated, Metadata: epub.Metadata{CoverAssetID: "existing"}}
			tooLarge := int64(math.MaxInt32) + 1
			checkRejectedViewport(t, doc, image.Pt(int(tooLarge), 12), &epub.InvalidViewportDimensionsError{})
			checkRejectedViewport(t, doc, image.Pt(12, int(tooLarge)), &epub.InvalidViewportDimensionsError{})
		})
	}
}

func checkRejectedViewport(t *testing.T, doc *epub.Document, size image.Point, want error) {
	t.Helper()
	page, asset, pageErr := doc.AddPageWithAssetViewport(nil, 0, size.X, size.Y, "right")
	if page != nil || asset != nil {
		t.Fatal("invalid viewport returned a page or asset")
	}
	page, asset, coverErr := doc.SetCoverWithViewport(nil, 0, size.X, size.Y)
	if page != nil || asset != nil {
		t.Fatal("invalid cover viewport returned a page or asset")
	}
	for _, err := range []error{pageErr, coverErr} {
		if reflect.TypeOf(err) != reflect.TypeOf(want) {
			t.Errorf("viewport error = %v, want %T", err, want)
		}
		var dimensions *epub.InvalidViewportDimensionsError
		if errors.As(err, &dimensions) &&
			(!errors.Is(err, epub.ErrInvalidViewport) || image.Pt(dimensions.Width, dimensions.Height) != size) {
			t.Errorf("unexpected dimensions error: %v", err)
		}
	}
	if doc.Assets != nil || doc.Pages != nil || doc.Metadata.CoverAssetID != "existing" {
		t.Fatalf("failed viewport validation changed the document: %+v", doc)
	}
}

func checkViewportPage(t *testing.T, page *epub.Page, order int, size image.Point, spread string) {
	t.Helper()
	if page.Order != order || image.Pt(page.Width, page.Height) != size || page.Spread != spread {
		t.Errorf("page = %+v, want order %d, viewport %v and spread %q", page, order, size, spread)
	}
}

func checkViewportWrapper(t *testing.T, entry string, size image.Point, explicit bool) {
	t.Helper()
	var wrapper struct {
		Viewport struct {
			Content string `xml:"content,attr"`
		} `xml:"head>meta"`
		SVG struct {
			ViewBox string `xml:"viewBox,attr"`
			Image   struct {
				Width  int    `xml:"width,attr"`
				Height int    `xml:"height,attr"`
				Fit    string `xml:"preserveAspectRatio,attr"`
			} `xml:"image"`
		} `xml:"body>svg"`
	}
	if err := xml.Unmarshal([]byte(entry), &wrapper); err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("width=%d, height=%d", size.X, size.Y); wrapper.Viewport.Content != want {
		t.Errorf("XHTML viewport = %q, want %q", wrapper.Viewport.Content, want)
	}
	if want := fmt.Sprintf("0 0 %d %d", size.X, size.Y); wrapper.SVG.ViewBox != want {
		t.Errorf("SVG viewBox = %q, want %q", wrapper.SVG.ViewBox, want)
	}
	var fit string
	if explicit {
		fit = "xMidYMid meet"
	}
	img := wrapper.SVG.Image
	if image.Pt(img.Width, img.Height) != size || img.Fit != fit {
		t.Errorf("SVG image = %+v, want bounds %v and fit %q", img, size, fit)
	}
}

func viewportTestPNG(t *testing.T, size image.Point) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rectangle{Max: size})); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func viewportTestEntry(t *testing.T, z *zip.Reader, name string) string {
	t.Helper()
	b, err := fs.ReadFile(z, name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func readViewportTestAsset(t *testing.T, asset *epub.Asset) []byte {
	t.Helper()
	rc, err := asset.Open()
	if err != nil {
		t.Fatal(err)
	}
	b, readErr := io.ReadAll(rc)
	if err := errors.Join(readErr, rc.Close()); err != nil {
		t.Fatal(err)
	}
	return b
}
