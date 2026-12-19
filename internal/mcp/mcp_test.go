package mcp

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func sendRPC(t *testing.T, args []string, version string, requests ...string) []map[string]any {
	t.Helper()
	var in bytes.Buffer
	for _, r := range requests {
		in.WriteString(r)
		in.WriteByte('\n')
	}
	var out, errBuf bytes.Buffer
	code := RunWithIO(args, version, &in, &out, &errBuf)
	if code != 0 {
		t.Fatalf("RunWithIO(%v) = %d, stderr=%s", args, code, errBuf.String())
	}
	var responses []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var doc map[string]any
		if err := json.Unmarshal([]byte(line), &doc); err != nil {
			t.Fatalf("invalid JSON response %q: %v", line, err)
		}
		responses = append(responses, doc)
	}
	return responses
}

func TestCLIHelpAndErrors(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		var out, errBuf bytes.Buffer
		if code := RunWithIO([]string{flag}, "0.8.0", strings.NewReader(""), &out, &errBuf); code != 0 {
			t.Fatalf("RunWithIO([%s]) = %d, stderr=%s", flag, code, errBuf.String())
		}
		if !strings.Contains(out.String(), "Usage: vizctl mcp") {
			t.Errorf("help output missing usage header:\n%s", out.String())
		}
	}

	for _, bad := range [][]string{
		{"--app-html"},
		{"--unknown"},
		{"positional"},
	} {
		var out, errBuf bytes.Buffer
		if code := RunWithIO(bad, "0.8.0", strings.NewReader(""), &out, &errBuf); code != 2 {
			t.Errorf("RunWithIO(%v) = %d, want 2", bad, code)
		}
		if errBuf.Len() == 0 {
			t.Errorf("RunWithIO(%v) expected stderr message", bad)
		}
	}
}

func TestStdioMCPWithoutAppHTML(t *testing.T) {
	t.Setenv("VIZCTL_APP_HTML", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	resps := sendRPC(t, nil, "0.8.0",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"resources/read","params":{"uri":"ui://vizctl/app.html"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":6,"method":"no/such/method"}`,
		`not-valid-json`,
	)

	if len(resps) != 7 {
		t.Fatalf("got %d responses, want 7 (notification must produce no reply)", len(resps))
	}

	// 1. initialize
	initRes := resps[0]["result"].(map[string]any)
	info := initRes["serverInfo"].(map[string]any)
	if info["name"] != "vizctl" || info["version"] != "0.8.0" {
		t.Errorf("unexpected serverInfo: %v", info)
	}
	caps := initRes["capabilities"].(map[string]any)
	if _, ok := caps["tools"]; !ok {
		t.Errorf("missing tools capability: %v", caps)
	}
	if _, ok := caps["resources"]; ok {
		t.Errorf("unexpected resources capability when --app-html is unset: %v", caps)
	}

	// 2. ping must preserve empty object result: {}
	if _, ok := resps[1]["result"].(map[string]any); !ok {
		t.Errorf("ping missing result object: %v", resps[1])
	}

	// 3. resources/list returns empty slice
	resList := resps[2]["result"].(map[string]any)
	resources, ok := resList["resources"].([]any)
	if !ok || len(resources) != 0 {
		t.Errorf("expected empty resources array, got %#v", resList["resources"])
	}

	// 4. resources/read returns -32002
	readErr := resps[3]["error"].(map[string]any)
	if int(readErr["code"].(float64)) != -32002 {
		t.Errorf("resources/read error code = %v, want -32002", readErr["code"])
	}

	// 5. tools/list has 5 public tools without _meta
	toolsList := resps[4]["result"].(map[string]any)["tools"].([]any)
	if len(toolsList) != 5 {
		t.Fatalf("tools/list len = %d, want 5 without --app-html", len(toolsList))
	}
	for _, raw := range toolsList {
		tool := raw.(map[string]any)
		if _, hasMeta := tool["_meta"]; hasMeta {
			t.Errorf("tool %v unexpectedly has _meta when --app-html is unset", tool["name"])
		}
	}

	// 6. unknown method -> -32601
	unkErr := resps[5]["error"].(map[string]any)
	if int(unkErr["code"].(float64)) != -32601 {
		t.Errorf("unknown method error code = %v, want -32601", unkErr["code"])
	}

	// 7. parse error -> -32700
	parseErr := resps[6]["error"].(map[string]any)
	if int(parseErr["code"].(float64)) != -32700 {
		t.Errorf("parse error code = %v, want -32700", parseErr["code"])
	}
}

func TestAppHTMLResourceAndMetadata(t *testing.T) {
	tmp := t.TempDir()
	htmlFile := filepath.Join(tmp, "app.html")
	if err := os.WriteFile(htmlFile, []byte("<html><body>v1</body></html>"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("XDG_CONFIG_HOME", tmp)

	// Test via --app-html flag
	resps := sendRPC(t, []string{"--app-html", htmlFile}, "0.8.0",
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"ui://vizctl/app.html"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/list"}`,
	)
	if len(resps) != 4 {
		t.Fatalf("got %d responses, want 4", len(resps))
	}

	// initialize advertises resources
	caps := resps[0]["result"].(map[string]any)["capabilities"].(map[string]any)
	if _, ok := caps["resources"]; !ok {
		t.Errorf("missing resources capability with --app-html: %v", caps)
	}

	// resources/list exposes ui://vizctl/app.html
	resources := resps[1]["result"].(map[string]any)["resources"].([]any)
	if len(resources) != 1 {
		t.Fatalf("resources len = %d, want 1", len(resources))
	}
	r0 := resources[0].(map[string]any)
	if r0["uri"] != appURI || r0["mimeType"] != appMimeType {
		t.Errorf("unexpected resource entry: %v", r0)
	}

	// resources/read returns file contents
	contents := resps[2]["result"].(map[string]any)["contents"].([]any)
	c0 := contents[0].(map[string]any)
	if c0["text"] != "<html><body>v1</body></html>" {
		t.Errorf("resources/read text = %q", c0["text"])
	}

	// tools/list returns 10 tools with UI metadata
	toolsList := resps[3]["result"].(map[string]any)["tools"].([]any)
	if len(toolsList) != 10 {
		t.Fatalf("tools/list len = %d, want 10 with --app-html", len(toolsList))
	}
	byName := make(map[string]map[string]any, len(toolsList))
	for _, raw := range toolsList {
		tool := raw.(map[string]any)
		byName[tool["name"].(string)] = tool
	}

	openMeta := byName["open_vizctl"]["_meta"].(map[string]any)
	if openMeta["ui"].(map[string]any)["resourceUri"] != appURI {
		t.Errorf("open_vizctl missing resourceUri: %v", openMeta)
	}
	if _, ok := openMeta["com.google.antigravity/ui"]; !ok {
		t.Errorf("open_vizctl missing com.google.antigravity/ui entrypoints: %v", openMeta)
	}

	for _, appTool := range []string{"validate_palette_app", "render_chart_app", "render_excalidraw_app", "render_d2_app", "select_profile_app"} {
		meta := byName[appTool]["_meta"].(map[string]any)
		vis := meta["ui"].(map[string]any)["visibility"].([]any)
		if len(vis) != 1 || vis[0] != "app" {
			t.Errorf("%s visibility = %v, want [app]", appTool, vis)
		}
	}

	// Update file on disk and verify VIZCTL_APP_HTML env var reads updated content
	if err := os.WriteFile(htmlFile, []byte("<html><body>v2</body></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VIZCTL_APP_HTML", htmlFile)
	resps2 := sendRPC(t, nil, "0.8.0",
		`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"ui://vizctl/app.html"}}`,
	)
	c1 := resps2[0]["result"].(map[string]any)["contents"].([]any)[0].(map[string]any)
	if c1["text"] != "<html><body>v2</body></html>" {
		t.Errorf("updated resources/read text = %q, want v2", c1["text"])
	}
}

func TestAllToolCallsInProcess(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("VIZCTL_APP_HTML", "")

	// Create a custom named profile "acme"
	acmeDir := filepath.Join(cfg, "vizctl", "profiles", "acme")
	if err := os.MkdirAll(acmeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	acmeTokens := `{
  "profile": "acme",
  "chart_surfaces": {"surface": {"light": "#FFFFFF", "dark": "#0C1516"}},
  "chart_palettes": {"categorical": ["#0072B2", "#D55E00", "#009E73"]}
}`
	if err := os.WriteFile(filepath.Join(acmeDir, "tokens.json"), []byte(acmeTokens), 0o600); err != nil {
		t.Fatal(err)
	}

	calls := []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"preview_palette","arguments":{"colors":["#00826B","#B34323"],"mode":"light"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"validate_palette_app","arguments":{"colors":"#777777,#888888","mode":"light"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"preview_chart","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"render_chart_app","arguments":{"profile":"default"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"preview_excalidraw","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"render_excalidraw_app","arguments":{"strict":false}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"preview_d2","arguments":{"layout":"dagre","sketch":false}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"render_d2_app","arguments":{"layout":"elk"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"select_profile_app","arguments":{"profile":"acme"}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"open_vizctl","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"does_not_exist","arguments":{}}}`,
	}

	resps := sendRPC(t, nil, "0.8.0", calls...)
	if len(resps) != len(calls) {
		t.Fatalf("got %d responses, want %d", len(resps), len(calls))
	}

	// Verify preview_palette
	{
		sc := resps[0]["result"].(map[string]any)["structuredContent"].(map[string]any)
		if sc["activeTab"] != "palette" {
			t.Errorf("preview_palette activeTab = %v", sc["activeTab"])
		}
		if !strings.HasPrefix(sc["vizctlVersion"].(string), "vizctl 0.8.0 ") {
			t.Errorf("unexpected vizctlVersion: %v", sc["vizctlVersion"])
		}
		profs := toStringSlice(sc["availableProfiles"].([]any))
		if !slices.Contains(profs, "default") || !slices.Contains(profs, "acme") {
			t.Errorf("availableProfiles = %v, want default and acme", profs)
		}
		pal := sc["palette"].(map[string]any)
		if pal["ok"] != true {
			t.Errorf("expected palette ok=true, got %v", pal)
		}
	}

	// Verify validate_palette_app failure case
	{
		sc := resps[1]["result"].(map[string]any)["structuredContent"].(map[string]any)
		pal := sc["palette"].(map[string]any)
		if pal["ok"] != false {
			t.Errorf("expected failing palette ok=false, got %v", pal)
		}
	}

	// Verify preview_chart & render_chart_app
	for _, idx := range []int{2, 3} {
		sc := resps[idx]["result"].(map[string]any)["structuredContent"].(map[string]any)
		ch := sc["chart"].(map[string]any)
		if ch["renderError"] != "" {
			t.Errorf("chart[%d] renderError = %q", idx, ch["renderError"])
		}
		if !strings.Contains(ch["lightSvg"].(string), "<svg") || !strings.Contains(ch["darkSvg"].(string), "<svg") {
			t.Errorf("chart[%d] missing light/dark SVG", idx)
		}
		if _, ok := ch["lintItems"].([]any); !ok {
			t.Errorf("chart[%d] lintItems must be JSON array, got %#v", idx, ch["lintItems"])
		}
	}

	// Verify preview_excalidraw & render_excalidraw_app
	for _, idx := range []int{4, 5} {
		sc := resps[idx]["result"].(map[string]any)["structuredContent"].(map[string]any)
		ex := sc["excalidraw"].(map[string]any)
		if ex["renderError"] != "" {
			t.Errorf("excalidraw[%d] renderError = %q", idx, ex["renderError"])
		}
		if !strings.Contains(ex["svg"].(string), "<svg") {
			t.Errorf("excalidraw[%d] missing SVG", idx)
		}
		if _, ok := ex["lintItems"].([]any); !ok {
			t.Errorf("excalidraw[%d] lintItems must be JSON array, got %#v", idx, ex["lintItems"])
		}
	}

	// Verify preview_d2 & render_d2_app
	for _, idx := range []int{6, 7} {
		sc := resps[idx]["result"].(map[string]any)["structuredContent"].(map[string]any)
		d2 := sc["d2"].(map[string]any)
		if d2["renderError"] != "" {
			t.Errorf("d2[%d] renderError = %q", idx, d2["renderError"])
		}
		if !strings.Contains(d2["svg"].(string), "<svg") {
			t.Errorf("d2[%d] missing SVG", idx)
		}
		if _, ok := d2["lintItems"].([]any); !ok {
			t.Errorf("d2[%d] lintItems must be JSON array, got %#v", idx, d2["lintItems"])
		}
	}

	// Verify select_profile_app switches to acme
	{
		sc := resps[8]["result"].(map[string]any)["structuredContent"].(map[string]any)
		if sc["activeProfile"] != "acme" {
			t.Errorf("select_profile_app activeProfile = %v, want acme", sc["activeProfile"])
		}
		pal := sc["palette"].(map[string]any)
		cols := toStringSlice(pal["colors"].([]any))
		if len(cols) != 3 || cols[0] != "#0072B2" {
			t.Errorf("select_profile_app colors = %v, want acme palette", cols)
		}
	}

	// Verify open_vizctl
	{
		sc := resps[9]["result"].(map[string]any)["structuredContent"].(map[string]any)
		if sc["palette"] == nil || sc["chart"] == nil || sc["tokens"] == nil {
			t.Errorf("open_vizctl missing palette/chart/tokens: %v", sc)
		}
	}

	// Verify unknown tool
	{
		res := resps[10]["result"].(map[string]any)
		if res["isError"] != true {
			t.Errorf("unknown tool expected isError=true, got %v", res)
		}
	}
}

func toStringSlice(in []any) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
