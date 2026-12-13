// SPDX-License-Identifier: Apache-2.0

package epub_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"log"

	"github.com/publira/epub"
)

func ExampleTOCEntry_chapters() {
	doc := &epub.Document{
		Metadata: epub.Metadata{Title: "Collected stories", Language: "ja"},
		Layout:   epub.LayoutPrePaginated,
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		log.Fatal(err)
	}
	addPage := func() *epub.Page {
		page, _, err := doc.AddPageWithAsset(bytes.NewReader(picture.Bytes()), int64(picture.Len()), "")
		if err != nil {
			log.Fatal(err)
		}
		return page
	}
	first := addPage()
	addPage()
	second := addPage()

	doc.TOC = []epub.TOCEntry{
		{Title: "第一話", Page: first},
		{Title: "第二話", Page: second},
	}
	var book bytes.Buffer
	if err := epub.Encode(&book, doc); err != nil {
		log.Fatal(err)
	}

	got, err := epub.Decode(bytes.NewReader(book.Bytes()), int64(book.Len()))
	if err != nil {
		log.Fatal(err)
	}
	for _, entry := range got.TOC {
		fmt.Printf("%s starts on page %d\n", entry.Title, entry.Page.Order+1)
	}
	// Output:
	// 第一話 starts on page 1
	// 第二話 starts on page 3
}
