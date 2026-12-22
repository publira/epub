# epub

An EPUB parsing and generation library built around `io.ReaderAt` and `io.Writer`.

## Features

- Filesystem-independent: `Decode` takes `io.ReaderAt` plus archive size
- Fail-fast: returns `DecodeError` immediately on structural violations
- Memory efficient: on-demand stream access via `Asset.Open`
- Strict validation: EBPAJ/KADOKAWA-style naming and directory checks
- Fixed-layout image pages: SVG wrappers preserve page-fit across reading systems
- Structural semantics: cover, table of contents, bodymatter, index, and glossary landmarks

## Quick Start

Install:

```bash
go get github.com/publira/epub
```

```go
f, err := os.Open("book.epub")
if err != nil {
	log.Fatal(err)
}
defer f.Close()

st, err := f.Stat()
if err != nil {
	log.Fatal(err)
}

doc, err := epub.Decode(f, st.Size(), epub.WithCompliance(epub.LevelEBPAJ))
if err != nil {
	log.Fatal(err)
}

out, err := os.Create("out.epub")
if err != nil {
	log.Fatal(err)
}
defer out.Close()

if err := epub.Encode(out, doc); err != nil {
	log.Fatal(err)
}
```

For full API details and examples, see:

- https://pkg.go.dev/github.com/publira/epub

## Uniform fixed-layout image pages

Set the document layout to `epub.LayoutPrePaginated` and pass the same viewport
dimensions in pixels to `doc.AddPageWithAssetViewport` for each body page and
`doc.SetCoverWithViewport` for the cover. These methods center each image and
scale it to fit the viewport while keeping its aspect ratio. The EPUB stores
the original image bytes, and its publication resolution comes from the first
non-cover page with dimensions, or the cover in a cover-only publication.

The existing `doc.AddPageWithAsset` and `doc.SetCover` methods continue to use
the original image dimensions as the page viewport.

## Cover position

`doc.SetCover` and `doc.SetCoverWithViewport` move the cover to the front of the
spine. When your own page order places the cover elsewhere, add it in its turn
with `doc.AddCoverPageWithAsset` or `doc.AddCoverPageWithAssetViewport`. Both
mark the page as the cover and keep it where it was added.

## Chapter navigation

Set `Document.TOC` to add named chapter links to an image-based publication.
Use the pages returned by `AddPageWithAsset` as targets.

```go
doc.TOC = []epub.TOCEntry{
	{Title: "第一話", Page: firstPage},
	{Title: "第二話", Page: secondPage, Children: []epub.TOCEntry{
		{Title: "幕間", Page: interludePage},
	}},
}
```

List entries in spine order, including children before the next sibling.
Entries can share a title or target page. Titles are trimmed at their edges.
A nil page creates a heading if the entry has children. In legacy NCX, the
heading links to its first descendant target. An optional fragment identifies a
location within a target page. Encoding validates the page reference and spine
order and returns `ErrInvalidTOC` for invalid entries. Fragment identifiers are
passed through to the reading system.

An empty TOC generates the usual one-entry-per-page navigation. An explicit TOC
leaves both the spine and navigation landmarks as supplied by the document.
Use `WithLegacyTOC()` to include the same table of contents in NCX.

Decoding reads the EPUB navigation document first and falls back to the NCX
referenced by the spine if there are no usable XHTML entries. It preserves
labels, nesting, target pages, fragments, and source order. A missing, external,
or non-spine link is omitted if it has no usable children. If it has usable
children and a title, it becomes an unlinked heading.

## Classifying findings

Findings have types, so callers can choose their own message for each rule
without reading the English text. Rely on the types, since the message text can
change between releases.

- Every finding from a validator in `profile/*` matches one of
  `InvalidAssetPathError`, `InvalidImageNameError`, `ImageFileSizeTooLargeError`,
  `ImagePixelCountExceededError`, `ProgressiveJPEGNotAllowedError`, and
  `XHTMLFileSizeTooLargeError` with `errors.As`. A non-fatal finding also matches
  `ValidationWarningError`.
- `Document.WarningErrors` describes the entries of `Document.Warnings` in the
  same order, as `DuplicateManifestIDError`, `DuplicateManifestHrefError`,
  `UndeclaredFileError`, `UnreadableTOCError`, or the finding of a validator.

```go
for _, warning := range doc.WarningErrors {
	var undeclared *epub.UndeclaredFileError
	if errors.As(warning, &undeclared) {
		log.Printf("%s is missing from the manifest", undeclared.Name)
	}
}
```

## Limiting input size

`WithMaxAssetCount`, `WithMaxIndividualAssetSize`, and
`WithMaxTotalUncompressedSize` bound the whole archive, so they have to leave room
for images. Two more options bound the markup that `Decode` parses, which is
normally much smaller:

```go
doc, err := epub.Decode(f, size,
	epub.WithMaxIndividualAssetSize(64<<20),
	epub.WithMaxMarkupFileSize(1<<20),
	epub.WithMaxSpineMarkupSize(16<<20),
)
```

`WithMaxMarkupFileSize` applies to each parsed file, and `WithMaxSpineMarkupSize`
to the total page markup read for the spine. `Decode` returns
`MaxMarkupFileSizeExceededError` or `MaxSpineMarkupSizeExceededError` before it
reads the markup that exceeds a limit. It reads the pages of fixed-layout publications
only, so check `Asset.Size` before reading reflowable pages yourself or calling
`Document.ExtractReferencedImagesFromSpine`.

## Demo CLI

The CLI lives under [cmd/epub](cmd/epub) and has its own documentation:

- [cmd/epub/README.md](cmd/epub/README.md)

Quick build:

```bash
go build -o ./bin/epub ./cmd/epub
```

## EPUB specification validation

Validate a generated publication with the official W3C EPUBCheck tool:

```bash
./scripts/run-epubcheck.sh path/to/book.epub
```

The script caches EPUBCheck under `.tools/`. To run it locally, install Java 11 or
newer and make `java` available on your `PATH`. CI installs Java for EPUBCheck.

## License

Apache License 2.0
