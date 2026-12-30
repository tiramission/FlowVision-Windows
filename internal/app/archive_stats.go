package app

import (
	"os"
	"sync/atomic"
)

// 压缩包访存的轻量计数器。默认常开但只是原子加法，开销可以忽略；
// 设置 FLOWVISION_ARCHIVE_TRACE != "" 时还会把每次打开/解析的摘要写入日志，
// 用来在真实压缩包上核对优化是否命中预期路径。

var archiveStats struct {
	opens             atomic.Int64 // 真实 archiveOpen 次数（不含测试桩）
	listsParsed       atomic.Int64 // 从容器重新读取索引的次数
	listCacheHits     atomic.Int64
	listFlightWaits   atomic.Int64
	diskIndexHits     atomic.Int64
	diskIndexSaves    atomic.Int64
	diskDimsHits      atomic.Int64
	diskDimsSaves     atomic.Int64
	streamOpens       atomic.Int64
	bytesRead         atomic.Int64
	dimProbes         atomic.Int64
	thumbRenders      atomic.Int64
	videoExtracts     atomic.Int64
	videoExtractBytes atomic.Int64
}

func archiveStatsAdd(counter *atomic.Int64, delta int64) {
	counter.Add(delta)
}

// ArchiveStatsSnapshot is a plain-value copy for tests and diagnostics.
type ArchiveStatsSnapshot struct {
	Opens             int64
	ListsParsed       int64
	ListCacheHits     int64
	ListFlightWaits   int64
	DiskIndexHits     int64
	DiskIndexSaves    int64
	DiskDimsHits      int64
	DiskDimsSaves     int64
	StreamOpens       int64
	BytesRead         int64
	DimProbes         int64
	ThumbRenders      int64
	VideoExtracts     int64
	VideoExtractBytes int64
}

func snapshotArchiveStats() ArchiveStatsSnapshot {
	return ArchiveStatsSnapshot{
		Opens:             archiveStats.opens.Load(),
		ListsParsed:       archiveStats.listsParsed.Load(),
		ListCacheHits:     archiveStats.listCacheHits.Load(),
		ListFlightWaits:   archiveStats.listFlightWaits.Load(),
		DiskIndexHits:     archiveStats.diskIndexHits.Load(),
		DiskIndexSaves:    archiveStats.diskIndexSaves.Load(),
		DiskDimsHits:      archiveStats.diskDimsHits.Load(),
		DiskDimsSaves:     archiveStats.diskDimsSaves.Load(),
		StreamOpens:       archiveStats.streamOpens.Load(),
		BytesRead:         archiveStats.bytesRead.Load(),
		DimProbes:         archiveStats.dimProbes.Load(),
		ThumbRenders:      archiveStats.thumbRenders.Load(),
		VideoExtracts:     archiveStats.videoExtracts.Load(),
		VideoExtractBytes: archiveStats.videoExtractBytes.Load(),
	}
}

func resetArchiveStats() {
	archiveStats.opens.Store(0)
	archiveStats.listsParsed.Store(0)
	archiveStats.listCacheHits.Store(0)
	archiveStats.listFlightWaits.Store(0)
	archiveStats.diskIndexHits.Store(0)
	archiveStats.diskIndexSaves.Store(0)
	archiveStats.diskDimsHits.Store(0)
	archiveStats.diskDimsSaves.Store(0)
	archiveStats.streamOpens.Store(0)
	archiveStats.bytesRead.Store(0)
	archiveStats.dimProbes.Store(0)
	archiveStats.thumbRenders.Store(0)
	archiveStats.videoExtracts.Store(0)
	archiveStats.videoExtractBytes.Store(0)
}

func archiveTraceEnabled() bool {
	return os.Getenv("FLOWVISION_ARCHIVE_TRACE") != ""
}

func archiveTracef(format string, args ...any) {
	if archiveTraceEnabled() {
		logf("archive: "+format, args...)
	}
}
