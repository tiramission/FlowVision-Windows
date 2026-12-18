package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// BreadcrumbsControl retains activation separately from Element styling.
type BreadcrumbsControl struct {
	Control
	changed bool
}

// Changed reports activation of an ancestor, even if chosen already held its index.
func (b *BreadcrumbsControl) Changed() bool { return b.changed }

// Breadcrumbs displays a path with interactive ancestors and a non-interactive
// final item. Activation writes the ancestor index to chosen; applications own
// navigation and the path itself.
//
// MyGo collapses the ancestors that do not fit behind an ellipsis button whose
// menu lists them, keeping the first and final items.
func Breadcrumbs(items []string, chosen *int) *BreadcrumbsControl {
	if chosen == nil {
		panic("components.Breadcrumbs: nil chosen")
	}
	b := &BreadcrumbsControl{}
	b.Element = ui.Breadcrumbs(items, func(i int) {
		*chosen = i
		b.changed = true
		Touch()
	}).Style(s.Width(s.Fill), s.MinWidth(0))
	return b
}
