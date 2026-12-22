// SPDX-License-Identifier: Apache-2.0

package epub_test

import (
	"fmt"

	"github.com/publira/epub"
)

func ExampleDocument_AddCoverPageWithAsset() {
	doc := &epub.Document{Layout: epub.LayoutPrePaginated}

	body := exampleViewportImage(800, 1200)
	if _, _, err := doc.AddPageWithAsset(body, body.Size(), "right"); err != nil {
		fmt.Println(err)
		return
	}
	cover := exampleViewportImage(800, 1200)
	if _, _, err := doc.AddCoverPageWithAsset(cover, cover.Size(), "center"); err != nil {
		fmt.Println(err)
		return
	}

	for _, page := range doc.Pages {
		fmt.Println(page.Order, page.Type == epub.PageTypeCover)
	}
	// Output:
	// 0 false
	// 1 true
}
