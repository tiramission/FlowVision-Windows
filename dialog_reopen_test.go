package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A dialog closes through its own open signal (Escape, a press outside) and
// opens again from the app setting the field: the two must stay in step, so a
// dialog dismissed once still opens the next time.
func TestDialogReopensAfterDismiss(t *testing.T) {
	a := newViewTestApp()
	a.openSettings()
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if !tt.HasText("外观") {
		t.Fatalf("settings dialog did not open at first: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.showSettings || a.settingsModalOpen {
		t.Fatalf("after escape: show=%v modal=%v", a.showSettings, a.settingsModalOpen)
	}
	a.openSettings()
	tt.Frame()
	if !tt.HasText("外观") {
		t.Fatalf("dialog did not open again: %q", tt.Texts())
	}
}

func TestRenameDialogCancelCloses(t *testing.T) {
	a := newViewTestApp()
	a.selectOnly("1")
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	a.beginRename()
	tt.Frame()
	if !tt.HasText("重命名") {
		t.Fatalf("rename dialog did not open: %q", tt.Texts())
	}
	a.renameOpen = false
	a.refresh()
	tt.Frame()
	if tt.HasText("扩展名不能修改。") {
		t.Fatalf("rename dialog did not close: %q", tt.Texts())
	}
	a.beginRename()
	tt.Frame()
	if !tt.HasText("扩展名不能修改。") {
		t.Fatalf("rename dialog did not reopen: %q", tt.Texts())
	}
}
