package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestShortcutWorks(t *testing.T) {
	hit := false
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Shortcut(ui.Ctrl, ui.KeyF, func() { hit = true })
			ui.Text("body")
		})
	}, 400, 200)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	if !hit {
		t.Fatal("shortcut did not fire")
	}
}
