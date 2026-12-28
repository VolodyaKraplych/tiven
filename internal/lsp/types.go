package lsp

import (
	"encoding/json"
	"strings"
)

// Position represents a zero-based line and UTF-16 character offset in a document.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Range represents a span between two document positions.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// DiagnosticSeverity matches LSP diagnostic severity levels.
type DiagnosticSeverity int

const (
	SeverityError       DiagnosticSeverity = 1
	SeverityWarning     DiagnosticSeverity = 2
	SeverityInformation DiagnosticSeverity = 3
	SeverityHint        DiagnosticSeverity = 4
)

// Diagnostic describes a compiler, linter, or analyzer finding on a range.
type Diagnostic struct {
	Range    Range              `json:"range"`
	Severity DiagnosticSeverity `json:"severity,omitempty"`
	Source   string             `json:"source,omitempty"`
	Message  string             `json:"message"`
}

// TextDocumentIdentifier identifies an open text document by URI.
type TextDocumentIdentifier struct {
	URI string `json:"uri"`
}

// VersionedTextDocumentIdentifier identifies a specific version of a document.
type VersionedTextDocumentIdentifier struct {
	URI     string `json:"uri"`
	Version int    `json:"version"`
}

// TextDocumentItem holds the initial contents of a document sent on didOpen.
type TextDocumentItem struct {
	URI        string `json:"uri"`
	LanguageID string `json:"languageId"`
	Version    int    `json:"version"`
	Text       string `json:"text"`
}

// TextDocumentContentChangeEvent carries full document text for sync kind 1.
type TextDocumentContentChangeEvent struct {
	Text string `json:"text"`
}

// CompletionItem represents one item returned by textDocument/completion.
type CompletionItem struct {
	Label      string `json:"label"`
	Kind       int    `json:"kind,omitempty"`
	Detail     string `json:"detail,omitempty"`
	InsertText string `json:"insertText,omitempty"`
}

// CompletionList wraps completion items returned by servers like gopls.
type CompletionList struct {
	IsIncomplete bool             `json:"isIncomplete"`
	Items        []CompletionItem `json:"items"`
}

// MarkupContent carries plaintext or markdown content.
type MarkupContent struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// HoverContents decodes LSP hover payloads (MarkupContent, MarkedString, or string array).
type HoverContents struct {
	MarkupContent
}

// UnmarshalJSON accepts MarkupContent objects, plain strings, and MarkedString arrays.
func (hc *HoverContents) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	if strings.HasPrefix(trimmed, "\"") {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		hc.Kind = "plaintext"
		hc.Value = s
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var parts []HoverContents
		if err := json.Unmarshal(data, &parts); err != nil {
			return err
		}
		var b strings.Builder
		for i, p := range parts {
			if p.Value == "" {
				continue
			}
			if b.Len() > 0 && i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(p.Value)
		}
		hc.Kind = "markdown"
		hc.Value = b.String()
		return nil
	}
	var obj struct {
		Kind     string `json:"kind"`
		Language string `json:"language"`
		Value    string `json:"value"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	hc.Kind = obj.Kind
	if hc.Kind == "" && obj.Language != "" {
		hc.Kind = "markdown"
	}
	hc.Value = obj.Value
	return nil
}

// Hover represents the result of textDocument/hover.
type Hover struct {
	Contents HoverContents `json:"contents"`
	Range    *Range        `json:"range,omitempty"`
}

// PublishDiagnosticsParams is sent by the server on textDocument/publishDiagnostics.
type PublishDiagnosticsParams struct {
	URI         string       `json:"uri"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

// InitializeResult carries server capabilities returned by initialize.
type InitializeResult struct {
	Capabilities json.RawMessage `json:"capabilities"`
}

// ResponseError describes a JSON-RPC 2.0 error object.
type ResponseError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *ResponseError) Error() string {
	return e.Message
}
