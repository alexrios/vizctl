package palette

import (
	"bytes"
	"strings"
	"testing"
)

func TestValidatePaletteBrandParity(t *testing.T) {
	t.Parallel()

	const categorica = "#0072B2,#D55E00,#009E73,#C026D3,#A16207,#0284C7"
	const ordinalLight = "#60A5FA,#3B82F6,#2563EB,#1E40AF,#172554"
	const ordinalDark = "#DBEAFE,#93C5FD,#60A5FA,#3B82F6,#2563EB"

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
	}{
		{
			name:     "categorica light positional before flags",
			args:     []string{categorica, "--mode", "light"},
			wantCode: 0,
			wantOut: `Paleta (light, superfície #FFFFFF, categórica, pares adjacent): 6 cores
  [PASS] Banda de luminosidade      6 dentro de L 0.43..0.77
  [PASS] Croma mínimo               todos >= 0.1
  [PASS] Separação CVD              pior par adjacent #D55E00 x #009E73 dE 11.0 (deutan); alvo >= 8.0, piso 6.0
  [PASS] Piso visão normal          pior par adjacent #D55E00 x #009E73 dE 25.8; piso 15.0
  [PASS] Contraste vs superfície    todos >= 3.0:1
  -> OK
`,
		},
		{
			name:     "categorica dark with explicit surface",
			args:     []string{categorica, "--mode", "dark", "--surface", "#0F172A"},
			wantCode: 0,
			wantOut: `Paleta (dark, superfície #0F172A, categórica, pares adjacent): 6 cores
  [PASS] Banda de luminosidade      6 dentro de L 0.48..0.67
  [PASS] Croma mínimo               todos >= 0.1
  [PASS] Separação CVD              pior par adjacent #D55E00 x #009E73 dE 11.0 (deutan); alvo >= 8.0, piso 6.0
  [PASS] Piso visão normal          pior par adjacent #D55E00 x #009E73 dE 25.8; piso 15.0
  [PASS] Contraste vs superfície    todos >= 3.0:1
  -> OK
`,
		},
		{
			name:     "ordinal light ramp",
			args:     []string{ordinalLight, "--ordinal"},
			wantCode: 0,
			wantOut: `Paleta (light, superfície #FFFFFF, rampa ordinal): 5 cores
  [PASS] L monótona                 degraus em ordem
  [PASS] Delta L adjacente          todos >= 0.06
  [PASS] Contraste do extremo claro #60A5FA a 2.54:1 vs superfície; piso 2.0:1
  [PASS] Matiz único                amplitude de matiz 13 graus; limite 40
  -> OK
`,
		},
		{
			name:     "ordinal dark ramp flags before positional",
			args:     []string{"--mode=dark", "--ordinal", ordinalDark},
			wantCode: 0,
			wantOut: `Paleta (dark, superfície #0F172A, rampa ordinal): 5 cores
  [PASS] L monótona                 degraus em ordem
  [PASS] Delta L adjacente          todos >= 0.06
  [PASS] Contraste do extremo claro #2563EB a 3.45:1 vs superfície; piso 2.0:1
  [PASS] Matiz único                amplitude de matiz 11 graus; limite 40
  -> OK
`,
		},
		{
			name:     "first 3 slots with --pairs all",
			args:     []string{"#0072B2,#D55E00,#009E73", "--pairs", "all"},
			wantCode: 0,
			wantOut:  "  -> OK\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("Run(%v) = %d, want %d; stderr=%q stdout=%q", tc.args, code, tc.wantCode, stderr.String(), stdout.String())
			}
			if stderr.Len() != 0 {
				t.Fatalf("unexpected stderr: %q", stderr.String())
			}
			if tc.name == "first 3 slots with --pairs all" {
				if !strings.HasSuffix(stdout.String(), tc.wantOut) {
					t.Fatalf("stdout=%q does not end with %q", stdout.String(), tc.wantOut)
				}
				return
			}
			if stdout.String() != tc.wantOut {
				t.Fatalf("stdout mismatch:\ngot:\n%s\nwant:\n%s", stdout.String(), tc.wantOut)
			}
		})
	}
}

func TestValidatePaletteTritanAndFailures(t *testing.T) {
	t.Parallel()

	t.Run("tritan flag detects blue-yellow tritanopia collision", func(t *testing.T) {
		t.Parallel()
		// #007788 (teal) and #0066AA (blue) collapse much closer under tritanopia.
		var outDefault, errDefault bytes.Buffer
		_ = Run([]string{"#0072B2,#D55E00,#009E73", "--tritan"}, &outDefault, &errDefault)
		if !strings.Contains(outDefault.String(), "Separação CVD") {
			t.Fatalf("expected Separação CVD line, got %q", outDefault.String())
		}

		// Two colors specifically close under tritanopia: #2A788E and #228860
		var outTritan, errTritan bytes.Buffer
		code := Run([]string{"#2A788E,#228860", "--tritan"}, &outTritan, &errTritan)
		if code != 1 {
			t.Fatalf("expected tritan collision to exit 1, got %d; out=%s", code, outTritan.String())
		}
		if !strings.Contains(outTritan.String(), "(tritan)") {
			t.Fatalf("expected worst CVD pair under tritan, got:\n%s", outTritan.String())
		}
	})

	t.Run("categorical failures on lightness, chroma, and collision", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		// #FBBF24 is too bright (L ~0.84), #555555 is gray (chroma 0), and repeating #0072B2 collides (dE 0).
		code := Run([]string{"#FBBF24,#555555,#0072B2,#0072B2"}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
		got := stdout.String()
		for _, sub := range []string{
			"[FAIL] Banda de luminosidade",
			"[FAIL] Croma mínimo",
			"[FAIL] Separação CVD",
			"[FAIL] Piso visão normal",
			"[WARN] Contraste vs superfície",
			"-> FALHA: corrija os itens marcados",
		} {
			if !strings.Contains(got, sub) {
				t.Errorf("missing %q in output:\n%s", sub, got)
			}
		}
	})

	t.Run("contrast WARN passes with exit 0 when other checks pass", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		// Custom light-ish surface #E8E8E8 drops #65A30D below 3.0:1 contrast (WARN) while keeping L/chroma/dE valid.
		code := Run([]string{"#0072B2,#65A30D", "--surface", "#E8E8E8"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("expected WARN-only to exit 0, got %d; out:\n%s", code, stdout.String())
		}
		if !strings.Contains(stdout.String(), "[WARN] Contraste vs superfície") {
			t.Fatalf("expected WARN contrast line, got:\n%s", stdout.String())
		}
	})

	t.Run("ordinal full sequential ramp fails lightest contrast on white", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		code := Run([]string{"#EFF6FF,#DBEAFE,#93C5FD,#60A5FA,#3B82F6,#2563EB,#1E3A8A", "--ordinal"}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("expected exit 1 on #EFF6FF vs #FFFFFF, got %d", code)
		}
		if !strings.Contains(stdout.String(), "[FAIL] Contraste do extremo claro #EFF6FF a 1.09:1") {
			t.Fatalf("unexpected output:\n%s", stdout.String())
		}
	})

	t.Run("ordinal fails non-monotonic, thin steps, and multi-hue", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		code := Run([]string{"#0072B2,#0073B3,#172554,#D55E00", "--ordinal"}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
		got := stdout.String()
		for _, sub := range []string{
			"[FAIL] L monótona",
			"[FAIL] Delta L adjacente",
			"[FAIL] Matiz único",
		} {
			if !strings.Contains(got, sub) {
				t.Errorf("missing %q in:\n%s", sub, got)
			}
		}
	})

	t.Run("circular hue spread handles 0/360 boundary", func(t *testing.T) {
		t.Parallel()
		if got := circularHueSpread([]float64{352, 358, 4, 12}); got != 20 {
			t.Fatalf("circularHueSpread([352,358,4,12]) = %v, want 20", got)
		}
		if got := circularHueSpread([]float64{0, 180, 359}); got != 180 {
			t.Fatalf("circularHueSpread([0,180,359]) = %v, want 180", got)
		}
	})

	t.Run("usage and invalid hex return exit 2", func(t *testing.T) {
		t.Parallel()
		badCases := [][]string{
			{},
			{"#ZZZZZZ"},
			{""},
			{"#0072B2", "--mode", "neon"},
			{"#0072B2", "--pairs", "diagonal"},
			{"#0072B2", "--unknown"},
			{"#0072B2", "--surface", "#123"},
		}
		for _, args := range badCases {
			var stdout, stderr bytes.Buffer
			code := Run(args, &stdout, &stderr)
			if code != 2 {
				t.Errorf("Run(%v) = %d, want 2 (stderr=%q)", args, code, stderr.String())
			}
		}
	})

	t.Run("help returns exit 0", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"--help"}, &stdout, &stderr); code != 0 {
			t.Fatalf("Run(--help) = %d, want 0", code)
		}
		if !strings.Contains(stdout.String(), "validate-palette") {
			t.Fatalf("unexpected help output: %q", stdout.String())
		}
	})
}
