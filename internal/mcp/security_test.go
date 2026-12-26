package mcp

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewRedactsLeakedInput(t *testing.T) {
	secret := "ghp_1234567890abcdefghijklmnopqrstuv"
	leakedIso := `{"version":1,"title":"Leaked","scene":{"entities":[{"id":"a","kind":"service","label":"API","detail":"` + secret + `","x":0,"y":0}]}}`
	reqBytes, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "preview_iso",
			"arguments": map[string]any{"spec": leakedIso},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	resps := sendRPC(t, nil, "0.10.0", string(reqBytes))
	isoMap := resps[0]["result"].(map[string]any)["structuredContent"].(map[string]any)["iso"].(map[string]any)
	if !strings.Contains(isoMap["renderError"].(string), "leak-check") {
		t.Fatalf("expected leak-check renderError, got %q", isoMap["renderError"])
	}
	if strings.Contains(isoMap["specJson"].(string), secret) {
		t.Fatalf("leaked secret echoed back in structuredContent.iso.specJson")
	}
	if isoMap["svg"] != "" {
		t.Fatalf("leaked iso preview must not return SVG")
	}
}

func TestRejectsInvalidJSONRPCVersion(t *testing.T) {
	resps := sendRPC(t, nil, "0.10.0", `{"jsonrpc":"1.0","id":1,"method":"ping"}`)
	if len(resps) != 1 {
		t.Fatalf("expected 1 response, got %d", len(resps))
	}
	errObj, ok := resps[0]["error"].(map[string]any)
	if !ok || errObj["code"].(float64) != -32600 {
		t.Fatalf("expected -32600 invalid request error, got %#v", resps[0])
	}
}

func TestPreviewRedactsEscapedDetailTitleAndRawFileRead(t *testing.T) {
	// 1. \u0031-escaped secret inside detail must be caught and redacted.
	reqBytes, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "preview_iso",
			"arguments": map[string]any{
				"spec": `{"version":1,"title":"Secret ghp_1234567890abcdefghijklmnopqrstuv","scene":{"entities":[{"id":"a","kind":"service","label":"API","detail":"ghp_\u0031234567890abcdefghijklmnopqrstuv","x":0,"y":0}]}}`,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	resps := sendRPC(t, nil, "0.10.0", string(reqBytes))
	isoMap := resps[0]["result"].(map[string]any)["structuredContent"].(map[string]any)["iso"].(map[string]any)
	if !strings.Contains(isoMap["renderError"].(string), "leak-check") {
		t.Fatalf("expected leak-check block for escaped detail, got %q", isoMap["renderError"])
	}
	if strings.Contains(isoMap["title"].(string), "ghp_") || isoMap["specJson"].(string) != "" {
		t.Fatalf("secret leaked in title/specJson: %#v", isoMap)
	}

	// 2. Non-JSON local file must never echo raw file bytes on parse failure.
	secretFile := filepath.Join(t.TempDir(), "fake_key")
	marker := "PRIVATE_KEY_MATERIAL_SHOULD_NEVER_ECHO"
	if err := os.WriteFile(secretFile, []byte(marker), 0o600); err != nil {
		t.Fatal(err)
	}
	reqFile, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "preview_iso",
			"arguments": map[string]any{"spec": secretFile},
		},
	})
	resps2 := sendRPC(t, nil, "0.10.0", string(reqFile))
	iso2 := resps2[0]["result"].(map[string]any)["structuredContent"].(map[string]any)["iso"].(map[string]any)
	if strings.Contains(iso2["specJson"].(string), marker) {
		t.Fatalf("raw local file bytes echoed on parse error")
	}
}
