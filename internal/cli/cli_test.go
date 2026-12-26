package cli

import (
	"slices"
	"testing"
)

func TestScannerInterleavedAndEndOfFlags(t *testing.T) {
	args := []string{"pos1", "--foo=bar", "--baz", "qux", "--flag", "--bool=false", "--", "--not-a-flag", "-"}
	sc := NewScanner(args)

	var positionals []string
	got := map[string]string{}
	for sc.Next() {
		if !sc.IsFlag() {
			positionals = append(positionals, sc.Raw())
			continue
		}
		switch sc.Name() {
		case "--foo", "--baz":
			v, err := sc.Value()
			if err != nil {
				t.Fatal(err)
			}
			got[sc.Name()] = v
		case "--flag", "--bool":
			b, err := sc.Bool()
			if err != nil {
				t.Fatal(err)
			}
			if b {
				got[sc.Name()] = "true"
			} else {
				got[sc.Name()] = "false"
			}
		default:
			t.Fatalf("unexpected flag %q", sc.Name())
		}
	}
	wantPos := []string{"pos1", "--not-a-flag", "-"}
	if !slices.Equal(positionals, wantPos) {
		t.Fatalf("positionals = %v, want %v", positionals, wantPos)
	}
	for k, want := range map[string]string{"--foo": "bar", "--baz": "qux", "--flag": "true", "--bool": "false"} {
		if got[k] != want {
			t.Fatalf("flag %s = %q, want %q", k, got[k], want)
		}
	}
}

func TestScannerErrors(t *testing.T) {
	sc := NewScanner([]string{"--x"})
	if !sc.Next() {
		t.Fatal("expected token")
	}
	if _, err := sc.Value(); err == nil {
		t.Fatal("expected missing value error")
	}

	sc = NewScanner([]string{"--x="})
	if !sc.Next() {
		t.Fatal("expected token")
	}
	if _, err := sc.NonEmptyValue(); err == nil {
		t.Fatal("expected empty value error")
	}

	sc = NewScanner([]string{"--b=maybe"})
	if !sc.Next() {
		t.Fatal("expected token")
	}
	if _, err := sc.Bool(); err == nil {
		t.Fatal("expected invalid bool error")
	}
}
