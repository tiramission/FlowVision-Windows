package main

// uiBeat is the wall-clock time of the last frame, in UnixNano. The frame loop
// stamps it every frame; the debug watchdog (hang_watchdog.go) reads it to tell
// a stuck UI thread from an idle one. One atomic store per frame.

import (
	"sync/atomic"
	"time"
)

var uiBeat atomic.Int64

// beat stamps the frame loop's clock.
func beat() { uiBeat.Store(time.Now().UnixNano()) }
