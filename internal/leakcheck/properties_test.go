package leakcheck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/quick"
)

func TestLeakCheckBypassesFixed(t *testing.T) {
	cases := []struct {
		name    string
		ext     string
		content string
		wantHit bool
	}{
		{
			name:    "xml aria-label entity encoded home path",
			ext:     ".svg",
			content: `<svg><g aria-label="/home/&#97;lex/secret"/></svg>`,
			wantHit: true,
		},
		{
			name:    "xml xlink href entity encoded url",
			ext:     ".svg",
			content: `<svg><a xlink:href="htt&#112;s://evil.example.com/x">ok</a></svg>`,
			wantHit: true,
		},
		{
			name:    "duplicate json key hides escaped path",
			ext:     ".json",
			content: `{"text": "/home/\u0061lex/secret", "text": "safe"}`,
			wantHit: true,
		},
		{
			name:    "real email at 2x.io domain",
			ext:     ".txt",
			content: `contact alice@2x.io for access`,
			wantHit: true,
		},
		{
			name:    "retina asset suffix still ignored",
			ext:     ".txt",
			content: `background-image: icon@2x.png`,
			wantHit: false,
		},
		{
			name:    "huge svg y coordinate does not overflow or panic",
			ext:     ".svg",
			content: `<svg><text x="1" y="1e20">hello</text><text x="2" y="1e20">world</text></svg>`,
			wantHit: false,
		},
		{
			name:    "html entity encoded link and aria-label",
			ext:     ".html",
			content: `<html><body><a href="htt&#112;s://evil.example.com/x">ok</a></body></html>`,
			wantHit: true,
		},
		{
			name:    "html entity encoded input value secret",
			ext:     ".html",
			content: `<html><body><input value="ghp_&#49;234567890abcdefghijklmnopqrstuv"></body></html>`,
			wantHit: true,
		},
		{
			name:    "malformed fallback svg entity encoded aria-label",
			ext:     ".svg",
			content: `<svg><text>A & B</text><g aria-label="/home/&#97;lex/secret"/></svg>`,
			wantHit: true,
		},
		{
			name:    "json unicode escaped secret in detail field",
			ext:     ".json",
			content: `{"version":1,"detail":"ghp_\u0031234567890abcdefghijklmnopqrstuv"}`,
			wantHit: true,
		},
		{
			name:    "json unicode escaped email in title field",
			ext:     ".json",
			content: `{"title":"Report alice\u0040corp.com"}`,
			wantHit: true,
		},
		{
			name:    "html body text entity encoded secret email path",
			ext:     ".html",
			content: `<html><body><p>ghp_&#49;234567890abcdefghijklmnopqrstuv</p><td>alice&#64;corp.com</td><div>/home/&#97;lex/secret</div></body></html>`,
			wantHit: true,
		},
		{
			name:    "json multiline split secret in detail field",
			ext:     ".json",
			content: `{"version":1,"detail":"ghp_1234567890\nabcdefghijklmnopqrstuv"}`,
			wantHit: true,
		},
	}

	dir := t.TempDir()
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, "case-"+string(rune('a'+i))+tc.ext)
			if err := os.WriteFile(p, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			var out, errBuf bytes.Buffer
			code := Run([]string{p}, &out, &errBuf)
			if tc.wantHit && code == 0 {
				t.Fatalf("expected leak hit, got clean (out=%s err=%s)", out.String(), errBuf.String())
			}
			if !tc.wantHit && code != 0 {
				t.Fatalf("expected clean, got exit=%d (out=%s err=%s)", code, out.String(), errBuf.String())
			}
		})
	}
}

func TestFindAllWithBoundariesTerminates(t *testing.T) {
	re := regexp.MustCompile(`[a-z]*`)
	prop := func(s string) bool {
		_ = findAllWithBoundaries(s, re, func(string, int, int) bool { return true })
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

func TestBuildReconstructedStreamsNoOverflow(t *testing.T) {
	huge := 1e20
	nan := math.NaN()
	inf := math.Inf(1)
	x := 1.0
	items := []positionedText{
		{text: "a", x: &x, y: &huge},
		{text: "b", x: &x, y: &nan},
		{text: "c", x: &x, y: &inf},
	}
	_ = buildReconstructedStreams(items, nil)
}

func TestBareCRLineSplittingPreservesLineNumbers(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cr.txt")
	if err := os.WriteFile(p, []byte("alice@corp.com\ralice@corp.com"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	if code := Run([]string{p}, &out, &errBuf); code == 0 {
		t.Fatalf("expected leak hits on CR-separated file")
	}
	s := out.String()
	if !strings.Contains(s, ":1:") || !strings.Contains(s, ":2:") {
		t.Fatalf("expected distinct hits on lines 1 and 2, got:\n%s", s)
	}
}

func BenchmarkLeakCheckScanFile(b *testing.B) {
	data, err := os.ReadFile("../../examples/iso/out/checkout-evolution.html")
	if err != nil {
		b.Skip("example html not present")
	}
	tmp := filepath.Join(b.TempDir(), "evo.html")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for b.Loop() {
		_, err := scanFile(tmp, nil, nil)
		if err != nil {
			b.Fatal(err)
		}
	}
}
