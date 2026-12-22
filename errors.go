// SPDX-License-Identifier: Apache-2.0

package epub

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidMimeType is returned when the mimetype file is missing or has an invalid value.
	ErrInvalidMimeType = errors.New("mimetype must be 'application/epub+zip' and uncompressed")
	// ErrMimeTypeNotFirst is returned when mimetype is not the first ZIP entry.
	ErrMimeTypeNotFirst = errors.New("mimetype must be the first ZIP entry")
	// ErrContainerNotFound is returned when the container.xml file is missing.
	ErrContainerNotFound = errors.New("META-INF/container.xml not found")
	// ErrOPFNotFound is returned when OPF rootfile is missing.
	ErrOPFNotFound = errors.New("OPF rootfile not found")
	// ErrManifestMissing is returned when OPF manifest is not present.
	ErrManifestMissing = errors.New("OPF manifest is missing")
	// ErrSpineMissing is returned when OPF spine is not present.
	ErrSpineMissing = errors.New("OPF spine is missing")
	// ErrInvalidViewport is returned when viewport metadata cannot be parsed or explicit viewport dimensions are invalid.
	ErrInvalidViewport = errors.New("invalid viewport meta")
	// ErrAssetNotFound is returned when an asset cannot be resolved from the current document.
	ErrAssetNotFound = errors.New("asset not found")
	// ErrNilAsset is returned when asset receiver is nil.
	ErrNilAsset = errors.New("asset is nil")
	// ErrNilAssetOpen is returned when asset stream function is nil.
	ErrNilAssetOpen = errors.New("asset Open function is nil")
	// ErrNilDocument is returned when document receiver is nil.
	ErrNilDocument = errors.New("document is nil")
	// ErrNilPage is returned when page argument is nil.
	ErrNilPage = errors.New("page is nil")
	// ErrEmptyAssetID is returned when page asset id is empty.
	ErrEmptyAssetID = errors.New("asset id is empty")
	// ErrInvalidTOC is returned when an explicit table of contents cannot be encoded.
	ErrInvalidTOC = errors.New("invalid table of contents")
	// ErrInvalidSpread is returned when page spread is unsupported.
	ErrInvalidSpread = errors.New("spread must be one of left, right, center, none")
	// ErrEmptyAssetPath is returned when asset href/path is empty.
	ErrEmptyAssetPath = errors.New("asset href is empty")
	// ErrDuplicateAssetPath is returned when the same href/path is already registered.
	ErrDuplicateAssetPath = errors.New("asset href is already registered")
	// ErrDuplicateAssetID is returned when the same asset id is already registered.
	ErrDuplicateAssetID = errors.New("asset id is already registered")
	// ErrEmptyMimeType is returned when asset media type is empty.
	ErrEmptyMimeType = errors.New("asset mime type is empty")
	// ErrNilReaderAt is returned when io.ReaderAt source is nil.
	ErrNilReaderAt = errors.New("asset readerAt is nil")
	// ErrInvalidAssetSize is returned when asset size is negative.
	ErrInvalidAssetSize = errors.New("asset size must be >= 0")
	// ErrCannotInferAssetPath is returned when href is empty and mime type cannot be mapped to an extension.
	ErrCannotInferAssetPath = errors.New("cannot infer asset href from mime type")
	// ErrCannotInferAssetSize is returned when a ReaderAt length cannot be inferred.
	ErrCannotInferAssetSize = errors.New("cannot infer asset size from readerAt")

	errInvalidImageNaming     = errors.New("image path must follow item/image/p-000.(jpg|png) format")
	errInvalidDirectoryLayout = errors.New("asset path must be under item/xhtml, item/image, or item/style")
)

// InvalidViewportDimensionsError is returned when explicit viewport dimensions
// are outside the supported positive 32-bit range.
type InvalidViewportDimensionsError struct {
	Width  int
	Height int
}

func (e *InvalidViewportDimensionsError) Error() string {
	return fmt.Sprintf("invalid viewport dimensions %dx%d: each dimension must be between 1 and 2147483647", e.Width, e.Height)
}

func (e *InvalidViewportDimensionsError) Is(target error) bool {
	return target == ErrInvalidViewport
}

// FixedLayoutRequiredError is returned when an explicit viewport is requested
// for a document whose layout is not [LayoutPrePaginated].
type FixedLayoutRequiredError struct {
	Layout LayoutType
}

func (e *FixedLayoutRequiredError) Error() string {
	return fmt.Sprintf("an explicit viewport requires a pre-paginated document: got %s", e.Layout)
}

// InvalidTOCError describes an explicit table of contents entry that [Encode] rejected.
type InvalidTOCError struct {
	Title  string
	Reason string
}

func (e *InvalidTOCError) Error() string {
	return fmt.Sprintf("invalid table of contents entry %q: %s", e.Title, e.Reason)
}

func (e *InvalidTOCError) Is(target error) bool {
	return target == ErrInvalidTOC
}

// SpineUnknownIDRefError is returned when a spine itemref points to an unknown manifest ID.
type SpineUnknownIDRefError struct {
	IDRef string
}

func (e *SpineUnknownIDRefError) Error() string {
	if e == nil || e.IDRef == "" {
		return "spine itemref references unknown manifest id"
	}
	return fmt.Sprintf("spine itemref references unknown manifest id %q", e.IDRef)
}

func (e *SpineUnknownIDRefError) Is(target error) bool {
	_, ok := target.(*SpineUnknownIDRefError)
	return ok
}

// ManifestPhysicalMissingError is returned when a manifest item href does not exist in the ZIP.
type ManifestPhysicalMissingError struct {
	Href string
}

func (e *ManifestPhysicalMissingError) Error() string {
	if e == nil || e.Href == "" {
		return "manifest item href does not exist in ZIP"
	}
	return fmt.Sprintf("manifest item href %q does not exist in ZIP", e.Href)
}

func (e *ManifestPhysicalMissingError) Is(target error) bool {
	_, ok := target.(*ManifestPhysicalMissingError)
	return ok
}

// MaxAssetCountExceededError is returned when ZIP entry count exceeds configured limit.
type MaxAssetCountExceededError struct {
	Limit  int
	Actual int
}

func (e *MaxAssetCountExceededError) Error() string {
	if e == nil {
		return "zip entry count exceeds configured limit"
	}
	return fmt.Sprintf("zip entry count exceeds configured limit: actual=%d limit=%d", e.Actual, e.Limit)
}

func (e *MaxAssetCountExceededError) Is(target error) bool {
	_, ok := target.(*MaxAssetCountExceededError)
	return ok
}

// MaxTotalUncompressedSizeExceededError is returned when total ZIP uncompressed size exceeds configured limit.
type MaxTotalUncompressedSizeExceededError struct {
	Limit  int64
	Actual uint64
}

func (e *MaxTotalUncompressedSizeExceededError) Error() string {
	if e == nil {
		return "total uncompressed size exceeds configured limit"
	}
	return fmt.Sprintf("total uncompressed size exceeds configured limit: actual=%d limit=%d", e.Actual, e.Limit)
}

func (e *MaxTotalUncompressedSizeExceededError) Is(target error) bool {
	_, ok := target.(*MaxTotalUncompressedSizeExceededError)
	return ok
}

// MaxIndividualAssetSizeExceededError is returned when a ZIP entry uncompressed size exceeds configured limit.
type MaxIndividualAssetSizeExceededError struct {
	Name   string
	Limit  int64
	Actual uint64
}

func (e *MaxIndividualAssetSizeExceededError) Error() string {
	if e == nil {
		return "individual uncompressed size exceeds configured limit"
	}
	if e.Name == "" {
		return fmt.Sprintf("individual uncompressed size exceeds configured limit: actual=%d limit=%d", e.Actual, e.Limit)
	}
	return fmt.Sprintf("individual uncompressed size exceeds configured limit for %q: actual=%d limit=%d", e.Name, e.Actual, e.Limit)
}

func (e *MaxIndividualAssetSizeExceededError) Is(target error) bool {
	_, ok := target.(*MaxIndividualAssetSizeExceededError)
	return ok
}

// MaxMarkupFileSizeExceededError is returned when a file that [Decode] parses exceeds the configured limit.
type MaxMarkupFileSizeExceededError struct {
	Name   string
	Limit  int64
	Actual uint64
}

func (e *MaxMarkupFileSizeExceededError) Error() string {
	if e == nil {
		return "markup file size exceeds configured limit"
	}
	return fmt.Sprintf("markup file size exceeds configured limit for %q: actual=%d limit=%d", e.Name, e.Actual, e.Limit)
}

func (e *MaxMarkupFileSizeExceededError) Is(target error) bool {
	_, ok := target.(*MaxMarkupFileSizeExceededError)
	return ok
}

// MaxSpineMarkupSizeExceededError is returned when the page markup that [Decode] reads for the spine exceeds the configured limit.
type MaxSpineMarkupSizeExceededError struct {
	Limit  int64
	Actual uint64 // The total up to and including the page that exceeded the limit.
}

func (e *MaxSpineMarkupSizeExceededError) Error() string {
	if e == nil {
		return "total spine markup size exceeds configured limit"
	}
	return fmt.Sprintf("total spine markup size exceeds configured limit: actual=%d limit=%d", e.Actual, e.Limit)
}

func (e *MaxSpineMarkupSizeExceededError) Is(target error) bool {
	_, ok := target.(*MaxSpineMarkupSizeExceededError)
	return ok
}

// DecodeError represents an error that occurred during the decoding of an EPUB file, including the path where the error occurred and the underlying error.
type DecodeError struct {
	Path string
	Rule string
	Err  error
}

func (e *DecodeError) Error() string {
	if e.Rule != "" {
		return fmt.Sprintf("epub decode error at [%s] (%s): %v", e.Path, e.Rule, e.Err)
	}
	return fmt.Sprintf("epub decode error at [%s]: %v", e.Path, e.Err)
}

func (e *DecodeError) Unwrap() error { return e.Err }

// ImagePixelCountExceededError is returned when image pixel count exceeds the limit.
type ImagePixelCountExceededError struct {
	Href   string
	Limit  int64
	Actual int64
}

func (e *ImagePixelCountExceededError) Error() string {
	if e == nil || e.Href == "" {
		return "image pixel count exceeds limit"
	}
	return fmt.Sprintf("image %q pixel count exceeds limit: %d > %d", e.Href, e.Actual, e.Limit)
}

func (e *ImagePixelCountExceededError) Is(target error) bool {
	_, ok := target.(*ImagePixelCountExceededError)
	return ok
}

// ImageFileSizeTooLargeError is returned when image file size exceeds the limit.
type ImageFileSizeTooLargeError struct {
	Href   string
	Limit  int64
	Actual int64
}

func (e *ImageFileSizeTooLargeError) Error() string {
	if e == nil || e.Href == "" {
		return "image file size exceeds limit"
	}
	return fmt.Sprintf("image %q file size exceeds limit: %d > %d bytes", e.Href, e.Actual, e.Limit)
}

func (e *ImageFileSizeTooLargeError) Is(target error) bool {
	_, ok := target.(*ImageFileSizeTooLargeError)
	return ok
}

// ProgressiveJPEGNotAllowedError is returned when a progressive JPEG is detected.
type ProgressiveJPEGNotAllowedError struct {
	Href string
}

func (e *ProgressiveJPEGNotAllowedError) Error() string {
	if e == nil || e.Href == "" {
		return "progressive JPEG is not allowed"
	}
	return fmt.Sprintf("image %q: progressive JPEG is not allowed", e.Href)
}

func (e *ProgressiveJPEGNotAllowedError) Is(target error) bool {
	_, ok := target.(*ProgressiveJPEGNotAllowedError)
	return ok
}

// InvalidColorSpaceError is returned when image has invalid color space.
type InvalidColorSpaceError struct {
	Href     string
	Expected string
	Actual   string
}

func (e *InvalidColorSpaceError) Error() string {
	if e == nil || e.Href == "" {
		return "invalid color space"
	}
	return fmt.Sprintf("image %q has invalid color space: expected %s, got %s", e.Href, e.Expected, e.Actual)
}

func (e *InvalidColorSpaceError) Is(target error) bool {
	_, ok := target.(*InvalidColorSpaceError)
	return ok
}

// XHTMLFileSizeTooLargeError is returned when XHTML file size exceeds the limit.
type XHTMLFileSizeTooLargeError struct {
	Href   string
	Limit  int64
	Actual int64
}

func (e *XHTMLFileSizeTooLargeError) Error() string {
	if e == nil || e.Href == "" {
		return "XHTML file size exceeds limit"
	}
	return fmt.Sprintf("XHTML file %q size exceeds limit: %d > %d bytes", e.Href, e.Actual, e.Limit)
}

func (e *XHTMLFileSizeTooLargeError) Is(target error) bool {
	_, ok := target.(*XHTMLFileSizeTooLargeError)
	return ok
}

// InvalidAssetPathError is returned when an asset is outside the directories a profile allows.
type InvalidAssetPathError struct {
	Href string
}

func (e *InvalidAssetPathError) Error() string {
	if e == nil || e.Href == "" {
		return errInvalidDirectoryLayout.Error()
	}
	return fmt.Sprintf("asset path %q must be under item/xhtml, item/image, or item/style", e.Href)
}

func (e *InvalidAssetPathError) Is(target error) bool {
	_, ok := target.(*InvalidAssetPathError)
	return ok
}

// InvalidImageNameError is returned when an image path breaks the naming rules of a profile.
type InvalidImageNameError struct {
	Href   string
	Reason string // Completes the message after the path, such as "does not match the naming rules".
}

func (e *InvalidImageNameError) Error() string {
	if e == nil || e.Href == "" {
		return "invalid image name"
	}
	if e.Reason == "" {
		return fmt.Sprintf("image path %q does not match the naming rules", e.Href)
	}
	return fmt.Sprintf("image path %q %s", e.Href, e.Reason)
}

func (e *InvalidImageNameError) Is(target error) bool {
	_, ok := target.(*InvalidImageNameError)
	return ok
}

// DuplicateManifestIDError reports a manifest item that [Decode] ignored
// because an earlier item uses the same ID.
type DuplicateManifestIDError struct {
	ID          string
	Href        string // The ignored item.
	DefinedHref string // The item in use.
}

func (e *DuplicateManifestIDError) Error() string {
	return fmt.Sprintf("duplicate manifest id %q: href %q ignored (already defined as %q)", e.ID, e.Href, e.DefinedHref)
}

// DuplicateManifestHrefError reports a manifest item that [Decode] ignored
// because an earlier item refers to the same file.
type DuplicateManifestHrefError struct {
	Href      string
	ID        string // The ignored item.
	DefinedID string // The item in use.
}

func (e *DuplicateManifestHrefError) Error() string {
	return fmt.Sprintf("duplicate manifest href %q: id %q ignored (already defined as %q)", e.Href, e.ID, e.DefinedID)
}

// UndeclaredFileError reports a file in the archive that the manifest does not declare.
type UndeclaredFileError struct {
	Name string
}

func (e *UndeclaredFileError) Error() string {
	return fmt.Sprintf("archive file %q is not declared in manifest", e.Name)
}

// UnreadableTOCError reports a navigation document or NCX whose table of
// contents [Decode] could not read. Err holds the cause.
type UnreadableTOCError struct {
	Href string
	Err  error
}

func (e *UnreadableTOCError) Error() string {
	return fmt.Sprintf("could not read table of contents in %q: %v", e.Href, e.Err)
}

func (e *UnreadableTOCError) Unwrap() error { return e.Err }
