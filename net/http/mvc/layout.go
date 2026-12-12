package mvc

import (
	"path"

	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
)

// NewLayout configures the full-page and partial layout files.
//
// Each view parses its layout first, any additional template files in the given
// order, and the view file last. This lets views override named template
// definitions from earlier files. All paths refer to the configured filesystem.
func NewLayout(full, partial string, templates ...string) *Layout {
	return &Layout{full: full, partial: partial, templates: slices.Clone(templates)}
}

// Layout defines the base templates used to render full and partial views.
type Layout struct {
	full      string
	partial   string
	templates []string
}

// Full returns the configured full layout template name/path.
func (l *Layout) Full() string {
	return l.full
}

// Partial returns the configured partial layout template name/path.
func (l *Layout) Partial() string {
	return l.partial
}

// FullName returns the base file name of the full layout template.
func (l *Layout) FullName() string {
	return l.name(l.full)
}

// PartialName returns the base file name of the partial layout template.
func (l *Layout) PartialName() string {
	return l.name(l.partial)
}

// IsValid reports whether l is non-nil and both layout template names are set.
//
// MVC is considered "defined" only when a filesystem is registered and the layout is valid.
func (l *Layout) IsValid() bool {
	if l == nil {
		return false
	}

	return !strings.IsEmpty(l.full) && !strings.IsEmpty(l.partial)
}

func (l *Layout) name(name string) string {
	return path.Base(name)
}
