package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
)

// ErrClientClosed is returned when a request is made on a closed LSP client.
var ErrClientClosed = errors.New("lsp: client closed")

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int64          `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *ResponseError  `json:"error,omitempty"`
}

type rpcResult struct {
	data json.RawMessage
	err  error
}

// Client is a minimal zero-dependency JSON-RPC 2.0 LSP client over stdio or pipes.
type Client struct {
	r      *bufio.Reader
	w      io.WriteCloser
	cmd    *exec.Cmd
	nextID atomic.Int64

	writeMu sync.Mutex
	pendMu  sync.Mutex
	pending map[int64]chan rpcResult
	closed  bool
	done    chan struct{}

	diagMu        sync.RWMutex
	onDiagnostics func(uri string, diags []Diagnostic)
}

// Start launches an LSP server process and attaches a Client to its stdin/stdout.
func Start(command string, args ...string) (*Client, error) {
	cmd := exec.Command(command, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, err
	}
	c := NewClient(stdout, stdin)
	c.cmd = cmd
	return c, nil
}

// NewClient creates an LSP client over arbitrary reader/writer streams and starts its read loop.
func NewClient(r io.Reader, w io.WriteCloser) *Client {
	c := &Client{
		r:       bufio.NewReaderSize(r, 64*1024),
		w:       w,
		pending: make(map[int64]chan rpcResult),
		done:    make(chan struct{}),
	}
	go c.readLoop()
	return c
}

// SetDiagnosticsHandler registers a callback invoked on textDocument/publishDiagnostics notifications.
func (c *Client) SetDiagnosticsHandler(fn func(uri string, diags []Diagnostic)) {
	c.diagMu.Lock()
	c.onDiagnostics = fn
	c.diagMu.Unlock()
}

func (c *Client) readLoop() {
	defer func() {
		c.pendMu.Lock()
		c.closed = true
		for id, ch := range c.pending {
			ch <- rpcResult{err: ErrClientClosed}
			delete(c.pending, id)
		}
		c.pendMu.Unlock()
		close(c.done)
	}()

	for {
		payload, err := ReadMessage(c.r)
		if err != nil {
			return
		}
		var env rpcEnvelope
		if err := json.Unmarshal(payload, &env); err != nil {
			continue
		}
		if env.ID != nil && env.Method == "" {
			id := *env.ID
			c.pendMu.Lock()
			ch, ok := c.pending[id]
			if ok {
				delete(c.pending, id)
			}
			c.pendMu.Unlock()
			if ok {
				if env.Error != nil {
					ch <- rpcResult{err: env.Error}
				} else {
					ch <- rpcResult{data: env.Result}
				}
			}
			continue
		}
		if env.Method == "textDocument/publishDiagnostics" && len(env.Params) > 0 {
			var p PublishDiagnosticsParams
			if err := json.Unmarshal(env.Params, &p); err == nil {
				c.diagMu.RLock()
				fn := c.onDiagnostics
				c.diagMu.RUnlock()
				if fn != nil {
					fn(p.URI, p.Diagnostics)
				}
			}
		}
	}
}

func (c *Client) send(msg any) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return WriteMessage(c.w, payload)
}

func (c *Client) notify(method string, params any) error {
	c.pendMu.Lock()
	closed := c.closed
	c.pendMu.Unlock()
	if closed {
		return ErrClientClosed
	}
	return c.send(struct {
		JSONRPC string `json:"jsonrpc"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	})
}

func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	id := c.nextID.Add(1)
	ch := make(chan rpcResult, 1)

	c.pendMu.Lock()
	if c.closed {
		c.pendMu.Unlock()
		return ErrClientClosed
	}
	c.pending[id] = ch
	c.pendMu.Unlock()

	err := c.send(struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int64  `json:"id"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	})
	if err != nil {
		c.pendMu.Lock()
		delete(c.pending, id)
		c.pendMu.Unlock()
		return err
	}

	select {
	case res := <-ch:
		if res.err != nil {
			return res.err
		}
		if out != nil && len(res.data) > 0 && string(res.data) != "null" {
			if err := json.Unmarshal(res.data, out); err != nil {
				return fmt.Errorf("lsp: decode %s result: %w", method, err)
			}
		}
		return nil
	case <-ctx.Done():
		c.pendMu.Lock()
		delete(c.pending, id)
		c.pendMu.Unlock()
		return ctx.Err()
	case <-c.done:
		return ErrClientClosed
	}
}

// Initialize sends the LSP initialize handshake for rootURI.
func (c *Client) Initialize(ctx context.Context, rootURI string) (*InitializeResult, error) {
	params := map[string]any{
		"processId": nil,
		"rootUri":   rootURI,
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"publishDiagnostics": map[string]any{},
				"hover": map[string]any{
					"contentFormat": []string{"plaintext", "markdown"},
				},
				"completion": map[string]any{
					"completionItem": map[string]any{
						"snippetSupport": false,
					},
				},
			},
		},
	}
	var res InitializeResult
	if err := c.call(ctx, "initialize", params, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Initialized sends the initialized notification after Initialize completes.
func (c *Client) Initialized() error {
	return c.notify("initialized", map[string]any{})
}

// DidOpen notifies the server that a document has been opened.
func (c *Client) DidOpen(uri, langID string, version int, text string) error {
	return c.notify("textDocument/didOpen", struct {
		TextDocument TextDocumentItem `json:"textDocument"`
	}{
		TextDocument: TextDocumentItem{
			URI:        uri,
			LanguageID: langID,
			Version:    version,
			Text:       text,
		},
	})
}

// DidChange sends full-document text sync for an open document.
func (c *Client) DidChange(uri string, version int, text string) error {
	return c.notify("textDocument/didChange", struct {
		TextDocument   VersionedTextDocumentIdentifier  `json:"textDocument"`
		ContentChanges []TextDocumentContentChangeEvent `json:"contentChanges"`
	}{
		TextDocument:   VersionedTextDocumentIdentifier{URI: uri, Version: version},
		ContentChanges: []TextDocumentContentChangeEvent{{Text: text}},
	})
}

// Hover requests hover documentation at (line, char).
func (c *Client) Hover(ctx context.Context, uri string, line, char int) (*Hover, error) {
	params := struct {
		TextDocument TextDocumentIdentifier `json:"textDocument"`
		Position     Position               `json:"position"`
	}{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Position:     Position{Line: line, Character: char},
	}
	var raw json.RawMessage
	if err := c.call(ctx, "textDocument/hover", params, &raw); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var h Hover
	if err := json.Unmarshal(raw, &h); err != nil {
		return nil, err
	}
	return &h, nil
}

// Completion requests completion items at (line, char), accepting either CompletionList or array responses.
func (c *Client) Completion(ctx context.Context, uri string, line, char int) ([]CompletionItem, error) {
	params := struct {
		TextDocument TextDocumentIdentifier `json:"textDocument"`
		Position     Position               `json:"position"`
	}{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Position:     Position{Line: line, Character: char},
	}
	var raw json.RawMessage
	if err := c.call(ctx, "textDocument/completion", params, &raw); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var items []CompletionItem
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, err
		}
		return items, nil
	}
	var list CompletionList
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	return list.Items, nil
}

// Shutdown sends the LSP shutdown request.
func (c *Client) Shutdown(ctx context.Context) error {
	return c.call(ctx, "shutdown", nil, nil)
}

// Close sends exit notification, closes the transport, and terminates any child server process.
func (c *Client) Close() error {
	_ = c.notify("exit", nil)
	c.writeMu.Lock()
	err := c.w.Close()
	c.writeMu.Unlock()
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
		_ = c.cmd.Wait()
	}
	<-c.done
	return err
}
