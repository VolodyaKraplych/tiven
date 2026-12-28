package lsp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTransportFraming(t *testing.T) {
	var buf bytes.Buffer
	samples := []string{
		`{"jsonrpc":"2.0","method":"ping"}`,
		`{"jsonrpc":"2.0","text":"Привіт, tiven!"}`,
	}
	for _, s := range samples {
		if err := WriteMessage(&buf, []byte(s)); err != nil {
			t.Fatalf("WriteMessage failed: %v", err)
		}
	}
	r := bufio.NewReader(&buf)
	for i, want := range samples {
		got, err := ReadMessage(r)
		if err != nil {
			t.Fatalf("ReadMessage[%d] failed: %v", i, err)
		}
		if string(got) != want {
			t.Fatalf("ReadMessage[%d] = %q, want %q", i, string(got), want)
		}
	}

	bad := bufio.NewReader(strings.NewReader("Content-Length: nope\r\n\r\n{}"))
	if _, err := ReadMessage(bad); err == nil {
		t.Fatal("expected error for invalid Content-Length")
	}
	missing := bufio.NewReader(strings.NewReader("X-Other: 1\r\n\r\n"))
	if _, err := ReadMessage(missing); err == nil {
		t.Fatal("expected error for missing Content-Length")
	}
}

func TestClientMockRoundTrip(t *testing.T) {
	srvToCliR, srvToCliW := io.Pipe()
	cliToSrvR, cliToSrvW := io.Pipe()

	var (
		mu      sync.Mutex
		methods []string
		srvDone = make(chan struct{})
	)
	go func() {
		defer close(srvDone)
		defer srvToCliW.Close()
		r := bufio.NewReader(cliToSrvR)
		for {
			raw, err := ReadMessage(r)
			if err != nil {
				return
			}
			var req rpcEnvelope
			if err := json.Unmarshal(raw, &req); err != nil {
				return
			}
			mu.Lock()
			methods = append(methods, req.Method)
			mu.Unlock()

			switch req.Method {
			case "initialize":
				resp, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      *req.ID,
					"result":  map[string]any{"capabilities": map[string]any{"hoverProvider": true}},
				})
				_ = WriteMessage(srvToCliW, resp)
			case "textDocument/didOpen":
				notif, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"method":  "textDocument/publishDiagnostics",
					"params": PublishDiagnosticsParams{
						URI: "file:///tmp/main.go",
						Diagnostics: []Diagnostic{
							{
								Range:    Range{Start: Position{Line: 2, Character: 4}, End: Position{Line: 2, Character: 9}},
								Severity: SeverityError,
								Source:   "mock",
								Message:  "undefined: hello",
							},
						},
					},
				})
				_ = WriteMessage(srvToCliW, notif)
			case "textDocument/hover":
				resp, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      *req.ID,
					"result":  map[string]any{"contents": map[string]any{"kind": "plaintext", "value": "func Println(a ...any)"}},
				})
				_ = WriteMessage(srvToCliW, resp)
			case "textDocument/completion":
				resp, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      *req.ID,
					"result": CompletionList{
						Items: []CompletionItem{
							{Label: "Println", Detail: "func(a ...any)", InsertText: "Println"},
							{Label: "Printf", Detail: "func(format string, a ...any)", InsertText: "Printf"},
						},
					},
				})
				_ = WriteMessage(srvToCliW, resp)
			case "shutdown":
				resp, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      *req.ID,
					"result":  nil,
				})
				_ = WriteMessage(srvToCliW, resp)
			case "exit":
				return
			}
		}
	}()

	cli := NewClient(srvToCliR, cliToSrvW)
	diagCh := make(chan []Diagnostic, 1)
	cli.SetDiagnosticsHandler(func(uri string, diags []Diagnostic) {
		if uri == "file:///tmp/main.go" {
			diagCh <- diags
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if _, err := cli.Initialize(ctx, "file:///tmp"); err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}
	if err := cli.Initialized(); err != nil {
		t.Fatalf("Initialized failed: %v", err)
	}
	if err := cli.DidOpen("file:///tmp/main.go", "go", 1, "package main\n"); err != nil {
		t.Fatalf("DidOpen failed: %v", err)
	}
	select {
	case diags := <-diagCh:
		if len(diags) != 1 || diags[0].Severity != SeverityError || diags[0].Message != "undefined: hello" {
			t.Fatalf("unexpected diagnostics: %+v", diags)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for publishDiagnostics")
	}

	if err := cli.DidChange("file:///tmp/main.go", 2, "package main\nfunc main() {}\n"); err != nil {
		t.Fatalf("DidChange failed: %v", err)
	}
	hov, err := cli.Hover(ctx, "file:///tmp/main.go", 1, 5)
	if err != nil || hov == nil || !strings.Contains(hov.Contents.Value, "Println") {
		t.Fatalf("unexpected hover result: %+v err=%v", hov, err)
	}
	items, err := cli.Completion(ctx, "file:///tmp/main.go", 1, 5)
	if err != nil || len(items) != 2 || items[0].Label != "Println" {
		t.Fatalf("unexpected completion result: %+v err=%v", items, err)
	}
	if err := cli.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}
	if err := cli.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	<-srvDone

	mu.Lock()
	defer mu.Unlock()
	if len(methods) < 6 {
		t.Fatalf("expected >=6 RPC messages on server, got %v", methods)
	}
}

func TestGoplsIntegration(t *testing.T) {
	goplsPath, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("gopls not found in PATH")
	}
	dir := t.TempDir()
	mod := "module example.com/tivenlsp\n\ngo 1.27\n"
	src := "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"ok\")\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(dir, "main.go")
	if err := os.WriteFile(filePath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	rootURI := "file://" + dir
	fileURI := "file://" + filePath

	cli, err := Start(goplsPath)
	if err != nil {
		t.Fatalf("Start(gopls) failed: %v", err)
	}
	defer cli.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := cli.Initialize(ctx, rootURI); err != nil {
		t.Fatalf("gopls Initialize failed: %v", err)
	}
	if err := cli.Initialized(); err != nil {
		t.Fatalf("gopls Initialized failed: %v", err)
	}
	if err := cli.DidOpen(fileURI, "go", 1, src); err != nil {
		t.Fatalf("gopls DidOpen failed: %v", err)
	}
	hov, err := cli.Hover(ctx, fileURI, 5, 6)
	if err != nil {
		t.Fatalf("gopls Hover failed: %v", err)
	}
	if hov == nil || !strings.Contains(hov.Contents.Value, "Println") {
		t.Logf("gopls hover returned %+v", hov)
	}
	if err := cli.Shutdown(ctx); err != nil {
		t.Fatalf("gopls Shutdown failed: %v", err)
	}
}
