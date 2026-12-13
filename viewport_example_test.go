// SPDX-License-Identifier: Apache-2.0

package epub_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"

	"github.com/publira/epub"
)

func ExampleDocument_AddPageWithAssetViewport_uniformPages() {
	doc := &epub.Document{Layout: epub.LayoutPrePaginated}
	const width, height = 1200, 1800

	img := exampleViewportImage(800, 1000)
	page, _, err := doc.AddPageWithAssetViewport(img, img.Size(), width, height, "right")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%dx%d, %s\n", page.Width, page.Height, page.Spread)
	// Output:
	// 1200x1800, right
}

func ExampleDocument_SetCoverWithViewport_uniformCover() {
	doc := &epub.Document{Layout: epub.LayoutPrePaginated}
	const width, height = 1200, 1800

	body := exampleViewportImage(800, 1000)
	if _, _, err := doc.AddPageWithAssetViewport(body, body.Size(), width, height, "right"); err != nil {
		fmt.Println(err)
		return
	}
	img := exampleViewportImage(800, 800)
	if _, _, err := doc.SetCoverWithViewport(img, img.Size(), width, height); err != nil {
		fmt.Println(err)
		return
	}

	for _, page := range doc.Pages {
		fmt.Printf("%s: %dx%d\n", page.Spread, page.Width, page.Height)
	}
	// Output:
	// center: 1200x1800
	// right: 1200x1800
}

func exampleViewportImage(width, height int) *bytes.Reader {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		panic(err)
	}
	return bytes.NewReader(buf.Bytes())
}
