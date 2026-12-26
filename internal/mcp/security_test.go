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
	// 1a. Clean title + \u0031-escaped secret ONLY in detail (would fail if JSON reconstruction broke).
	reqEscaped, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "preview_iso",
			"arguments": map[string]any{
				"spec": `{"version":1,"title":"Clean Architecture","scene":{"entities":[{"id":"a","kind":"service","label":"API","detail":"ghp_\u0031234567890abcdefghijklmnopqrstuv","x":0,"y":0}]}}`,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	resps := sendRPC(t, nil, "0.10.0", string(reqEscaped))
	isoMap := resps[0]["result"].(map[string]any)["structuredContent"].(map[string]any)["iso"].(map[string]any)
	if !strings.Contains(isoMap["renderError"].(string), "leak-check") {
		t.Fatalf("expected leak-check block for escaped detail, got %q", isoMap["renderError"])
	}
	if isoMap["specJson"].(string) != "" {
		t.Fatalf("expected empty specJson, got %#v", isoMap["specJson"])
	}

	// 1b. Secret in title must be redacted from title field.
	reqTitle, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "preview_iso",
			"arguments": map[string]any{
				"spec": `{"version":1,"title":"Secret ghp_1234567890abcdefghijklmnopqrstuv","scene":{"entities":[{"id":"a","kind":"service","label":"API","x":0,"y":0}]}}`,
			},
		},
	})
	respsT := sendRPC(t, nil, "0.10.0", string(reqTitle))
	isoT := respsT[0]["result"].(map[string]any)["structuredContent"].(map[string]any)["iso"].(map[string]any)
	if strings.Contains(isoT["title"].(string), "ghp_") || isoT["specJson"].(string) != "" {
		t.Fatalf("secret leaked in title/specJson: %#v", isoT)
	}

	// 2. Non-D2/non-JSON local files must never echo raw file bytes or title on parse failure.
	tmp := t.TempDir()
	marker := "PRIVATE_KEY_MATERIAL_SHOULD_NEVER_ECHO"
	secretFile := filepath.Join(tmp, "fake.env")
	if err := os.WriteFile(secretFile, []byte("API_SECRET = \""+marker+"\" {\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tool, argKey, objKey, rawKey string
	}{
		{"preview_iso", "spec", "iso", "specJson"},
		{"preview_d2", "source", "d2", "source"},
	} {
		reqFile, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      3,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      tc.tool,
				"arguments": map[string]any{tc.argKey: secretFile},
			},
		})
		rs := sendRPC(t, nil, "0.10.0", string(reqFile))
		obj := rs[0]["result"].(map[string]any)["structuredContent"].(map[string]any)[tc.objKey].(map[string]any)
		if strings.Contains(obj[tc.rawKey].(string), marker) {
			t.Fatalf("%s echoed raw local file bytes on parse error", tc.tool)
		}
	}

	badExc := filepath.Join(tmp, "bad.json")
	if err := os.WriteFile(badExc, []byte(`{"type":"not-excalidraw","elements":[{"type":"text","text":"`+marker+`"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	reqExc, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      4,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "preview_excalidraw",
			"arguments": map[string]any{"scene": badExc},
		},
	})
	rsExc := sendRPC(t, nil, "0.10.0", string(reqExc))
	excObj := rsExc[0]["result"].(map[string]any)["structuredContent"].(map[string]any)["excalidraw"].(map[string]any)
	if strings.Contains(excObj["sceneJson"].(string), marker) || strings.Contains(excObj["title"].(string), marker) {
		t.Fatalf("preview_excalidraw leaked local file bytes/title: %#v", excObj)
	}
}
