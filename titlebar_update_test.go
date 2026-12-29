package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTitleBarUpdateButtonStillOpensUpdater checks the title bar's update
// action stays reachable after changing its icon.
func TestTitleBarUpdateButtonStillOpensUpdater(t *testing.T) {
	a := newViewTestApp()
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("title bar update button is not clickable: %v", err)
	}
	tt.Frame()
	if !a.updateOpen {
		t.Fatal("title bar update button did not open the updater panel")
	}
}
