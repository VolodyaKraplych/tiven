package core

import (
	"strconv"

	"github.com/VolodyaKraplych/tiven/internal/unsafeutil"
)

// StrBuf is a zero-allocation scratch formatting buffer for per-frame UI text.
// Call Reset() before building a string, append segments via Str/Int/Float/Byte,
// and pass Bytes() or StringUnsafe() directly to UIBuilder (which copies into textBuf).
type StrBuf struct {
	buf []byte
}

func NewStrBuf(capHint int) StrBuf {
	if capHint < 64 {
		capHint = 64
	}
	return StrBuf{buf: make([]byte, 0, capHint)}
}

func (sb *StrBuf) Reset() *StrBuf {
	sb.buf = sb.buf[:0]
	return sb
}

func (sb *StrBuf) Str(s string) *StrBuf {
	sb.buf = append(sb.buf, s...)
	return sb
}

func (sb *StrBuf) Byte(b byte) *StrBuf {
	sb.buf = append(sb.buf, b)
	return sb
}

func (sb *StrBuf) Int(v int) *StrBuf {
	sb.buf = strconv.AppendInt(sb.buf, int64(v), 10)
	return sb
}

func (sb *StrBuf) Int64(v int64) *StrBuf {
	sb.buf = strconv.AppendInt(sb.buf, v, 10)
	return sb
}

func (sb *StrBuf) Uint64(v uint64) *StrBuf {
	sb.buf = strconv.AppendUint(sb.buf, v, 10)
	return sb
}

func (sb *StrBuf) Float(v float64, prec int) *StrBuf {
	sb.buf = strconv.AppendFloat(sb.buf, v, 'f', prec, 64)
	return sb
}

func (sb *StrBuf) Float32(v float32, prec int) *StrBuf {
	sb.buf = strconv.AppendFloat(sb.buf, float64(v), 'f', prec, 32)
	return sb
}

func (sb *StrBuf) Bytes() []byte {
	return sb.buf
}

// StringUnsafe returns a zero-allocation string view valid only until the next Reset().
// Safe to pass directly into UIBuilder.Text / DrawButton / MeasureText which copy or read immediately.
func (sb *StrBuf) StringUnsafe() string {
	if len(sb.buf) == 0 {
		return ""
	}
	return unsafeutil.BytesToStringUnsafe(sb.buf)
}
