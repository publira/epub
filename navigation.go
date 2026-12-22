// SPDX-License-Identifier: Apache-2.0

package epub

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// TOCEntry is a chapter link or a heading in the [Document.TOC] tree.
// Titles must be nonblank and can repeat. A link's Page must be a pointer
// from [Document.Pages]. Links follow spine order in a depth-first walk,
// with multiple links to the same page allowed.
type TOCEntry struct {
	Title string
	// Page is the target. A nil Page with children creates an unlinked
	// heading in XHTML and uses the first descendant link in legacy NCX.
	Page *Page
	// Fragment is an optional identifier within Page, without the leading #.
	Fragment string
	Children []TOCEntry
}

type resolvedTOCEntry struct {
	title    string
	href     string
	fragment string
	children []resolvedTOCEntry
}

func resolveTOC(doc *Document, hrefsByID map[string]string) ([]resolvedTOCEntry, error) {
	if len(doc.TOC) == 0 {
		entries := make([]resolvedTOCEntry, 0, len(doc.Pages))
		for i, page := range doc.Pages {
			href := hrefsByID[page.AssetID]
			if href == "" {
				href = strings.TrimSpace(page.Href)
			}
			entries = append(entries, resolvedTOCEntry{title: pageNavigationTitle(page, i+1), href: href})
		}
		if len(entries) == 0 {
			return []resolvedTOCEntry{{title: "Start"}}, nil
		}
		return entries, nil
	}

	positions := make(map[*Page]int, len(doc.Pages))
	for i, page := range doc.Pages {
		if _, exists := positions[page]; !exists {
			positions[page] = i
		}
	}

	last := 0
	active := make(map[*TOCEntry]bool)
	var resolve func([]TOCEntry) ([]resolvedTOCEntry, error)
	resolve = func(entries []TOCEntry) ([]resolvedTOCEntry, error) {
		if len(entries) == 0 {
			return nil, nil
		}
		resolved := make([]resolvedTOCEntry, 0, len(entries))
		for i := range entries {
			entry := &entries[i]
			fail := func(reason string) ([]resolvedTOCEntry, error) {
				return nil, &InvalidTOCError{Title: entry.Title, Reason: reason}
			}
			if active[entry] {
				return fail("children form a cycle")
			}
			title := strings.TrimSpace(entry.Title)
			if title == "" {
				return fail("title is blank")
			}

			result := resolvedTOCEntry{title: title, fragment: entry.Fragment}
			if entry.Page == nil {
				if len(entry.Children) == 0 || entry.Fragment != "" {
					return fail("a link requires a target page")
				}
			} else {
				position, ok := positions[entry.Page]
				if !ok {
					return fail("target page is outside the spine")
				}
				result.href = hrefsByID[entry.Page.AssetID]
				if result.href == "" {
					return fail("target page has no unique manifest asset")
				}
				if position < last {
					return fail("target page is out of spine order")
				}
				last = position
			}

			active[entry] = true
			children, err := resolve(entry.Children)
			delete(active, entry)
			if err != nil {
				return nil, err
			}
			result.children = children
			resolved = append(resolved, result)
		}
		return resolved, nil
	}
	return resolve(doc.TOC)
}

// publicationLink constructs a URL relative to a document in the archive.
func publicationLink(from, to, fragment string) string {
	if to == "" {
		return "#"
	}
	rel, err := filepath.Rel(path.Dir(from), to)
	if err != nil {
		rel = to
	}
	ref := url.URL{Path: filepath.ToSlash(rel), Fragment: fragment}
	return ref.String()
}

func decodeTOC(doc *Document, files map[string]*zip.File, cfg decodeConfig, warn func(error)) ([]TOCEntry, error) {
	pages := make(map[string]*Page, len(doc.Pages))
	for _, page := range doc.Pages {
		if pages[page.Href] == nil {
			pages[page.Href] = page
		}
	}
	for _, source := range []struct {
		href string
		read func(io.Reader) ([]tocLink, error)
	}{
		{doc.sourceNav, readXHTMLTOC},
		{doc.sourceNCX, readNCXTOC},
	} {
		if source.href == "" {
			continue
		}
		if err := validateMarkupFileSize(files[source.href], source.href, cfg); err != nil {
			return nil, err
		}
		links, err := readTOCFile(files[source.href], source.read)
		if err != nil {
			warn(&UnreadableTOCError{Href: source.href, Err: err})
			continue
		}
		if entries := decodeTOCLinks(links, source.href, pages); len(entries) != 0 {
			return entries, nil
		}
	}
	return nil, nil
}

func readTOCFile(file *zip.File, read func(io.Reader) ([]tocLink, error)) ([]tocLink, error) {
	rc, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return read(rc)
}

type tocLink struct {
	title    string
	href     string
	children []tocLink
}

func decodeTOCLinks(links []tocLink, source string, pages map[string]*Page) []TOCEntry {
	var entries []TOCEntry
	for _, link := range links {
		children := decodeTOCLinks(link.children, source, pages)
		title := strings.TrimSpace(link.title)
		if title == "" {
			entries = append(entries, children...)
			continue
		}

		entry := TOCEntry{Title: title, Children: children}
		href, fragment := localPublicationTarget(source, link.href)
		if page := pages[href]; page != nil {
			entry.Page = page
			entry.Fragment = fragment
		}
		if entry.Page != nil || len(children) != 0 {
			entries = append(entries, entry)
		}
	}
	return entries
}

func localPublicationTarget(source, href string) (string, string) {
	href = strings.TrimSpace(href)
	ref, err := url.Parse(href)
	if err != nil || href == "" || ref.Scheme != "" || ref.Host != "" || strings.HasPrefix(href, "//") {
		return "", ""
	}
	target := source
	if ref.Path != "" {
		target = cleanOPFRef(path.Dir(source), ref.Path)
	}
	return target, ref.Fragment
}

type xhtmlTOCList struct {
	Items []xhtmlTOCItem `xml:"li"`
}

type xhtmlTOCItem struct {
	Anchor  *xhtmlTOCLabel `xml:"a"`
	Heading *xhtmlTOCLabel `xml:"span"`
	List    xhtmlTOCList   `xml:"ol"`
}

type xhtmlTOCLabel struct {
	href string
	text string
}

func (l *xhtmlTOCLabel) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	l.href = xmlAttrValue(start.Attr, "href")
	var text strings.Builder
	depth := 1
	for depth > 0 {
		token, err := d.Token()
		if err != nil {
			return err
		}
		switch node := token.(type) {
		case xml.StartElement:
			depth++
			if node.Name.Local == "img" {
				text.WriteString(xmlAttrValue(node.Attr, "alt"))
			}
		case xml.CharData:
			text.Write(node)
		case xml.EndElement:
			depth--
		}
	}
	l.text = text.String()
	return nil
}

func readXHTMLTOC(r io.Reader) ([]tocLink, error) {
	d := xml.NewDecoder(r)
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "nav" {
			continue
		}
		for _, attr := range start.Attr {
			if attr.Name.Local == "type" && attr.Name.Space == "http://www.idpf.org/2007/ops" &&
				slices.Contains(strings.Fields(attr.Value), "toc") {
				var nav struct {
					List xhtmlTOCList `xml:"ol"`
				}
				if err := d.DecodeElement(&nav, &start); err != nil {
					return nil, err
				}
				return xhtmlTOCLinks(nav.List.Items), nil
			}
		}
	}
}

func xhtmlTOCLinks(items []xhtmlTOCItem) []tocLink {
	links := make([]tocLink, 0, len(items))
	for _, item := range items {
		link := tocLink{children: xhtmlTOCLinks(item.List.Items)}
		switch {
		case item.Anchor != nil:
			link.title, link.href = item.Anchor.text, item.Anchor.href
		case item.Heading != nil:
			link.title = item.Heading.text
		}
		links = append(links, link)
	}
	return links
}

func readNCXTOC(r io.Reader) ([]tocLink, error) {
	var ncx struct {
		Map ncxNavMap `xml:"navMap"`
	}
	if err := xml.NewDecoder(r).Decode(&ncx); err != nil {
		return nil, err
	}
	return ncxTOCLinks(ncx.Map.NavPoints), nil
}

func ncxTOCLinks(points []ncxNavPoint) []tocLink {
	links := make([]tocLink, 0, len(points))
	for _, point := range points {
		links = append(links, tocLink{
			title:    point.NavLabel.Text,
			href:     point.Content.Src,
			children: ncxTOCLinks(point.Children),
		})
	}
	return links
}
