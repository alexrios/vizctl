package leakcheck

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// Exact 12-field-anatomy.svg fixture with interleaved y=94 label segments and y=132 ✓/~/✗ badges.
const fieldAnatomySVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 840 548" width="840" height="548" font-family="-apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif" font-size="14" fill="#222222">
<title>What does the desk do with each part of a scanned tool label?</title>
<defs><marker id="ah" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="#555555"/></marker><marker id="ah-blue" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="#0072B2"/></marker></defs>
<rect x="0" y="0" width="840" height="548" fill="#FEFEFE"/>
<text x="20" y="32" font-size="16" font-weight="bold">What does the desk do with each part of a scanned tool label?</text>
<text x="20" y="54" font-size="13" fill="#555555">One label, scanned at the north desk on 2026-12-08 at 14:02</text>
<rect x="40" y="70" width="380.4140625" height="36" rx="4" fill="#F2F2F2" stroke="#BBBBBB" stroke-width="1"/>
<text x="52" y="94" font-size="16" fill="#222222">north</text>
<text x="76.08203125" y="132" font-size="15" font-weight="bold" text-anchor="middle">✓</text>
<text x="100.1640625" y="94" font-size="16" fill="#777777">/</text>
<text x="109.796875" y="94" font-size="16" fill="#222222">DRL-0042</text>
<text x="148.328125" y="132" font-size="15" font-weight="bold" text-anchor="middle">✓</text>
<text x="186.859375" y="94" font-size="16" fill="#777777">/</text>
<text x="196.4921875" y="94" font-size="16" fill="#222222">3</text>
<text x="201.30859375" y="132" font-size="15" font-weight="bold" text-anchor="middle">✓</text>
<text x="206.125" y="94" font-size="16" fill="#777777">?</text>
<text x="215.7578125" y="94" font-size="16" fill="#222222">due=2026-12-15</text>
<text x="283.1875" y="132" font-size="15" font-weight="bold" text-anchor="middle">~</text>
<text x="350.6171875" y="94" font-size="16" fill="#777777">&amp;</text>
<text x="360.25" y="94" font-size="16" fill="#222222">m=881</text>
<text x="384.33203125" y="132" font-size="15" font-weight="bold" text-anchor="middle">✗</text>
<text x="48" y="528">✓ solid: read and checked</text>
<text x="278" y="528">~ dashed: read, then ignored</text>
<text x="528" y="528">✗ dotted: refused</text>
</svg>`

func TestFieldAnatomySVGCleanAndRowReconstruction(t *testing.T) {
	dir := t.TempDir()
	cleanSVG := filepath.Join(dir, "12-field-anatomy.svg")
	if err := os.WriteFile(cleanSVG, []byte(fieldAnatomySVG), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	if code := Run([]string{cleanSVG}, &out, &errBuf); code != 0 {
		t.Fatalf("expected 12-field-anatomy.svg to be clean (exit 0), got %d:\nout=%s\nerr=%s", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "leak_check: clean") {
		t.Fatalf("expected clean output, got %q", out.String())
	}

	// Verify tilde at y=132 followed directly in DOM by "/segment/" at y=94 does NOT false-positive,
	// while visual row reconstruction at y=94 sorted by x catches a leak split across interleaved badges.
	cleanInterleavedTilde := `<svg xmlns="http://www.w3.org/2000/svg">
<text x="10" y="132">~</text>
<text x="20" y="94">/orders/</text>
</svg>`
	tildeFile := filepath.Join(dir, "tilde-different-y.svg")
	if err := os.WriteFile(tildeFile, []byte(cleanInterleavedTilde), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := Run([]string{tildeFile}, &out, &errBuf); code != 0 {
		t.Fatalf("expected tilde on separate y row to be clean, got %d: %s", code, out.String())
	}

	// Leak split across y=94 in out-of-order DOM x positions with interleaved y=132 badges.
	leakyFieldAnatomy := `<svg xmlns="http://www.w3.org/2000/svg">
<text x="180" y="94">corp</text>
<text x="70" y="132">✓</text>
<text x="50" y="94">alice</text>
<text x="115" y="132">~</text>
<text x="100" y="94">@internal.</text>
</svg>`
	leakySVG := filepath.Join(dir, "leaky-anatomy.svg")
	if err := os.WriteFile(leakySVG, []byte(leakyFieldAnatomy), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := Run([]string{leakySVG}, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 on row-reconstructed leak, got %d (out=%q err=%q)", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "[email]") || !strings.Contains(out.String(), "svg-text") {
		t.Fatalf("expected [email] svg-text hit, got %q", out.String())
	}
}

func TestAdversarialURLs(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		allowCLI []string
		wantCode int
		wantCat  string
	}{
		{
			name:     "userinfo authority bypass on allowed w3.org host",
			content:  "See http://www.w3.org:@internal.corp/secret for schema",
			wantCode: 1,
			wantCat:  "[url]",
		},
		{
			name:     "username@allowed host userinfo leak",
			content:  "Fetch https://token@www.w3.org/2000/svg",
			wantCode: 1,
			wantCat:  "[url]",
		},
		{
			name:     "empty userinfo @allowed host",
			content:  "Fetch https://@www.w3.org/2000/svg",
			wantCode: 1,
			wantCat:  "[url]",
		},
		{
			name:     "backslash in authority bypass",
			content:  `Fetch http://www.w3.org\evil.corp/secret`,
			wantCode: 1,
			wantCat:  "[url]",
		},
		{
			name:     "gist.github.com is NOT in default allow-list",
			content:  "Diagram source: https://gist.github.com/u/s",
			wantCode: 1,
			wantCat:  "[url]",
		},
		{
			name:     "gist.githubusercontent.com is NOT in default allow-list",
			content:  "Raw asset: https://gist.githubusercontent.com/u/1/raw/a.svg",
			wantCode: 1,
			wantCat:  "[url]",
		},
		{
			name:     "allowed default hosts and balanced markdown parens and XML entities",
			content:  `[Spec](https://vega.github.io/schema/vega-lite/v5.json) and "http://www.w3.org/2000/svg&quot; and http://[::1]:8080/health and https://d2lang.com/tour_(v2).`,
			wantCode: 0,
		},
		{
			name:     "custom allow-host permits internal domain",
			content:  "Docs at https://docs.example.org/arch",
			allowCLI: []string{"--allow-host", "docs.example.org"},
			wantCode: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			f := filepath.Join(dir, "doc.md")
			if err := os.WriteFile(f, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			args := append([]string{f}, tc.allowCLI...)
			var out, errBuf bytes.Buffer
			code := Run(args, &out, &errBuf)
			if code != tc.wantCode {
				t.Fatalf("got code %d, want %d (out=%q err=%q)", code, tc.wantCode, out.String(), errBuf.String())
			}
			if tc.wantCat != "" && !strings.Contains(out.String(), tc.wantCat) {
				t.Fatalf("expected category %s in stdout, got %q", tc.wantCat, out.String())
			}
			// Ensure URL userinfo is NOT double-tagged as [email].
			if tc.wantCat == "[url]" && strings.Contains(out.String(), "[email]") {
				t.Fatalf("URL userinfo must not double-tag as [email]: %q", out.String())
			}
		})
	}
}

func TestBuiltInDetectorsAndAssetFilter(t *testing.T) {
	t.Run("asset retina filenames do not trigger email false positives", func(t *testing.T) {
		dir := t.TempDir()
		f := filepath.Join(dir, "clean.d2")
		content := `
icon1: logo@2x.png
icon2: hero@3x.svg
icon3: banner@1.5x.webp
icon4: glyph@dark.woff2
`
		if err := os.WriteFile(f, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		var out, errBuf bytes.Buffer
		if code := Run([]string{f}, &out, &errBuf); code != 0 {
			t.Fatalf("expected exit 0 for retina asset names, got %d: %s", code, out.String())
		}
	})

	t.Run("paths emails and secrets detected with exact boundaries", func(t *testing.T) {
		dir := t.TempDir()
		f := filepath.Join(dir, "leaks.txt")
		content := strings.Join([]string{
			"mac path: /Users/jane.doe/project",
			"linux path: /home/deploy_user/.ssh",
			`win path: C:\Users\alice\diagram.d2`,
			"container: /workspace/src",
			"root dir: /root/.config",
			"tilde dir: ~/.agents/skills/",
			"not a path: foo/Users/bar or ~~/.agents/",
			"email: eng.lead+arch@corp-internal.io",
			"aws1: AKIAIOSFODNN7EXAMPLE",
			"aws2: ASIAIOSFODNN7EXAMPLE",
			"gitlab: glpat-1234567890abcdefghij",
			"gh1: ghp_1234567890abcdefghijklmnopqrstuv",
			"gh2: github_pat_1234567890abcdefghij",
			"slack: xoxb-1234567890-abcdef",
			"pem: -----BEGIN RSA PRIVATE KEY-----",
		}, "\n")
		if err := os.WriteFile(f, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		code := Run([]string{f}, &out, &errBuf)
		if code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
		got := out.String()
		if strings.Contains(got, "not a path") {
			t.Fatalf("boundary check failed on non-path line:\n%s", got)
		}
		if gotCount := strings.Count(got, "[path]"); gotCount != 6 {
			t.Errorf("expected 6 [path] hits, got %d:\n%s", gotCount, got)
		}
		if gotCount := strings.Count(got, "[email]"); gotCount != 1 {
			t.Errorf("expected 1 [email] hit, got %d:\n%s", gotCount, got)
		}
		if gotCount := strings.Count(got, "[secret]"); gotCount != 7 {
			t.Errorf("expected 7 [secret] hits, got %d:\n%s", gotCount, got)
		}
	})
}

func TestSplitTokenSVGHTMLAndExcalidraw(t *testing.T) {
	t.Run("split tspan in strict SVG and malformed HTML5 fallback", func(t *testing.T) {
		dir := t.TempDir()
		svgFile := filepath.Join(dir, "split.svg")
		svgContent := `<svg xmlns="http://www.w3.org/2000/svg">
  <text x="10" y="20"><tspan>/Users/</tspan><tspan>secret_owner</tspan></text>
</svg>`
		if err := os.WriteFile(svgFile, []byte(svgContent), 0o644); err != nil {
			t.Fatal(err)
		}

		htmlFile := filepath.Join(dir, "malformed.html")
		htmlContent := `<!DOCTYPE html>
<html><head><meta charset="utf-8"><script>if (a < title) { console.log("ok"); }</script></head>
<body>
<svg viewBox="0 0 100 100">
  <text x=10 y=20><tspan>glpat-abcdef01234</tspan><tspan>56789abcdefghij</tspan>
</svg>`
		if err := os.WriteFile(htmlFile, []byte(htmlContent), 0o644); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		if code := Run([]string{svgFile, htmlFile}, &out, &errBuf); code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
		if !strings.Contains(out.String(), "[path] "+svgFile+":svg-text:") {
			t.Errorf("expected split SVG path leak, got:\n%s", out.String())
		}
		if !strings.Contains(out.String(), "[secret] "+htmlFile+":svg-text:") {
			t.Errorf("expected split HTML fallback secret leak, got:\n%s", out.String())
		}
	})

	t.Run("split Excalidraw JSON text and link nodes", func(t *testing.T) {
		dir := t.TempDir()
		excalidrawFile := filepath.Join(dir, "board.excalidraw")
		excalidrawJSON := `{
  "type": "excalidraw",
  "elements": [
    {"type": "text", "x": 100, "y": 50, "text": "dev.user@\ninternal"},
    {"type": "text", "x": 180, "y": 50, "text": ".corp.io"},
    {"type": "rectangle", "x": 10, "y": 10, "link": "https://jira.internal.corp/browse/SEC-9"}
  ]
}`
		if err := os.WriteFile(excalidrawFile, []byte(excalidrawJSON), 0o644); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		if code := Run([]string{excalidrawFile}, &out, &errBuf); code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
		// Note: link is also on single line (Pass 1) while split email is found via json-text (Pass 2).
		if !strings.Contains(out.String(), "[email] "+excalidrawFile+":json-text:") {
			t.Errorf("expected split Excalidraw email leak via json-text, got:\n%s", out.String())
		}
		if !strings.Contains(out.String(), "[url]") {
			t.Errorf("expected Excalidraw disallowed link hit, got:\n%s", out.String())
		}
	})
}

func TestDenyListAndIntermixedCLI(t *testing.T) {
	t.Run("deny-list inside target directory exits 2", func(t *testing.T) {
		targetDir := t.TempDir()
		insideDeny := filepath.Join(targetDir, "sub", "deny.txt")
		if err := os.MkdirAll(filepath.Dir(insideDeny), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(insideDeny, []byte("codename\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "a.md"), []byte("ok\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		code := Run([]string{targetDir, "--deny-list", insideDeny}, &out, &errBuf)
		if code != 2 {
			t.Fatalf("expected exit 2 when deny-list is inside target dir, got %d (err=%q)", code, errBuf.String())
		}
		if !strings.Contains(errBuf.String(), "resolves inside scanned target") {
			t.Fatalf("expected containment guard message, got %q", errBuf.String())
		}
	})

	t.Run("deny-list matching target file via symlink exits 2", func(t *testing.T) {
		outer := t.TempDir()
		denyFile := filepath.Join(outer, "deny.txt")
		if err := os.WriteFile(denyFile, []byte("secret\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		linkFile := filepath.Join(outer, "linked.txt")
		if err := os.Symlink(denyFile, linkFile); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		code := Run([]string{linkFile, "--deny-list=" + denyFile}, &out, &errBuf)
		if code != 2 {
			t.Fatalf("expected exit 2 when deny-list matches target via symlink, got %d", code)
		}
	})

	t.Run("intermixed flags word and substring rules and ALLOW_HOSTS env", func(t *testing.T) {
		denyDir := t.TempDir()
		scanDir := t.TempDir()

		denyFile := filepath.Join(denyDir, "deny.txt")
		denyContent := `
# Confidential project terms
word:apollo
internal-codename
`
		if err := os.WriteFile(denyFile, []byte(denyContent), 0o644); err != nil {
			t.Fatal(err)
		}

		cleanFile := filepath.Join(scanDir, "clean.md")
		// "apollonian" must NOT trigger word:apollo; env host + CLI host must both pass.
		cleanText := "apollonian geometry https://env.allowed.test/doc https://cli.allowed.test/doc\n"
		if err := os.WriteFile(cleanFile, []byte(cleanText), 0o644); err != nil {
			t.Fatal(err)
		}

		t.Setenv("ALLOW_HOSTS", "env.allowed.test, extra.allowed.test")

		var out, errBuf bytes.Buffer
		// Positional path BEFORE --deny-list and --allow-host= (intermixed order).
		code := Run(
			[]string{cleanFile, "--deny-list", denyFile, "--allow-host=cli.allowed.test"},
			&out,
			&errBuf,
		)
		if code != 0 {
			t.Fatalf("expected clean exit 0, got %d (out=%q err=%q)", code, out.String(), errBuf.String())
		}

		dirtyFile := filepath.Join(scanDir, "dirty.md")
		if err := os.WriteFile(dirtyFile, []byte("Project APOLLO uses INTERNAL-CODENAME-v2.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		errBuf.Reset()
		code = Run(
			[]string{"--allow-host", "cli.allowed.test", scanDir, "--deny-list=" + denyFile},
			&out,
			&errBuf,
		)
		if code != 1 {
			t.Fatalf("expected exit 1 on deny hits, got %d", code)
		}
		if gotCount := strings.Count(out.String(), "[deny]"); gotCount != 2 {
			t.Fatalf("expected 2 [deny] hits, got %d:\n%s", gotCount, out.String())
		}
	})
}

func TestBinarySkipUTF16AndIgnoredDirs(t *testing.T) {
	dir := t.TempDir()

	// Ignored directory containing a secret should be skipped.
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "config"), []byte("/Users/git_secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Binary extension (.png) and NUL-byte unknown extension (.bin) should be skipped.
	if err := os.WriteFile(filepath.Join(dir, "img.png"), []byte("/Users/png_ignored"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blob.dat"), []byte("header\x00/Users/nul_ignored"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	if code := Run([]string{dir}, &out, &errBuf); code != 0 {
		t.Fatalf("expected exit 0 with only ignored/binary files, got %d: %s", code, out.String())
	}

	// UTF-16LE BOM text file containing a leak MUST be decoded and scanned (despite 0x00 bytes).
	utf16Runes := utf16.Encode([]rune("UTF-16 leak: /Users/utf16_owner/key\n"))
	utf16Bytes := []byte{0xFF, 0xFE}
	for _, u := range utf16Runes {
		var buf [2]byte
		binary.LittleEndian.PutUint16(buf[:], u)
		utf16Bytes = append(utf16Bytes, buf[:]...)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), utf16Bytes, 0o644); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run([]string{dir}, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 on UTF-16LE leak, got %d (out=%q err=%q)", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "/Users/utf16_owner/key") {
		t.Fatalf("expected UTF-16 leak snippet, got %q", out.String())
	}
}

func TestEntityEscapesBareURLContinuationAndCLIEdgeCases(t *testing.T) {
	t.Run("unicode escaped JSON and XML charref bypasses are caught", func(t *testing.T) {
		dir := t.TempDir()
		jsonFile := filepath.Join(dir, "escaped.excalidraw")
		// Raw lines contain \u0040 instead of '@', so only Pass 2 JSON decoding exposes them.
		rawJSON := `{"elements":[{"text":"sec.ops\u0040corp-private.net"},{"link":"http://www.w3.org:\u0040evil.corp/p"}]}`
		if err := os.WriteFile(jsonFile, []byte(rawJSON), 0o644); err != nil {
			t.Fatal(err)
		}

		svgFile := filepath.Join(dir, "entity.svg")
		rawSVG := `<svg xmlns="http://www.w3.org/2000/svg"><text>owner&#x40;secret-domain.io</text></svg>`
		if err := os.WriteFile(svgFile, []byte(rawSVG), 0o644); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		if code := Run([]string{jsonFile, svgFile}, &out, &errBuf); code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
		got := out.String()
		if !strings.Contains(got, "[url] "+jsonFile+":json-link:") {
			t.Errorf("expected json-link hit, got:\n%s", got)
		}
		if !strings.Contains(got, "[email] "+jsonFile+":json-text:") {
			t.Errorf("expected json-text hit, got:\n%s", got)
		}
		if !strings.Contains(got, "[email] "+svgFile+":svg-text:") {
			t.Errorf("expected svg-text entity hit, got:\n%s", got)
		}
	})

	t.Run("bare allowed URL adjacent join prevents false positive on prose but catches @host continuation", func(t *testing.T) {
		dir := t.TempDir()
		cleanSVG := filepath.Join(dir, "bare-clean.svg")
		cleanContent := `<svg xmlns="http://www.w3.org/2000/svg">
<text>https://www.w3.org</text><text>Specification</text>
<text>logo@2x.png</text><text>Caption</text>
</svg>`
		if err := os.WriteFile(cleanSVG, []byte(cleanContent), 0o644); err != nil {
			t.Fatal(err)
		}
		var out, errBuf bytes.Buffer
		if code := Run([]string{cleanSVG}, &out, &errBuf); code != 0 {
			t.Fatalf("expected clean exit 0, got %d: %s", code, out.String())
		}

		bypassSVG := filepath.Join(dir, "bare-bypass.svg")
		bypassContent := `<svg xmlns="http://www.w3.org/2000/svg"><text>https://www.w3.org</text><text>@evil.internal/x</text></svg>`
		if err := os.WriteFile(bypassSVG, []byte(bypassContent), 0o644); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		errBuf.Reset()
		if code := Run([]string{bypassSVG}, &out, &errBuf); code != 1 || !strings.Contains(out.String(), "[url]") {
			t.Fatalf("expected split @evil.internal continuation to be caught, code=%d out=%q", code, out.String())
		}
	})

	t.Run("default dot path help and CLI error codes", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "diagram.d2"), []byte("title: Clean\ndirection: right\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)

		var out, errBuf bytes.Buffer
		if code := Run(nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "leak_check: clean (.)") {
			t.Fatalf("expected default '.' scan to pass, code=%d out=%q err=%q", code, out.String(), errBuf.String())
		}

		out.Reset()
		errBuf.Reset()
		if code := Run([]string{"--help"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "Usage: vizctl leak-check") {
			t.Fatalf("expected --help exit 0, code=%d out=%q", code, out.String())
		}

		badCases := [][]string{
			{"--unknown-flag"},
			{"--deny-list"},
			{"--deny-list="},
			{"--allow-host"},
			{"nonexistent-file.svg"},
		}
		for _, args := range badCases {
			out.Reset()
			errBuf.Reset()
			if code := Run(args, &out, &errBuf); code != 2 {
				t.Errorf("Run(%v) = %d, want 2", args, code)
			}
		}

		// Empty word: entry in deny-list exits 2.
		badDeny := filepath.Join(t.TempDir(), "bad-deny.txt")
		if err := os.WriteFile(badDeny, []byte("word:   \n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		errBuf.Reset()
		if code := Run([]string{".", "--deny-list", badDeny}, &out, &errBuf); code != 2 {
			t.Errorf("expected empty word: rule to exit 2, got %d", code)
		}

		// Long line snippet centering and UTF-16BE decoding.
		longLine := strings.Repeat("a ", 120) + "/Users/deep_secret/file " + strings.Repeat("b ", 120)
		longFile := filepath.Join(dir, "-dash-name.txt")
		utf16Runes := utf16.Encode([]rune(longLine))
		beBytes := []byte{0xFE, 0xFF}
		for _, u := range utf16Runes {
			var buf [2]byte
			binary.BigEndian.PutUint16(buf[:], u)
			beBytes = append(beBytes, buf[:]...)
		}
		if err := os.WriteFile(longFile, beBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		errBuf.Reset()
		if code := Run([]string{"--", "-dash-name.txt"}, &out, &errBuf); code != 1 {
			t.Fatalf("expected exit 1 on '-- -dash-name.txt', got %d (err=%q)", code, errBuf.String())
		}
		if !strings.Contains(out.String(), "...") || !strings.Contains(out.String(), "/Users/deep_secret/file") {
			t.Fatalf("expected truncated centered snippet, got %q", out.String())
		}
	})
}
