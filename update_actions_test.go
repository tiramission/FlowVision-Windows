package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestUpdateDialogDismissButtonsClosePanel checks every close/cancel button in
// the update panel really closes it. Those clicks only change the app's
// updateOpen field, so without refresh the bound dialog signal stays true and
// the panel never goes away.
func TestUpdateDialogDismissButtonsClosePanel(t *testing.T) {
	cases := []struct {
		name   string
		phase  UpdatePhase
		button string
	}{
		{"checking", UpdateChecking, "取消"},
		{"available", UpdateAvailable, "稍后"},
		{"downloading", UpdateDownloading, "取消下载"},
		{"ready", UpdateReady, "稍后重启"},
		{"error", UpdateError, "关闭"},
		{"disabled", UpdateDisabled, "关闭"},
		{"current", UpdateCurrent, "关闭"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newViewTestApp()
			a.updateOpen = true
			a.updatePhase = tc.phase
			a.updateVersion = "1.20.0"
			a.updateNotes = "发布说明"
			a.updateErr = "测试错误"
			canceled := false
			a.updateCancel = func() { canceled = true }
			a.updateGen = 7

			tt := ui.NewTester(a.view, 1280, 800)
			if !tt.HasText("软件更新") {
				t.Fatalf("update dialog did not open: %q", tt.Texts())
			}
			if err := tt.Click(tc.button); err != nil {
				t.Fatalf("click %q: %v", tc.button, err)
			}
			tt.Frame()

			if a.updateOpen {
				t.Fatal("click left updateOpen true")
			}
			if tt.HasText("软件更新") {
				t.Fatalf("update dialog stayed visible: %q", tt.Texts())
			}
			if !canceled {
				t.Fatal("closing the update panel did not cancel the running update")
			}
			if a.updateGen <= 7 {
				t.Fatalf("update generation did not advance: %d", a.updateGen)
			}
			if a.updatePhase != UpdateIdle {
				t.Fatalf("update phase = %v, want idle", a.updatePhase)
			}
		})
	}
}

// TestUpdateVersionRowShowsResultDateAfterRefresh checks the row updates in
// place once the background check fills in updateDate. It is part of the
// dialog built before the check answers, so a plain if around the text would
// leave the date missing.
func TestUpdateVersionRowShowsResultDateAfterRefresh(t *testing.T) {
	a := newViewTestApp()
	a.updateOpen = true
	a.updatePhase = UpdateChecking
	tt := ui.NewTester(a.view, 1280, 800)
	const date = "2026-12-28"
	if tt.HasText(date) {
		t.Fatalf("date appeared before a result: %q", tt.Texts())
	}

	a.updatePhase = UpdateAvailable
	a.updateVersion = "1.20.0"
	a.updateDate = time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	refreshFrame(a, tt)
	if !tt.HasText(date) {
		t.Fatalf("version row did not show the result date: %q", tt.Texts())
	}
}
