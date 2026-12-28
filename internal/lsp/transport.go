package lsp

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const maxMessageBytes = 32 * 1024 * 1024

var (
	errMissingContentLength = errors.New("lsp: missing Content-Length header")
	errInvalidContentLength = errors.New("lsp: invalid Content-Length header")
)

// WriteMessage writes a single Content-Length framed JSON-RPC message.
func WriteMessage(w io.Writer, payload []byte) error {
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(payload))
	if _, err := io.WriteString(w, header); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

// ReadMessage reads a single Content-Length framed JSON-RPC message from r.
func ReadMessage(r *bufio.Reader) ([]byte, error) {
	contentLen := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		name, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			n, perr := strconv.Atoi(strings.TrimSpace(val))
			if perr != nil || n <= 0 || n > maxMessageBytes {
				return nil, fmt.Errorf("%w: %q", errInvalidContentLength, strings.TrimSpace(val))
			}
			contentLen = n
		}
	}
	if contentLen <= 0 {
		return nil, errMissingContentLength
	}
	buf := make([]byte, contentLen)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}
