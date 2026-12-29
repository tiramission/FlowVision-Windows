package main

import (
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestViewerImmersiveTopBarStaysClickable guards the paint order of the
// floating header: it sits over the canvas, so it must be built after the
// canvas or the opaque picture covers it.
func TestViewerImmersiveTopBarStaysClickable(t *testing.T) {
	a := newViewerGestureApp(t)
	defer a.closeViewer()
	a.viewer.ChromeVisible = true
	tt := ui.NewTester(a.view, 900, 700)
	tt.Frame()
	r, ok := tt.Find("关闭查看器 (Esc)")
	if !ok {
		t.Fatal("immersive top bar was not built while ChromeVisible is true")
	}
	if r.Y < 0 || r.Y+r.H > 50 {
		t.Fatalf("close button bounds %+v are outside the floating top bar", r)
	}
	if err := tt.Click("关闭查看器 (Esc)"); err != nil {
		t.Fatalf("immersive top bar is covered by the canvas: %v", err)
	}
	tt.Frame()
	if a.viewer.Open {
		t.Fatal("close button in the immersive top bar did not close the viewer")
	}
}

// testGIFPlayer builds a two-frame GIF decoder player used by viewer tests.
func testGIFPlayer(t *testing.T) (*ui.VideoPlayer, []byte) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "clip.gif")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	palette := color.Palette{color.RGBA{20, 20, 20, 255}, color.RGBA{230, 80, 70, 255}}
	frames := make([]*image.Paletted, 0, 2)
	for _, c := range []color.Color{palette[0], palette[1]} {
		frame := image.NewPaletted(image.Rect(0, 0, 2, 2), palette)
		for i := range frame.Pix {
			if c == palette[1] {
				frame.Pix[i] = 1
			}
		}
		frames = append(frames, frame)
	}
	if err := gif.EncodeAll(f, &gif.GIF{Image: frames, Delay: []int{10, 10}, LoopCount: 0}); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	decoder, err := ui.NewGIFDecoder(data)
	if err != nil {
		t.Fatal(err)
	}
	player, err := ui.NewVideoPlayer(decoder)
	if err != nil {
		t.Fatal(err)
	}
	return player, data
}

// TestViewerVideoAttachesPlayerArrivingAfterBuild guards the async video open:
// the viewer is already on screen when Media Foundation finishes opening, so
// the video surface must be mounted in its own reactive branch instead of only
// being created when the viewer shape was first built.
func TestViewerVideoAttachesPlayerArrivingAfterBuild(t *testing.T) {
	a := newViewTestApp()
	player, data := testGIFPlayer(t)
	defer player.Close()
	item := &Item{ID: "v", Name: "clip.gif", Kind: "video", Size: int64(len(data)), W: 2, H: 2}
	tab := a.tab()
	tab.All = []*Item{item}
	tab.Items = tab.All
	a.viewer = Viewer{
		Open:          true,
		Item:          item,
		Index:         0,
		Immersive:     true,
		CursorVisible: true,
		CursorUntil:   time.Now().Add(viewerCursorIdle),
	}
	defer a.closeViewer()
	tt := ui.NewTester(a.view, 900, 700)
	tt.Frame()
	tt.Frame()
	// Deliver the player the way loadViewerMedia's background open does.
	a.settings.PlayVideo = true
	a.viewer.Player = player
	player.Play()
	refreshFrame(a, tt)
	tt.Advance(250 * time.Millisecond)
	if pos := player.Position(); pos <= 0 {
		t.Fatalf("video position = %v after the player arrived, want > 0 (no video surface attached)", pos)
	}
}

// TestViewerVideoControlsDrivePlayer guards the transport row that appears
// when the video player arrives after the viewer was built: it must mount,
// react to play/pause and mute, and seek through its controls.
func TestViewerVideoControlsDrivePlayer(t *testing.T) {
	a := newViewTestApp()
	player, data := testGIFPlayer(t)
	defer player.Close()
	item := &Item{ID: "v", Name: "clip.gif", Kind: "video", Size: int64(len(data)), W: 2, H: 2}
	tab := a.tab()
	tab.All = []*Item{item}
	tab.Items = tab.All
	a.settings.PlayVideo = true
	a.viewer = Viewer{
		Open:          true,
		Item:          item,
		Index:         0,
		Immersive:     true,
		ChromeVisible: true,
		CursorVisible: true,
		CursorUntil:   time.Now().Add(viewerCursorIdle),
	}
	defer a.closeViewer()
	tt := ui.NewTester(a.view, 900, 700)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("暂停 (Space)"); ok {
		t.Fatal("video controls appeared before the player arrived")
	}
	// The background open finishes after the viewer was built.
	a.viewer.Player = player
	player.Play()
	refreshFrame(a, tt)
	for _, label := range []string{"暂停 (Space)", "后退 10 秒 (J)", "前进 10 秒 (L)", "播放进度", "1×", "静音 (M)", "循环播放"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("video control %q is missing from the footer", label)
		}
	}
	if err := tt.Click("暂停 (Space)"); err != nil {
		t.Fatalf("pause button: %v", err)
	}
	refreshFrame(a, tt)
	if player.Playing() {
		t.Fatal("pause button did not pause the video")
	}
	if _, ok := tt.Find("播放 (Space)"); !ok {
		t.Fatal("play button did not replace the pause button after pausing")
	}
	seek, ok := tt.Find("播放进度")
	if !ok || seek.W <= 0 {
		t.Fatalf("progress slider bounds = %+v, ok=%v", seek, ok)
	}
	tt.Drag(
		ui.Point{X: seek.X + seek.W*0.2, Y: seek.Y + seek.H/2},
		ui.Point{X: seek.X + seek.W*0.8, Y: seek.Y + seek.H/2},
	)
	refreshFrame(a, tt)
	if pos := player.Position(); pos < 100*time.Millisecond {
		t.Fatalf("dragging the progress slider left video at %v, want >= 100ms", pos)
	}
	if err := tt.Click("播放 (Space)"); err != nil {
		t.Fatalf("play button: %v", err)
	}
	refreshFrame(a, tt)
	if !player.Playing() {
		t.Fatal("play button did not resume the video")
	}
	if err := tt.Click("静音 (M)"); err != nil {
		t.Fatalf("mute button: %v", err)
	}
	refreshFrame(a, tt)
	if !player.Muted() {
		t.Fatal("mute button did not mute the video")
	}
	if _, ok := tt.Find("取消静音 (M)"); !ok {
		t.Fatal("mute button did not switch to its unmute state")
	}
	if err := tt.Click("1×"); err != nil {
		t.Fatalf("speed button: %v", err)
	}
	refreshFrame(a, tt)
	if player.Rate() == 1 {
		t.Fatal("speed button did not cycle the playback rate")
	}
	if _, ok := tt.Find("1.25×"); !ok {
		t.Fatal("speed button did not show the new rate")
	}
	if err := tt.Click("前进 10 秒 (L)"); err != nil {
		t.Fatalf("seek forward button: %v", err)
	}
	refreshFrame(a, tt)
	if player.Position() <= 0 {
		t.Fatal("seek forward button did not move the video position")
	}
}

// TestViewerSpeedButtonFitsEveryRate guards the footer's playback-rate button:
// the button used to be a fixed 44 DIP wide, so 1.25× and 0.75× were cut to
// "1.2…" with the interface font. Every rate label must stay whole.
func TestViewerSpeedButtonFitsEveryRate(t *testing.T) {
	family := useShippedFont(t)
	for _, rate := range viewerRates {
		label := viewerRateLabel(rate)
		var cut ui.Reader[bool]
		tt := ui.NewTester(func() {
			theme := ui.DarkTheme()
			theme.Font = family
			ui.Current().SetTheme(theme)
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8)).Children(func() {
				button := viewerSpeedButton(label, func() {})
				cut = button.Truncated()
			})
		}, 160, 60)
		tt.Frame()
		r, ok := tt.Find(label)
		if !ok {
			tt.Close()
			t.Fatalf("speed button %q was not laid out", label)
		}
		if r.W < 56 {
			tt.Close()
			t.Fatalf("speed button %q is %.1f DIP wide, want at least 56", label, r.W)
		}
		if cut == nil || cut.Get() {
			tt.Close()
			t.Fatalf("speed button %q is cut with an ellipsis (bounds %+v)", label, r)
		}
		tt.Close()
	}
}

// TestViewerCrossFolderLoadingSurvivesNilItem guards the windowed layout while
// a cross-folder step has no item yet, and checks that a failed step reports
// its error instead of staying on a generic loading message.
func TestViewerCrossFolderLoadingSurvivesNilItem(t *testing.T) {
	a := newViewTestApp()
	a.viewer = Viewer{
		Open:          true,
		ShowInfo:      true,
		CursorVisible: true,
		StepBusy:      true,
		StepTarget:    "相册",
	}
	defer a.closeViewer()
	tt := ui.NewTester(a.view, 900, 700)
	tt.Frame()
	if !tt.HasText("正在打开 相册…") {
		t.Fatal("missing cross-folder loading message")
	}
	a.viewer.StepBusy = false
	a.viewer.StepTarget = ""
	a.viewer.Err = "无法打开 相册"
	refreshFrame(a, tt)
	if !tt.HasText("无法打开 相册") {
		t.Fatal("failed cross-folder step did not show its error")
	}
	if got := a.viewerLoadingMessage(); got != "无法打开 相册" {
		t.Fatalf("viewerLoadingMessage() = %q", got)
	}
}
