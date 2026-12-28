package prof

import (
	"runtime"
	"time"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

// AllocProfiler samples runtime.MemStats periodically to measure per-frame Go heap allocations
// without slowing down the hot render loop.
type AllocProfiler struct {
	lastSample  time.Time
	lastMallocs uint64
	lastBytes   uint64
	framesInWin uint64
	AllocsPerF  uint64
	BytesPerF   uint64
	HeapLiveMB  float64
	ms          runtime.MemStats
}

func (ap *AllocProfiler) RecordFrame() {
	ap.framesInWin++
	now := time.Now()
	if ap.lastSample.IsZero() {
		runtime.ReadMemStats(&ap.ms)
		ap.lastMallocs = ap.ms.Mallocs
		ap.lastBytes = ap.ms.TotalAlloc
		ap.HeapLiveMB = float64(ap.ms.HeapAlloc) / (1024.0 * 1024.0)
		ap.lastSample = now
		ap.framesInWin = 0
		return
	}
	if now.Sub(ap.lastSample) >= 250*time.Millisecond && ap.framesInWin > 0 {
		runtime.ReadMemStats(&ap.ms)
		dM := ap.ms.Mallocs - ap.lastMallocs
		dB := ap.ms.TotalAlloc - ap.lastBytes
		ap.AllocsPerF = dM / ap.framesInWin
		ap.BytesPerF = dB / ap.framesInWin
		ap.HeapLiveMB = float64(ap.ms.HeapAlloc) / (1024.0 * 1024.0)
		ap.lastMallocs = ap.ms.Mallocs
		ap.lastBytes = ap.ms.TotalAlloc
		ap.lastSample = now
		ap.framesInWin = 0
	}
}

func (ap *AllocProfiler) Summary(sb *core.StrBuf) string {
	return sb.Reset().Uint64(ap.AllocsPerF).Str(" /f • ").Float(ap.HeapLiveMB, 1).Str(" MB").StringUnsafe()
}

func (ap *AllocProfiler) BeginSample() bool {
	ap.framesInWin++
	now := time.Now()
	if ap.lastSample.IsZero() || now.Sub(ap.lastSample) >= 250*time.Millisecond {
		runtime.ReadMemStats(&ap.ms)
		ap.lastMallocs = ap.ms.Mallocs
		ap.lastBytes = ap.ms.TotalAlloc
		ap.lastSample = now
		return true
	}
	return false
}

func (ap *AllocProfiler) EndSample() {
	runtime.ReadMemStats(&ap.ms)
	if ap.ms.Mallocs >= ap.lastMallocs {
		ap.AllocsPerF = ap.ms.Mallocs - ap.lastMallocs
	}
	if ap.ms.TotalAlloc >= ap.lastBytes {
		ap.BytesPerF = ap.ms.TotalAlloc - ap.lastBytes
	}
	ap.HeapLiveMB = float64(ap.ms.HeapAlloc) / (1024.0 * 1024.0)
}
