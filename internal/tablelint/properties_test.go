package tablelint

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseNumericValueScalesUnits(t *testing.T) {
	dir := t.TempDir()

	// 500MB + 500MB = 1GB must PASS T14.
	p1 := filepath.Join(dir, "storage.md")
	t1 := "| Svc | Size (MB) |\n| --- | ---: |\n| A | 500MB |\n| B | 500MB |\n| **Total** | **1GB** |\n"
	if err := os.WriteFile(p1, []byte(t1), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	if code := Run([]string{p1}, &out, &errBuf); code != 0 {
		t.Fatalf("expected 500MB+500MB=1GB to pass, exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// 1k + 2k != 3M must FAIL T14.
	p2 := filepath.Join(dir, "scale.md")
	t2 := "| Svc | Count (n) |\n| --- | ---: |\n| A | 1k |\n| B | 2k |\n| **Total** | **3M** |\n"
	if err := os.WriteFile(p2, []byte(t2), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	code := Run([]string{p2}, &out, &errBuf)
	if code == 0 || !strings.Contains(out.String()+errBuf.String(), "T14") {
		t.Fatalf("expected T14 failure for 1k+2k=3M, exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// Fenced code blocks containing pipe characters must not be parsed as tables.
	p3 := filepath.Join(dir, "fenced.md")
	t3 := "```text\n| fake | table |\n| --- | --- |\n| 1 | 2 |\n```\n\n| Svc | Latência (ms) |\n| --- | ---: |\n| API | 12 |\n"
	if err := os.WriteFile(p3, []byte(t3), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := Run([]string{p3}, &out, &errBuf); code != 0 {
		t.Fatalf("expected fenced pipe block ignored and real table valid, exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// 4-backtick outer fence containing 3-backtick inner fence + inline triple-backtick span.
	p4 := filepath.Join(dir, "nested_fence.md")
	t4 := "````markdown\n```text\n| ignored | table |\n| --- | --- |\n| 1 | 2 |\n```\n````\n\n```code``` inline note\n\n| Svc | Mem (MiB) |\n| --- | ---: |\n| A | 512 KiB |\n| B | 512 KiB |\n| **Total** | **1 MiB** |\n"
	if err := os.WriteFile(p4, []byte(t4), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := Run([]string{p4}, &out, &errBuf); code != 0 {
		t.Fatalf("expected nested fence/inline backticks handled and 512KiB+512KiB=1MiB valid, exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
}
