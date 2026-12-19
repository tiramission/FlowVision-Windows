package components

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// localization holds the text of component internals in the language the
// window shows. It carries only the small set of words the components this
// application keeps actually read.
type localization struct {
	Minimum                   string
	Maximum                   string
	Settings                  string
	SearchSettings            string
	SearchSettingsPlaceholder string
	SettingsCategory          string
	SearchResults             string
	NoSettings                string
	CloseSettings             string
}

func localized() localization {
	c := ui.Current()
	zh := c.Locale() == "" || c.Locale() == "zh" || len(c.Locale()) >= 2 && c.Locale()[:2] == "zh"
	if !zh {
		return localization{
			Minimum:                   "Minimum",
			Maximum:                   "Maximum",
			Settings:                  "Settings",
			SearchSettings:            "Search settings",
			SearchSettingsPlaceholder: "Search settings",
			SettingsCategory:          "Category",
			SearchResults:             "Results",
			NoSettings:                "No settings found",
			CloseSettings:             "Close settings",
		}
	}
	return localization{
		Minimum:                   "最小值",
		Maximum:                   "最大值",
		Settings:                  "设置",
		SearchSettings:            "搜索设置",
		SearchSettingsPlaceholder: "搜索设置",
		SettingsCategory:          "分类",
		SearchResults:             "搜索结果",
		NoSettings:                "没有匹配的设置",
		CloseSettings:             "关闭设置",
	}
}

// numberAction names a numeric editor's "adjust", "increase" or "decrease"
// control after the application-supplied field label.
func (l localization) numberAction(action, label string) string {
	switch action {
	case "adjust":
		return "调整" + label
	case "increase":
		return "增加" + label
	default:
		return "减少" + label
	}
}

// holdHint describes how to complete a hold of d, rounded to a tenth of a
// second.
func (l localization) holdHint(d time.Duration) string {
	return fmt.Sprintf("按住 %.1f 秒确认", d.Seconds())
}
