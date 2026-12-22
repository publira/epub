// SPDX-License-Identifier: Apache-2.0

package epub

// Validator validates EPUB document and assets.
//
// Implementations reside in profile sub-packages such as
// [github.com/publira/epub/profile/ebpaj],
// [github.com/publira/epub/profile/kadokawa], and
// [github.com/publira/epub/profile/kindle].
//
// Every finding these implementations return has a type that identifies the
// broken rule through [errors.As]: [InvalidAssetPathError],
// [InvalidImageNameError], [ImageFileSizeTooLargeError],
// [ImagePixelCountExceededError], [ProgressiveJPEGNotAllowedError], or
// [XHTMLFileSizeTooLargeError]. Rely on these types to classify a finding. The
// message text can change between releases.
type Validator interface {
	ValidateDocument(doc *Document) []error
	ValidateAsset(href string, asset *Asset) []error
}

// ValidationWarningError represents a non-fatal validation issue.
// Validators may return *ValidationWarningError to signal the issue should be
// treated as a warning rather than a fatal error during Decode.
// During Encode preflight all errors (including non-warning) are treated
// as warnings.
type ValidationWarningError struct {
	// Message is the text of the warning. When it is empty, Error returns the
	// text of Err.
	Message string
	// Err identifies the broken rule. It is optional, and the validators in
	// the profile sub-packages always set it.
	Err error
}

func (w *ValidationWarningError) Error() string {
	if w.Message == "" && w.Err != nil {
		return w.Err.Error()
	}
	return w.Message
}

// Unwrap returns Err, so that [errors.As] finds the type of the broken rule.
func (w *ValidationWarningError) Unwrap() error { return w.Err }
