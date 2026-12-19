package components

import "github.com/egoist/mygo/ui"

// Icon creates an SVG icon from a parsed asset or a named accessor such as
// lucide.Search (without calling it). Accessors run when the element is built;
// the asset package owns parsing and caching. A nil SVG or accessor produces
// an empty icon.
//
// Icons inherit text color and font size from their parent. Use Style to set
// explicit dimensions and Label to supply application-owned accessible text.
func Icon[T *ui.SVG | func() *ui.SVG](source T) ui.Element {
	var svg *ui.SVG
	switch value := any(source).(type) {
	case *ui.SVG:
		svg = value
	case func() *ui.SVG:
		if value != nil {
			svg = value()
		}
	}
	if svg == nil {
		return ui.Box()
	}
	return ui.Icon(svg)
}
