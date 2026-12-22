// SPDX-License-Identifier: Apache-2.0

package epub_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/publira/epub"
)

func TestAddCoverPageKeepsSpinePosition(t *testing.T) {
	for _, tt := range []struct {
		name          string
		addPage       func(*epub.Document) (*epub.Page, *epub.Asset, error)
		addCover      func(*epub.Document) (*epub.Page, *epub.Asset, error)
		width, height int
	}{
		{
			name: "image dimensions",
			addPage: func(doc *epub.Document) (*epub.Page, *epub.Asset, error) {
				img := exampleViewportImage(80, 100)
				return doc.AddPageWithAsset(img, img.Size(), "right")
			},
			addCover: func(doc *epub.Document) (*epub.Page, *epub.Asset, error) {
				img := exampleViewportImage(80, 100)
				return doc.AddCoverPageWithAsset(img, img.Size(), "left")
			},
			width: 80, height: 100,
		},
		{
			name: "explicit viewport",
			addPage: func(doc *epub.Document) (*epub.Page, *epub.Asset, error) {
				img := exampleViewportImage(80, 100)
				return doc.AddPageWithAssetViewport(img, img.Size(), 1200, 1800, "right")
			},
			addCover: func(doc *epub.Document) (*epub.Page, *epub.Asset, error) {
				img := exampleViewportImage(80, 100)
				return doc.AddCoverPageWithAssetViewport(img, img.Size(), 1200, 1800, "left")
			},
			width: 1200, height: 1800,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doc := &epub.Document{Metadata: epub.Metadata{Title: "Cover position"}, Layout: epub.LayoutPrePaginated}
			first, _, err := tt.addPage(doc)
			if err != nil {
				t.Fatal(err)
			}
			cover, asset, err := tt.addCover(doc)
			if err != nil {
				t.Fatal(err)
			}
			last, _, err := tt.addPage(doc)
			if err != nil {
				t.Fatal(err)
			}

			want := []*epub.Page{first, cover, last}
			if len(doc.Pages) != len(want) {
				t.Fatalf("got %d pages, want %d", len(doc.Pages), len(want))
			}
			for i, page := range want {
				if doc.Pages[i] != page || page.Order != i {
					t.Errorf("page %d is out of place: %+v", i, doc.Pages[i])
				}
			}
			if doc.Metadata.CoverAssetID != asset.ID {
				t.Errorf("CoverAssetID = %q, want %q", doc.Metadata.CoverAssetID, asset.ID)
			}

			var out bytes.Buffer
			if err := epub.Encode(&out, doc); err != nil {
				t.Fatal(err)
			}
			decoded, err := epub.Decode(bytes.NewReader(out.Bytes()), int64(out.Len()))
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Metadata.CoverAssetID != asset.ID {
				t.Errorf("decoded CoverAssetID = %q, want %q", decoded.Metadata.CoverAssetID, asset.ID)
			}
			if len(decoded.Pages) != len(want) {
				t.Fatalf("decoded %d pages, want %d", len(decoded.Pages), len(want))
			}
			for i, page := range decoded.Pages {
				if page.Href != want[i].Href || page.Order != i || (page.Type == epub.PageTypeCover) != (i == 1) {
					t.Errorf("decoded page %d = %+v, want %+v", i, page, want[i])
				}
			}
			if got := decoded.Pages[1]; got.Width != tt.width || got.Height != tt.height || got.Spread != "left" {
				t.Errorf("decoded cover = %dx%d %s, want %dx%d left", got.Width, got.Height, got.Spread, tt.width, tt.height)
			}
		})
	}
}

func TestAddCoverPageErrorsLeaveDocumentUnchanged(t *testing.T) {
	img := exampleViewportImage(80, 100)
	doc := &epub.Document{Layout: epub.LayoutPrePaginated}
	if _, _, err := doc.AddCoverPageWithAsset(img, img.Size(), "top"); !errors.Is(err, epub.ErrInvalidSpread) {
		t.Errorf("invalid spread: %v, want %v", err, epub.ErrInvalidSpread)
	}
	if _, _, err := doc.AddCoverPageWithAssetViewport(img, img.Size(), 0, 1800, "center"); !errors.Is(err, epub.ErrInvalidViewport) {
		t.Errorf("invalid viewport: %v, want %v", err, epub.ErrInvalidViewport)
	}
	if len(doc.Pages) != 0 || len(doc.Assets) != 0 || doc.Metadata.CoverAssetID != "" {
		t.Errorf("document changed: %+v", doc)
	}
}
