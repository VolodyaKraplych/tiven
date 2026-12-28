package unsafeutil

import "unsafe"

// BytesToStringUnsafe returns a string sharing b's backing array with zero allocations.
// Callers must not mutate b while the returned string is in use.
func BytesToStringUnsafe(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(&b[0], len(b))
}

// StringDataPtr returns a pointer to s's underlying bytes without copying.
func StringDataPtr(s string) *byte {
	return unsafe.StringData(s)
}
