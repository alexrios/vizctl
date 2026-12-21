package main

import (
	"fmt"
	"io"
	"os"

	"github.com/alexrios/vizctl/internal/chartrender"
	"github.com/alexrios/vizctl/internal/d2lint"
	"github.com/alexrios/vizctl/internal/d2render"
	"github.com/alexrios/vizctl/internal/excalidraw"
	"github.com/alexrios/vizctl/internal/iso"
	"github.com/alexrios/vizctl/internal/leakcheck"
	"github.com/alexrios/vizctl/internal/mcp"
	"github.com/alexrios/vizctl/internal/palette"
	"github.com/alexrios/vizctl/internal/speclint"
	"github.com/alexrios/vizctl/internal/tablelint"
	"github.com/alexrios/vizctl/internal/tokens"
)

var version = "0.10.0"

const usageText = `Usage: vizctl <command> [arguments]

Lint, validate, inspect tokens, and render Excalidraw scenes, D2 architecture
diagrams, 2.5D isometric HTML pages, Vega-Lite charts, and data tables.

Commands:
  render-excalidraw  Lint, leak-check, and render Excalidraw JSON v2 scenes offline via embedded godraw (aliases: excalidraw, draw)
  lint-excalidraw    Lint Excalidraw JSON v2 scenes against structural, semiotic, and WCAG rules (E1..E7)
  render-d2          Lint, leak-check, and render D2 architecture diagrams offline in pure Go via embedded d2 (tala, elk, dagre) (alias: d2)
  lint-d2            Lint D2 architecture diagrams against C4 and semiotic rules (D1..D9)
  render-iso         Lint, leak-check, and render 2.5D isometric interactive HTML architecture pages (+ 1x PNG preview) (alias: iso)
  lint-iso           Lint 2.5D isometric architecture specs against structural and semiotic rules (I1..I4)
  leak-check         Scan diagrams/specs for leaked paths, URLs, emails, secrets, and deny-list terms
  validate-palette   Validate categorical or ordinal hex palettes in OKLab + Machado 2009 CVD + WCAG
  lint-chart         Lint Vega-Lite v5 specs against chart canon rules (L1..L12) (alias: lint-spec)
  render-chart       Lint, leak-check, and render Vega-Lite v5 specs offline in pure Go via embedded vego (alias: render)
  lint-table         Lint Markdown pipe tables and HTML <table class="viz"> artifacts (T1..T14)
  tokens             Inspect design tokens from profile JSON or embedded neutral default
  mcp                Run as an opt-in stdio MCP server (optional --app-html for MCP App UI)
  doctor             Check embedded engines, active token/theme profiles, and installed skills
  version            Show vizctl and embedded godraw/vego/d2 versions
  help               Show help for vizctl or a specific command

Run "vizctl <command> --help" or "vizctl help <command>" for command flags.
`

type runnerFunc func(args []string, stdout, stderr io.Writer) int

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "vizctl: a command is required")
		_, _ = io.WriteString(stderr, usageText)
		return 2
	}

	switch args[0] {
	case "-h", "--help":
		_, _ = io.WriteString(stdout, usageText)
		return 0
	case "help":
		if len(args) == 1 {
			_, _ = io.WriteString(stdout, usageText)
			return 0
		}
		if len(args) > 2 {
			_, _ = fmt.Fprintln(stderr, "vizctl: usage: vizctl help [command]")
			return 2
		}
		if args[1] == "version" || args[1] == "help" {
			_, _ = io.WriteString(stdout, usageText)
			return 0
		}
		fn, ok := lookupCommand(args[1])
		if !ok {
			_, _ = fmt.Fprintf(stderr, "vizctl: unknown command %q\n", args[1])
			_, _ = io.WriteString(stderr, usageText)
			return 2
		}
		return fn([]string{"--help"}, stdout, stderr)
	case "version", "--version", "-v":
		if len(args) > 1 {
			_, _ = fmt.Fprintln(stderr, "vizctl: version takes no arguments")
			return 2
		}
		_, _ = fmt.Fprintf(
			stdout,
			"vizctl %s (godraw %s, vego %s, d2 %s, iso 2.5d)\n",
			version,
			excalidraw.GodrawVersion(),
			chartrender.VegoVersion(),
			d2render.D2Version(),
		)
		return 0
	default:
		fn, ok := lookupCommand(args[0])
		if !ok {
			_, _ = fmt.Fprintf(stderr, "vizctl: unknown command %q\n", args[0])
			_, _ = io.WriteString(stderr, usageText)
			return 2
		}
		return fn(args[1:], stdout, stderr)
	}
}

func lookupCommand(name string) (runnerFunc, bool) {
	switch name {
	case "render-excalidraw", "excalidraw", "draw":
		return excalidraw.Run, true
	case "lint-excalidraw":
		return excalidraw.RunLint, true
	case "render-d2", "d2":
		return d2render.Run, true
	case "render-iso", "iso":
		return iso.Run, true
	case "lint-iso":
		return iso.RunLint, true
	case "leak-check":
		return leakcheck.Run, true
	case "lint-d2":
		return d2lint.Run, true
	case "validate-palette":
		return palette.Run, true
	case "lint-chart", "lint-spec":
		return speclint.Run, true
	case "render-chart", "render":
		return chartrender.Run, true
	case "lint-table":
		return tablelint.Run, true
	case "tokens":
		return tokens.Run, true
	case "mcp":
		return func(args []string, stdout, stderr io.Writer) int {
			return mcp.Run(args, version, stdout, stderr)
		}, true
	case "doctor":
		return runDoctor, true
	default:
		return nil, false
	}
}
