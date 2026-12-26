package mcp

import (
	"encoding/json/v2"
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
