package d2lint

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStripComment(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "full line comment",
			in:   "# top-level comment",
			want: "",
		},
		{
			name: "indented comment",
			in:   "   # indented comment",
			want: "   ",
		},
		{
			name: "hex color preserved and trailing comment stripped",
			in:   "style.fill: #6161FF # accent primary",
			want: "style.fill: #6161FF ",
		},
		{
			name: "hex color before brace",
			in:   "api: API { style.fill: #0D9488; class: container }",
			want: "api: API { style.fill: #0D9488; class: container }",
		},
		{
			name: "eight hex digits is treated as comment",
			in:   "direction: right #deadbeef",
			want: "direction: right ",
		},
		{
			name: "seven word chars after hash is treated as comment",
			in:   "direction: right #abcdefg",
			want: "direction: right ",
		},
		{
			name: "hash inside double quotes preserved",
			in:   `order: "Order #42 — /items/{id}" # real comment`,
			want: `order: "Order #42 — /items/{id}" `,
		},
		{
			name: "escaped quote inside double quotes",
			in:   `order: "Say \"#not-a-comment\" ok" # trailing`,
			want: `order: "Say \"#not-a-comment\" ok" `,
		},
		{
			name: "hash attached to token without whitespace is preserved",
			in:   "link: https://d2lang.com/tour#themes",
			want: "link: https://d2lang.com/tour#themes",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := stripComment(tc.in)
			if got != tc.want {
				t.Fatalf("stripComment(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestLintContentValidC4(t *testing.T) {
	src := `
# C4 Container view
...@shared-classes

title: How does an order reach the database? {
  near: top-center
}
direction: right

classes: {
  person: { style.fill: #6161FF }
  container: { style.fill: #0D9488 }
  database: { style.fill: #EA580C }
}

legend: {
  p: Person
  c: Container
  d: Database
}

buyer: Buyer {
  class: person
}

sys: Order Platform {
  class: boundary
  api: "Orders API [Go / Huma]" { class: container; style.stroke: #6161FF }
  db: {
    class: [database; primary]
    label: "Orders DB [PostgreSQL 16]"
  }
}

buyer -> sys.api: "POST /orders/{id} [HTTPS/JSON]" { style.stroke: #6161FF }
sys.api -> sys.db: "INSERT order #1 [TCP/SQL]"
`
	fails, warns := LintContent(src)
	if len(fails) != 0 {
		t.Fatalf("expected 0 fails, got %v", fails)
	}
	if len(warns) != 0 {
		t.Fatalf("expected 0 warns, got %v", warns)
	}
}

func TestLintContentRules(t *testing.T) {
	t.Run("D1 and D2 and D4", func(t *testing.T) {
		src := `
a: Service A
b: "Service:B"
a -> b
`
		fails, warns := LintContent(src)
		if len(warns) != 0 {
			t.Fatalf("unexpected warns: %v", warns)
		}
		joined := strings.Join(fails, "\n")
		for _, code := range []string{"D1", "D2", "D4 linha 4"} {
			if !strings.Contains(joined, code) {
				t.Errorf("expected %q in fails:\n%s", code, joined)
			}
		}
	})

	t.Run("D5 over 20 nodes warning only", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("title: Large topology\n")
		b.WriteString("direction: down\n")
		for i := range 21 {
			fmt.Fprintf(&b, "n%d: Node %d\n", i, i)
		}
		fails, warns := LintContent(b.String())
		if len(fails) != 0 {
			t.Fatalf("expected 0 fails, got %v", fails)
		}
		if len(warns) != 1 || !strings.Contains(warns[0], "D5 21 nós") {
			t.Fatalf("expected D5 warning, got %v", warns)
		}
	})

	t.Run("D6 multiple classes without legend", func(t *testing.T) {
		src := `
title: Missing legend
direction: right
u: User { class: person }
s: System { class: system }
u -> s: "Uses [HTTPS]"
`
		fails, _ := LintContent(src)
		if len(fails) != 1 || !strings.Contains(fails[0], "D6 2 classes") {
			t.Fatalf("expected D6 failure, got %v", fails)
		}
	})

	t.Run("D7 component mixed with container", func(t *testing.T) {
		src := `
title: Mixed C4 levels
direction: right
legend: { a: A; b: B }
api: "API [Go]" { class: container }
comp: Handler { class: component }
api -> comp: "Calls"
`
		fails, _ := LintContent(src)
		if len(fails) != 1 || !strings.Contains(fails[0], "D7 mistura `component` com `container`") {
			t.Fatalf("expected D7 container+component failure, got %v", fails)
		}
	})

	t.Run("D7 loose component with context fails but scoped inside boundary passes", func(t *testing.T) {
		badSrc := `
title: Unscoped component
direction: right
legend: { a: A; b: B }
u: User { class: person }
ext: IDP { class: system-external }
comp: AuthController { class: component }
u -> comp: "Authenticates [HTTPS]"
comp -> ext: "Verifies token [OIDC]"
`
		fails, _ := LintContent(badSrc)
		if len(fails) != 1 || !strings.Contains(fails[0], "['person', 'system-external']") {
			t.Fatalf("expected D7 loose component failure with sorted context list, got %v", fails)
		}

		goodSrc := `
title: Scoped component inside boundary
direction: right
legend: { a: A; b: B }
u: User { class: person }
api_boundary: API Container {
  class: boundary
  comp: AuthController { class: component }
}
u -> api_boundary.comp: "Authenticates [HTTPS]"
`
		fails, warns := LintContent(goodSrc)
		if len(fails) != 0 || len(warns) != 0 {
			t.Fatalf("expected clean scoped component, got fails=%v warns=%v", fails, warns)
		}
	})

	t.Run("D9 container and database without bracketed technology", func(t *testing.T) {
		src := `
title: Missing tech brackets
direction: right
legend: { a: A; b: B }
api: Orders API { class: container }
db: Orders DB { class: database }
api -> db: "Queries [SQL]"
`
		fails, warns := LintContent(src)
		if len(fails) != 0 {
			t.Fatalf("expected 0 fails, got %v", fails)
		}
		if len(warns) != 2 || !strings.Contains(warns[0], "D9") || !strings.Contains(warns[1], "D9") {
			t.Fatalf("expected 2 D9 warnings, got %v", warns)
		}
	})
}

func TestRunCLI(t *testing.T) {
	t.Run("missing args returns 2", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := Run(nil, &out, &errBuf)
		if code != 2 {
			t.Fatalf("expected exit 2, got %d", code)
		}
		if errBuf.Len() == 0 {
			t.Fatal("expected usage message on stderr")
		}
	})

	t.Run("help returns 0", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := Run([]string{"--help"}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d", code)
		}
		if !strings.Contains(out.String(), "lint-d2") {
			t.Fatalf("expected usage in stdout, got %q", out.String())
		}
	})

	t.Run("missing file returns 2", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := Run([]string{filepath.Join(t.TempDir(), "nope.d2")}, &out, &errBuf)
		if code != 2 {
			t.Fatalf("expected exit 2, got %d", code)
		}
	})

	t.Run("warning file returns 0 and failing file returns 1", func(t *testing.T) {
		dir := t.TempDir()
		warnFile := filepath.Join(dir, "warn.d2")
		failFile := filepath.Join(dir, "fail.d2")

		warnD2 := "title: Orders\ndirection: right\napi: Orders API { class: container }\n"
		failD2 := "a -> b\n"

		if err := os.WriteFile(warnFile, []byte(warnD2), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(failFile, []byte(failD2), 0o644); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		if code := Run([]string{warnFile}, &out, &errBuf); code != 0 {
			t.Fatalf("expected exit 0 for warning-only file, got %d (out=%q err=%q)", code, out.String(), errBuf.String())
		}
		if !strings.Contains(out.String(), "AVISO") || !strings.Contains(out.String(), "OK ") {
			t.Fatalf("unexpected stdout for warn file: %q", out.String())
		}

		out.Reset()
		errBuf.Reset()
		if code := Run([]string{warnFile, failFile}, &out, &errBuf); code != 1 {
			t.Fatalf("expected exit 1 when any file fails, got %d", code)
		}
		if !strings.Contains(out.String(), "FALHA "+failFile) {
			t.Fatalf("expected FALHA line for failFile, got %q", out.String())
		}
	})
}
