package remote

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"

	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// TraceMagic identifies a .tvntrace file storing TVN1 frame packets.
var TraceMagic = [4]byte{'T', 'V', 'N', 'T'}

// MaxTraceFrames caps loaded trace frame count to guard memory.
const MaxTraceFrames = 4096

var (
	ErrBadTraceMagic  = errors.New("remote: bad tvntrace magic")
	ErrTooManyFrames  = errors.New("remote: trace exceeds MaxTraceFrames")
	ErrTruncatedTrace = errors.New("remote: truncated tvntrace file")
)

// TraceFrame pairs a wire Frame with its measured frame duration in ms.
type TraceFrame struct {
	Frame   Frame
	FrameMs float32
}

// FrameDiff summarizes command-level differences between two frames.
type FrameDiff struct {
	Added          int
	Removed        int
	Modified       int
	Unchanged      int
	ChangedIndices []int
	TextDelta      int
}

// SaveTrace writes frames into path atomically using the TVNT container over TVN1 packets.
func SaveTrace(path string, frames []TraceFrame) error {
	if len(frames) > MaxTraceFrames {
		return ErrTooManyFrames
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	var hdr [8]byte
	copy(hdr[0:4], TraceMagic[:])
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(len(frames)))
	if _, err := f.Write(hdr[:]); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	var enc Encoder
	var msBuf [4]byte
	for i := range frames {
		binary.LittleEndian.PutUint32(msBuf[:], math.Float32bits(frames[i].FrameMs))
		if _, err := f.Write(msBuf[:]); err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
			return err
		}
		pkt, err := enc.EncodeFrame(frames[i].Frame)
		if err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
			return err
		}
		if err := writePacket(f, pkt); err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
			return err
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// LoadTrace reads all frames from a .tvntrace file into standalone slices.
func LoadTrace(path string) ([]TraceFrame, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var hdr [8]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return nil, ErrTruncatedTrace
	}
	if [4]byte(hdr[0:4]) != TraceMagic {
		return nil, ErrBadTraceMagic
	}
	count := int(binary.LittleEndian.Uint32(hdr[4:8]))
	if count < 0 || count > MaxTraceFrames {
		return nil, ErrTooManyFrames
	}

	var dec Decoder
	var scratch []byte
	var msBuf [4]byte
	out := make([]TraceFrame, 0, count)
	for range count {
		if _, err := io.ReadFull(f, msBuf[:]); err != nil {
			return nil, ErrTruncatedTrace
		}
		frameMs := math.Float32frombits(binary.LittleEndian.Uint32(msBuf[:]))
		pkt, err := readPacket(f, &scratch)
		if err != nil {
			return nil, err
		}
		fr, err := dec.DecodeFrame(pkt)
		if err != nil {
			return nil, err
		}
		cmds := make([]render.DrawCmd, len(fr.Cmds))
		copy(cmds, fr.Cmds)
		txt := make([]byte, len(fr.Text))
		copy(txt, fr.Text)
		out = append(out, TraceFrame{
			Frame: Frame{
				FrameID: fr.FrameID,
				Width:   fr.Width,
				Height:  fr.Height,
				Scale:   fr.Scale,
				Cmds:    cmds,
				Text:    txt,
			},
			FrameMs: frameMs,
		})
	}
	return out, nil
}

// DiffCmdCounts compares two DrawCmd slices with zero heap allocations.
func DiffCmdCounts(a, b []render.DrawCmd) (added, modified, removed int) {
	common := min(len(a), len(b))
	for i := range common {
		if a[i] != b[i] {
			modified++
		}
	}
	if len(b) > len(a) {
		added = len(b) - len(a)
	} else {
		removed = len(a) - len(b)
	}
	return added, modified, removed
}

// DiffFrames compares frame a (baseline) against frame b (target).
func DiffFrames(a, b Frame) FrameDiff {
	var d FrameDiff
	common := min(len(a.Cmds), len(b.Cmds))
	for i := range common {
		if a.Cmds[i] != b.Cmds[i] {
			d.Modified++
			d.ChangedIndices = append(d.ChangedIndices, i)
		} else {
			d.Unchanged++
		}
	}
	if len(b.Cmds) > len(a.Cmds) {
		d.Added = len(b.Cmds) - len(a.Cmds)
		for i := common; i < len(b.Cmds); i++ {
			d.ChangedIndices = append(d.ChangedIndices, i)
		}
	} else if len(a.Cmds) > len(b.Cmds) {
		d.Removed = len(a.Cmds) - len(b.Cmds)
	}
	d.TextDelta = len(b.Text) - len(a.Text)
	return d
}
