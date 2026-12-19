//go:build debug

package main

// A watchdog for a frozen UI thread. A deadlock or an endless rebuild loop
// leaves the window unresponsive with no panic, so MyGo's crash log stays
// empty; the only way to see it is to dump every goroutine's stack while it
// is stuck.
//
// The frame loop stamps uiBeat every frame. If the stamp goes stale, the
// watchdog writes all stacks to logs/hang.log and keeps writing every 30s
// until the thread moves again. Debug builds only.

import (
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

// hangThreshold is how long the UI thread may go without a frame before the
// watchdog calls it stuck. Long enough that a slow folder listing or a big
// decode does not trip it.
const hangThreshold = 20 * time.Second

func init() {
	go func() {
		// Give the window time to open before the first check.
		time.Sleep(30 * time.Second)
		var lastDump int64
		for {
			time.Sleep(5 * time.Second)
			beat := uiBeat.Load()
			if beat == 0 {
				continue
			}
			stale := time.Since(time.Unix(0, beat))
			if stale < hangThreshold {
				lastDump = 0
				continue
			}
			now := time.Now().UnixNano()
			if lastDump != 0 && now-lastDump < int64(30*time.Second) {
				continue
			}
			lastDump = now
			dumpHang(stale)
		}
	}()
}

// dumpHang writes every goroutine's stack to logs/hang.log.
func dumpHang(stale time.Duration) {
	dir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil || dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	buf := make([]byte, 1<<22)
	n := runtime.Stack(buf, true)
	header := "=== UI thread stuck for " + stale.Truncate(time.Second).String() + " at " +
		time.Now().Format("2006-01-02 15:04:05") + " ===\n"
	if err := os.WriteFile(filepath.Join(dir, "hang.log"), append([]byte(header), buf[:n]...), 0o644); err != nil {
		return
	}
}
