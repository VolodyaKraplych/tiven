package remote

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"unsafe"

	"github.com/VolodyaKraplych/tiven/pkg/render"
)

const (
	// Wire envelope (8 bytes, little-endian).
	PacketFrame uint8 = 1
	PacketInput uint8 = 2

	FlagZeroRunRLE uint8 = 1 << 0

	// InputEvent flags.
	InputMouseDown    uint32 = 1 << 0
	InputClicked      uint32 = 1 << 1
	InputRightClicked uint32 = 1 << 2
	InputResized      uint32 = 1 << 3

	envelopeSize    = 8
	frameHeaderSize = 32
	inputHeaderSize = 40
	drawCmdSize     = 40

	// Safety limits guarding decoder allocations and C-renderer slices.
	MaxCmds      = 65536
	MaxTextLen   = 4 * 1024 * 1024
	MaxPayload   = 8 * 1024 * 1024
	MaxInputText = 64
)

var (
	Magic = [4]byte{'T', 'V', 'N', '1'}

	ErrBadMagic      = errors.New("remote: bad packet magic")
	ErrBadPacketType = errors.New("remote: unexpected packet type")
	ErrPacketTooBig  = errors.New("remote: packet exceeds safety limit")
	ErrTruncated     = errors.New("remote: truncated packet")
	ErrCorruptRLE    = errors.New("remote: corrupt zero-run RLE payload")
	ErrTextBounds    = errors.New("remote: DrawCmd text offset/length out of bounds")
)

// Frame carries a single UI render command buffer from host to mirror client.
type Frame struct {
	FrameID uint64
	Width   uint32
	Height  uint32
	Scale   float32
	Cmds    []render.DrawCmd
	Text    []byte
}

// InputEvent carries pointer, scroll, keyboard, resize, and UTF-8 text input from client to host.
type InputEvent struct {
	MouseX       int32
	MouseY       int32
	ScrollY      int32
	KeyPressed   int32
	Mods         int32
	Width        int32
	Height       int32
	Scale        float32
	MouseDown    bool
	Clicked      bool
	RightClicked bool
	Resized      bool
	TextUTF8     string
}

// HashFrame computes a zero-allocation FNV-1a 64-bit hash over DrawCmd[] and textBuf.
func HashFrame(cmds []render.DrawCmd, text []byte) uint64 {
	const (
		offset64 uint64 = 14695981039346656037
		prime64  uint64 = 1099511628211
	)
	h := offset64
	h = (h ^ uint64(len(cmds))) * prime64
	if len(cmds) > 0 {
		raw := unsafe.Slice((*byte)(unsafe.Pointer(&cmds[0])), len(cmds)*drawCmdSize)
		for i := range raw {
			h = (h ^ uint64(raw[i])) * prime64
		}
	}
	h = (h ^ uint64(len(text))) * prime64
	for i := range text {
		h = (h ^ uint64(text[i])) * prime64
	}
	return h
}

// encodeZeroRLE compresses runs of 0x00 bytes as [0x00, count(1..255)] into dst[:0].
func encodeZeroRLE(dst, src []byte) []byte {
	dst = dst[:0]
	n := len(src)
	i := 0
	for i < n {
		b := src[i]
		if b != 0 {
			dst = append(dst, b)
			i++
			continue
		}
		run := 1
		for i+run < n && src[i+run] == 0 && run < 255 {
			run++
		}
		dst = append(dst, 0, byte(run))
		i += run
	}
	return dst
}

// decodeZeroRLE expands a ZeroRunRLE payload into dst[:0], rejecting truncation or length mismatch.
func decodeZeroRLE(dst, src []byte, expectedLen int) ([]byte, error) {
	if expectedLen < 0 || expectedLen > MaxPayload {
		return nil, ErrPacketTooBig
	}
	if cap(dst) < expectedLen {
		dst = make([]byte, 0, expectedLen)
	} else {
		dst = dst[:0]
	}
	i := 0
	for i < len(src) {
		b := src[i]
		i++
		if b != 0 {
			if len(dst)+1 > expectedLen {
				return nil, ErrCorruptRLE
			}
			dst = append(dst, b)
			continue
		}
		if i >= len(src) {
			return nil, ErrCorruptRLE
		}
		run := int(src[i])
		i++
		if run == 0 || len(dst)+run > expectedLen {
			return nil, ErrCorruptRLE
		}
		for range run {
			dst = append(dst, 0)
		}
	}
	if len(dst) != expectedLen {
		return nil, ErrCorruptRLE
	}
	return dst, nil
}

// Encoder serializes Frame and InputEvent packets into reusable buffers.
type Encoder struct {
	rawBuf  []byte
	rleBuf  []byte
	wireBuf []byte
}

// EncodeFrame serializes f into a reusable wire buffer (envelope + header + payload).
// Applies ZeroRunRLE only when compressed size is strictly below 85% of raw size.
func (e *Encoder) EncodeFrame(f Frame) ([]byte, error) {
	cmdCount := len(f.Cmds)
	textLen := len(f.Text)
	if cmdCount > MaxCmds || textLen > MaxTextLen {
		return nil, ErrPacketTooBig
	}
	rawLen := cmdCount*drawCmdSize + textLen
	if rawLen > MaxPayload {
		return nil, ErrPacketTooBig
	}

	if cap(e.rawBuf) < rawLen {
		e.rawBuf = make([]byte, rawLen)
	} else {
		e.rawBuf = e.rawBuf[:rawLen]
	}
	cmdBytesLen := cmdCount * drawCmdSize
	if cmdCount > 0 {
		src := unsafe.Slice((*byte)(unsafe.Pointer(&f.Cmds[0])), cmdBytesLen)
		copy(e.rawBuf[:cmdBytesLen], src)
	}
	if textLen > 0 {
		copy(e.rawBuf[cmdBytesLen:], f.Text)
	}

	flags := uint8(0)
	payload := e.rawBuf
	if rawLen >= 64 {
		e.rleBuf = encodeZeroRLE(e.rleBuf, e.rawBuf)
		if len(e.rleBuf)*100 < rawLen*85 {
			flags |= FlagZeroRunRLE
			payload = e.rleBuf
		}
	}

	totalLen := envelopeSize + frameHeaderSize + len(payload)
	if cap(e.wireBuf) < totalLen {
		e.wireBuf = make([]byte, totalLen)
	} else {
		e.wireBuf = e.wireBuf[:totalLen]
	}
	buf := e.wireBuf
	copy(buf[0:4], Magic[:])
	buf[4] = PacketFrame
	buf[5] = flags
	binary.LittleEndian.PutUint16(buf[6:8], 0)

	hdr := buf[envelopeSize : envelopeSize+frameHeaderSize]
	binary.LittleEndian.PutUint64(hdr[0:8], f.FrameID)
	binary.LittleEndian.PutUint32(hdr[8:12], f.Width)
	binary.LittleEndian.PutUint32(hdr[12:16], f.Height)
	binary.LittleEndian.PutUint32(hdr[16:20], math.Float32bits(f.Scale))
	binary.LittleEndian.PutUint32(hdr[20:24], uint32(cmdCount))
	binary.LittleEndian.PutUint32(hdr[24:28], uint32(textLen))
	binary.LittleEndian.PutUint32(hdr[28:32], uint32(len(payload)))

	copy(buf[envelopeSize+frameHeaderSize:], payload)
	return buf, nil
}

// EncodeInput serializes an InputEvent into a reusable wire buffer.
func (e *Encoder) EncodeInput(ev InputEvent) []byte {
	txt := ev.TextUTF8
	if len(txt) > MaxInputText {
		txt = txt[:MaxInputText]
	}
	totalLen := envelopeSize + inputHeaderSize + len(txt)
	if cap(e.wireBuf) < totalLen {
		e.wireBuf = make([]byte, totalLen)
	} else {
		e.wireBuf = e.wireBuf[:totalLen]
	}
	buf := e.wireBuf
	copy(buf[0:4], Magic[:])
	buf[4] = PacketInput
	buf[5] = 0
	binary.LittleEndian.PutUint16(buf[6:8], 0)

	var flags uint32
	if ev.MouseDown {
		flags |= InputMouseDown
	}
	if ev.Clicked {
		flags |= InputClicked
	}
	if ev.RightClicked {
		flags |= InputRightClicked
	}
	if ev.Resized {
		flags |= InputResized
	}

	hdr := buf[envelopeSize : envelopeSize+inputHeaderSize]
	binary.LittleEndian.PutUint32(hdr[0:4], uint32(ev.MouseX))
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(ev.MouseY))
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(ev.ScrollY))
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(ev.KeyPressed))
	binary.LittleEndian.PutUint32(hdr[16:20], uint32(ev.Mods))
	binary.LittleEndian.PutUint32(hdr[20:24], uint32(ev.Width))
	binary.LittleEndian.PutUint32(hdr[24:28], uint32(ev.Height))
	binary.LittleEndian.PutUint32(hdr[28:32], math.Float32bits(ev.Scale))
	binary.LittleEndian.PutUint32(hdr[32:36], flags)
	binary.LittleEndian.PutUint16(hdr[36:38], uint16(len(txt)))
	binary.LittleEndian.PutUint16(hdr[38:40], 0)

	copy(buf[envelopeSize+inputHeaderSize:], txt)
	return buf
}

// Decoder deserializes Frame and InputEvent packets into reusable slices with strict bounds checks.
type Decoder struct {
	rawBuf  []byte
	cmdsBuf []render.DrawCmd
	textBuf []byte
}

// DecodeFrame validates and decodes a wire Frame packet.
// Slices inside the returned Frame point into Decoder's reusable buffers and remain valid until the next DecodeFrame call.
func (d *Decoder) DecodeFrame(packet []byte) (Frame, error) {
	if len(packet) < envelopeSize+frameHeaderSize {
		return Frame{}, ErrTruncated
	}
	if [4]byte(packet[0:4]) != Magic {
		return Frame{}, ErrBadMagic
	}
	if packet[4] != PacketFrame {
		return Frame{}, ErrBadPacketType
	}
	flags := packet[5]
	hdr := packet[envelopeSize : envelopeSize+frameHeaderSize]
	frameID := binary.LittleEndian.Uint64(hdr[0:8])
	width := binary.LittleEndian.Uint32(hdr[8:12])
	height := binary.LittleEndian.Uint32(hdr[12:16])
	scale := math.Float32frombits(binary.LittleEndian.Uint32(hdr[16:20]))
	cmdCount := int(binary.LittleEndian.Uint32(hdr[20:24]))
	textLen := int(binary.LittleEndian.Uint32(hdr[24:28]))
	payloadLen := int(binary.LittleEndian.Uint32(hdr[28:32]))

	if cmdCount < 0 || cmdCount > MaxCmds || textLen < 0 || textLen > MaxTextLen || payloadLen < 0 || payloadLen > MaxPayload {
		return Frame{}, ErrPacketTooBig
	}
	if envelopeSize+frameHeaderSize+payloadLen != len(packet) {
		return Frame{}, ErrTruncated
	}
	rawLen := cmdCount*drawCmdSize + textLen
	if rawLen > MaxPayload {
		return Frame{}, ErrPacketTooBig
	}

	payload := packet[envelopeSize+frameHeaderSize:]
	var raw []byte
	if (flags & FlagZeroRunRLE) != 0 {
		var err error
		d.rawBuf, err = decodeZeroRLE(d.rawBuf, payload, rawLen)
		if err != nil {
			return Frame{}, err
		}
		raw = d.rawBuf
	} else {
		if len(payload) != rawLen {
			return Frame{}, ErrTruncated
		}
		raw = payload
	}

	if cap(d.cmdsBuf) < cmdCount {
		d.cmdsBuf = make([]render.DrawCmd, cmdCount)
	} else {
		d.cmdsBuf = d.cmdsBuf[:cmdCount]
	}
	cmdBytesLen := cmdCount * drawCmdSize
	if cmdCount > 0 {
		dst := unsafe.Slice((*byte)(unsafe.Pointer(&d.cmdsBuf[0])), cmdBytesLen)
		copy(dst, raw[:cmdBytesLen])
	}

	if cap(d.textBuf) < textLen {
		d.textBuf = make([]byte, textLen)
	} else {
		d.textBuf = d.textBuf[:textLen]
	}
	if textLen > 0 {
		copy(d.textBuf, raw[cmdBytesLen:rawLen])
	}

	// Strictly validate text offsets/lengths before C renderers touch text_buf.
	tlenU64 := uint64(textLen)
	for i := range d.cmdsBuf {
		c := &d.cmdsBuf[i]
		if c.Kind == render.CmdText || c.Kind == render.CmdTextSDF {
			off := uint64(c.Color2)
			ln := uint64(c.BorderColor)
			if off > tlenU64 || ln > tlenU64-off {
				return Frame{}, fmt.Errorf("%w: cmd[%d] off=%d len=%d textLen=%d", ErrTextBounds, i, off, ln, textLen)
			}
		}
	}

	return Frame{
		FrameID: frameID,
		Width:   width,
		Height:  height,
		Scale:   scale,
		Cmds:    d.cmdsBuf,
		Text:    d.textBuf,
	}, nil
}

// DecodeInput validates and decodes a wire InputEvent packet.
func (d *Decoder) DecodeInput(packet []byte) (InputEvent, error) {
	if len(packet) < envelopeSize+inputHeaderSize {
		return InputEvent{}, ErrTruncated
	}
	if [4]byte(packet[0:4]) != Magic {
		return InputEvent{}, ErrBadMagic
	}
	if packet[4] != PacketInput {
		return InputEvent{}, ErrBadPacketType
	}
	hdr := packet[envelopeSize : envelopeSize+inputHeaderSize]
	textLen := int(binary.LittleEndian.Uint16(hdr[36:38]))
	if textLen > MaxInputText {
		return InputEvent{}, ErrPacketTooBig
	}
	if envelopeSize+inputHeaderSize+textLen != len(packet) {
		return InputEvent{}, ErrTruncated
	}
	flags := binary.LittleEndian.Uint32(hdr[32:36])
	txt := ""
	if textLen > 0 {
		txt = string(packet[envelopeSize+inputHeaderSize:])
	}
	return InputEvent{
		MouseX:       int32(binary.LittleEndian.Uint32(hdr[0:4])),
		MouseY:       int32(binary.LittleEndian.Uint32(hdr[4:8])),
		ScrollY:      int32(binary.LittleEndian.Uint32(hdr[8:12])),
		KeyPressed:   int32(binary.LittleEndian.Uint32(hdr[12:16])),
		Mods:         int32(binary.LittleEndian.Uint32(hdr[16:20])),
		Width:        int32(binary.LittleEndian.Uint32(hdr[20:24])),
		Height:       int32(binary.LittleEndian.Uint32(hdr[24:28])),
		Scale:        math.Float32frombits(binary.LittleEndian.Uint32(hdr[28:32])),
		MouseDown:    (flags & InputMouseDown) != 0,
		Clicked:      (flags & InputClicked) != 0,
		RightClicked: (flags & InputRightClicked) != 0,
		Resized:      (flags & InputResized) != 0,
		TextUTF8:     txt,
	}, nil
}

// writePacket writes a 4-byte little-endian length prefix followed by pkt.
func writePacket(w io.Writer, pkt []byte) error {
	if len(pkt) > MaxPayload+64 {
		return ErrPacketTooBig
	}
	var lenBuf [4]byte
	binary.LittleEndian.PutUint32(lenBuf[:], uint32(len(pkt)))
	if _, err := w.Write(lenBuf[:]); err != nil {
		return err
	}
	_, err := w.Write(pkt)
	return err
}

// readPacket reads a length-prefixed packet into *scratch (reusing capacity).
func readPacket(r io.Reader, scratch *[]byte) ([]byte, error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return nil, err
	}
	n := int(binary.LittleEndian.Uint32(lenBuf[:]))
	if n <= 0 || n > MaxPayload+64 {
		return nil, ErrPacketTooBig
	}
	buf := *scratch
	if cap(buf) < n {
		buf = make([]byte, n)
	} else {
		buf = buf[:n]
	}
	*scratch = buf
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}
