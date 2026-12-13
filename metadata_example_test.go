// SPDX-License-Identifier: Apache-2.0

package epub_test

import (
	"fmt"

	"github.com/publira/epub"
)

func ExampleMetadata_bibliographic() {
	doc := &epub.Document{
		Metadata: epub.Metadata{
			Title:           "An Atlas of the Coast",
			Language:        "en",
			Publishers:      []string{"Harbor Press"},
			Descriptions:    []string{"An illustrated guide to the coast."},
			Subjects:        []string{"Coasts", "Cartography"},
			Rights:          []string{"CC BY 4.0"},
			Contributors:    []string{"Alex Rivera"},
			PublicationDate: "2026-12",
		},
	}
	fmt.Println(doc.Metadata.Publishers[0], doc.Metadata.PublicationDate)
	// Output: Harbor Press 2026-12
}
