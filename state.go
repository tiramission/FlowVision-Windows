package main

import (
	"context"
	"sync"
	"time"

	"flowvision/internal/components"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Viewer is the media viewer shown inside the host window.
type Viewer struct {
	Open    bool
	Item    *Item
	Index   int
	Loading bool
	Err     string
	Bitmap  *ui.Bitmap
	// Placeholder is borrowed from the grid thumbnail cache. It is drawn while
	// the real preview is still decoding and must never be released here.
	Placeholder *ui.Bitmap
	// BitmapOwned marks a bitmap this viewer created (currently only the 1:1
	// full-resolution image). Preload-cache bitmaps stay owned by that cache.
	BitmapOwned        bool
	FullResReady       bool
	FullResLoading     bool
	FullResUnsupported bool
	// FullResErr carries why the original could not be decoded, for the
	// readout's tooltip: the failure is a state of the picture, not a message
	// that should take over the screen.
	FullResErr    string
	OneToOne      bool
	LoadStarted   time.Time
	NoticeKey     string
	NoticeAt      time.Time
	Zoom          float32
	Angle         float32
	PanX          float32
	PanY          float32
	ShowInfo      bool
	Immersive     bool
	ChromeVisible bool
	ChromeUntil   time.Time
	CursorVisible bool
	CursorUntil   time.Time
	// CursorX and CursorY track the physical pointer between frames, so a
	// pointer moving over the video layer wakes the cursor even when the
	// video element, rather than the canvas, receives the motion.
	CursorX       int32
	CursorY       int32
	CursorTracked bool
	Info          MediaInfo
	InfoReady     bool
	Video         VideoMeta
	VideoReady    bool
	Gen           int
	Player        *ui.VideoPlayer
	// ArchiveVideoCleanup deletes the temporary file an archive video was
	// extracted to. Media Foundation opens the file asynchronously and keeps
	// reading it for the whole playback, so the lifetime must cover the
	// player's, not the loading function's: deleting it when the load
	// returns is what made every archive video fail with 0x80070002.
	ArchiveVideoCleanup func()
	SeekSeconds         float64
	SeekUntil           time.Time
	DraggingSeek        bool
	// StepTarget names the folder or package a cross-folder step is opening.
	// It keeps the loading canvas saying something useful between the key
	// press and the neighbour's first picture: "正在载入…" alone could be a
	// slow image, and the user would not know the switch was already underway.
	StepTarget string
	// StepGen guards one cross-folder step at a time. The browse runs in the
	// background now, and a second press while it is under way must not start
	// a second one — the first will land, and the list it brings decides
	// what the next step works from.
	StepBusy bool

	HoldActive bool
	HoldButton int
	HoldAt     time.Time
	HoldX      float32
	HoldY      float32
	// Peeking marks a long press that jumped to 100% only while it is held,
	// with the view it came from saved here to return to on release.
	Peeking                      bool
	PeekZoom, PeekPanX, PeekPanY float32
	PeekAngle                    float32
	PeekOneToOne                 bool
	PeekButton                   int
}

// App holds the state the native view builds from. It is only changed on the
// main thread, or through Window.Update from a goroutine.
type App struct {
	win *mygo.Window
	// errorSig is the open state of the error dialog: any message opens it,
	// and dismissing it clears the message.
	errorSig *ui.Signal[bool]
	// viewRev is the view's revision signal: refresh() bumps it, and the
	// memos the built view binds to recompute from the app's fields; only the
	// values that changed wake their bindings.
	viewRev  *ui.Signal[int]
	settings Settings
	tabs     []*Tab
	active   int
	nextID   int

	sidebar      bool
	sidebarWidth int
	maximized    bool
	fullscreen   bool

	showSettings       bool
	settingsModalOpen  bool
	settingsConfirm    bool
	settingsCloseAfter func()
	draft              Settings
	settingsUI         components.SettingsState
	draftThumbSize     float64
	draftGridGap       float64
	draftSidebarW      float64
	draftCacheLimit    float64
	draftPrefetchMax   float64
	draftPreload       float64
	draftTheme         string
	draftSort          string
	// fontPickerOpen drives the interface-font chooser mounted over the
	// settings dialog; fontChoices is the snapshot it lists, refreshed when
	// opened and after an import or removal. fontPickerRev marks a change to
	// the choices so the list's dynamic region rebuilds.
	fontPickerOpen    bool
	fontPickerQuery   string
	fontPickerRev     int
	fontChoices       []fontChoice
	fontErr           string
	fontPendingRemove string
	fontImporting     bool
	// draftArchivePasswords holds the multiline password editor's text while
	// the settings dialog is open. Lines map 1:1 to the stored list on save;
	// an empty line is a blank the user can come back to, not a password.
	draftArchivePasswords string
	cacheInfo             CacheInfo
	focusSearch           bool
	searchOpen            bool
	scrollActiveTab       bool
	// centeredFolderTree is the folder the sidebar's 文件夹 section last
	// centred. The section compares it with the current folder and centres when
	// they differ, so it happens once per change, after the data it needs has
	// arrived — a one-shot flag set when the folder changed would be spent by a
	// build that ran before the parent's children were read.
	centeredFolderTree string
	// sidebarScroll keeps the sidebar's place, and lets the 文件夹 section be
	// scrolled to the current folder: a container that tracks its scroll keeps
	// it across rebuilds, which ScrollIntoView needs to stick.
	sidebarScroll *ui.ScrollState
	tabScroll     *ui.ScrollState
	places        []Place
	drives        []Place

	showHelp   bool
	helpFilter int
	showAbout  bool
	errorMsg   string

	bindingCapture     string
	bindingCaptureGen  int
	bindingCaptureNote string

	sideMouseDown  [2]bool
	sideMouseAt    [2]time.Time
	sideMouseHold  [2]bool
	sideMouseTimer [2]*time.Timer
	sideMouseHook  uintptr
	viewerKeysDown map[SideBinding]bool

	updateOpen        bool
	updatePhase       UpdatePhase
	updateVersion     string
	updateNotes       string
	updateDate        time.Time
	updateErr         string
	updateProgress    float64
	updateDownloaded  int64
	updateTotal       int64
	updateAvailable   *mygo.Update
	updateCancel      context.CancelFunc
	updateGen         int
	updateAutoStarted bool

	renameOpen   bool
	renameTarget *Item
	renameDraft  string
	renameErr    string

	newFolderOpen  bool
	newFolderDraft string
	newFolderErr   string

	confirmDeleteOpen bool
	confirmPermanent  bool

	viewer               Viewer
	viewerGen            int
	viewerPreload        map[string]*viewerPreloadEntry
	viewerPreloadLoading map[string]bool
	viewerPreloadDesired map[string]bool
	viewerPreloadQueue   []viewerPreloadJob
	viewerPreloadWorker  int
	viewerPreloadEpoch   int
	viewerPreloadMu      sync.Mutex
	viewerPreloadBytes   int64

	viewerStats             viewerLoadStats
	viewerSlot              *ui.Bitmap
	viewerFullRes           *viewerFullResEntry
	viewerFullResKey        string
	viewerPendingActual     bool
	viewerPendingActualAt   bool
	viewerPendingActualX    float32
	viewerPendingActualY    float32
	viewerPendingActualW    float32
	viewerPendingActualH    float32
	viewerPendingActualOldW int
	viewerPendingActualOldH int
	// The resident readouts (quality, preload, zoom) follow the controls out of
	// sight, but come back whenever one of them changes: viewerStatusKey is the
	// last snapshot, viewerStatusUntil how long it may stay on screen, and
	// viewerStatusChrome whether the control bar was showing on the last frame,
	// so hiding the bar reveals the readouts once more.
	viewerStatusKey    string
	viewerStatusUntil  time.Time
	viewerStatusTimer  *time.Timer
	viewerStatusChrome bool

	hoverTimer *time.Timer
	hoverKey   string
	hoverToken int

	themeDetected bool
	systemDark    bool
	// themeCache/themeKey hold the gallery palette handed to the engine last,
	// so a refresh that changes nothing about it reuses the same *ui.Theme
	// instead of looking like a theme change. viewerTheme/viewerKey do the same
	// for the viewer's darkroom palette.
	themeCache  *ui.Theme
	themeKey    string
	viewerTheme *ui.Theme
	viewerKey   string

	contextIDs   []string
	contextEmpty bool
	// pendingOpenPath is a file to open in the viewer once the folder it lives
	// in has finished loading; a favorite can point at a file in any folder.
	pendingOpenPath string

	// The grid context menu lives in a window-level overlay so its material
	// is not clipped by the scrolling content and its placement can flip at
	// the pointer instead of at the scroll viewport.
	gridMenuOpen       bool
	gridMenuX          float32
	gridMenuY          float32
	gridMenuFocusFirst bool
	gridMenuFocusPanel bool
	gridMenuRefocus    bool
	// menuRows/menuEnabled/menuPanel carry the rows of the menu being drawn
	// between the shared renderer and its keyboard handler. One menu is on
	// screen at a time, so a single slot is enough.
	menuRows    []ui.Element
	menuEnabled []bool
	menuPanel   ui.Element
	// 折叠菜单（工具栏「更多操作」）的状态。
	viewMenu viewMenu
	// 侧栏行与路径溢出的玻璃右键/菜单弹层。
	popupMenu       popupMenuState
	gridMenuTabID   int
	gridFocusHandle ui.Element
	// The selection submenu is its own overlay so it can sit above the grid
	// menu and return to it on Escape.
	selectMenuOpen       bool
	selectMenuFocusFirst bool
	selectMenuTabID      int
	pending              []func()

	// liveFavoritesList is the cached answer to "which favorites still exist",
	// rebuilt at most once a second because the sidebar asks on every frame.
	liveFavoritesList []Favorite
	liveFavoritesAt   time.Time

	thumbs     map[string]*thumbEntry
	thumbLoad  map[string]bool
	thumbQueue *thumbQueue
	// thumbFastQueue carries cards that are already cached on disk, so a
	// scroll-back never queues behind a full-resolution render.
	thumbFastQueue      *thumbQueue
	thumbFrame          uint64
	thumbOnce           sync.Once
	thumbBytes          int64
	thumbClock          int64
	thumbPendingRefresh bool

	// lastGridScrollY and lastGridActivity decide how wide the background fill
	// may be: scrolling narrows it so the cards being looked at keep a worker.
	lastGridScrollY float32
	// gridHover is the tile under the pointer, kept from the pointer callback
	// so the next build draws it lit.
	gridHover int
	// gridDragOver says a file drag rests over the grid, for the drop tint.
	gridDragOver bool
	// buildingView marks a view pass in progress, so a refresh asked for
	// during it runs once afterwards instead of looping. Both flags are
	// written from worker goroutines too, so they have their own lock.
	viewMu         sync.Mutex
	buildingView   bool
	refreshPending bool
	modelMu        sync.Mutex
	modelQueue     []func()
	// applyMu takes turns between workers applying a result between frames,
	// which is what a window's Update gives them.
	applyMu sync.Mutex

	// tickPending records a refresh asked for between frames, where a Tester
	// has no window thread to post the write to.
	tickPending bool
	// inWorker says a background read is applying its result.
	inWorker bool
	// frameLoop applies a pending refresh on the frame's thread.
	frameLoop *ui.FrameLoop
	// viewRevOwner is the window the revision belongs to: a second window on
	// the same app makes its own.
	viewRevOwner *ui.Context
	// pointerDown says a press is in progress: the tree is not remade until it
	// lifts, so the control that captured the pointer keeps it.
	pointerDown      bool
	lastGridActivity time.Time
	// Background fill of the active folder. It is bound to (tab, Gen), so a
	// tab switch or a new listing drops whatever is still queued.
	prefetchTab    *Tab
	prefetchGen    int
	prefetchNext   int
	prefetchActive int
	// fillStopped marks a listing whose fill the user cancelled, so the next
	// grid frame does not simply restart it.
	fillStoppedTab *Tab
	fillStoppedGen int

	// Remote connection dialog and its draft. The password never leaves the
	// process unencrypted; DPAPI covers the remembered copy.
	remoteDialogOpen bool
	remoteEditing    bool
	remoteDraft      remoteShare
	// remoteEditID is the id of the share being edited. The id is derived from
	// the address, so editing the path changes it; keeping the original lets
	// the save replace that entry instead of adding a second one.
	remoteEditID    string
	remotePortDraft float64
	// The protocol and HTTPS state the port field was last derived from, so a
	// change can be detected before the field is built.
	remotePortProtocol string
	remotePortSecure   bool
	remotePass         string
	remoteBusy         bool
	remoteErr          string

	// notice is free-form text the debug endpoint can report back.
	notice string
	// A short note in the status bar, for actions that do not open a dialog.
	statusNotice   string
	statusNoticeAt time.Time

	// Background task list shown in the status bar and its popover.
	tasks            []*backgroundTask
	taskSeq          int
	tasksOpen        bool
	taskTimer        *time.Timer
	taskRefreshTimer *time.Timer
	taskTimerPainted time.Time

	treeOpen     map[string]*bool
	treeRootOpen map[string]*bool
	treeLoaded   map[string]bool
	treeLoading  map[string]bool
	treeKids     map[string][]TreeEntry
	treeGen      int
}

type thumbEntry struct {
	Bmp     *ui.Bitmap
	At      int64
	Bytes   int64
	Preview bool
}
