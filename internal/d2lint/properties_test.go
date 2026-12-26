package d2lint

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmptyQuotedEdgeLabelFailsD4(t *testing.T) {
	p := filepath.Join(t.TempDir(), "empty_label.d2")
	src := "title: Empty edge\ndirection: right\nlegend: { label: \"Legend\" }\na: Service A\nb: Service B\na -> b: \"\"\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := Run([]string{p}, &out, &errBuf)
	if code == 0 || !strings.Contains(out.String()+errBuf.String(), "D4") {
		t.Fatalf("expected D4 failure for empty quoted edge label, exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
}

func TestNestedTitleDoesNotSatisfyTopLevelD1(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nested_title.d2")
	src := "vars: {\n  title: Fake nested title\n}\ndirection: right\nlegend: { label: \"Legend\" }\na: A\nb: B\na -> b: call\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := Run([]string{p}, &out, &errBuf)
	if code == 0 || !strings.Contains(out.String()+errBuf.String(), "D1") {
		t.Fatalf("expected D1 failure when title is only nested inside vars, exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
}
