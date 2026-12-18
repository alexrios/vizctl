package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/alexrios/vizctl/internal/chartrender"
	"github.com/alexrios/vizctl/internal/excalidraw"
	"github.com/alexrios/vizctl/internal/tokens"
)

func runDoctor(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if args[0] == "-h" || args[0] == "--help" {
			_, _ = io.WriteString(stdout, "Usage: vizctl doctor\n\nCheck local optional tools (d2, d2plugin-tala, Chrome), active token/theme profiles, and installed skill symlinks.\n")
			return 0
		}
		_, _ = fmt.Fprintln(stderr, "vizctl doctor: takes no arguments")
		return 2
	}

	_, _ = fmt.Fprintf(stdout, "vizctl %s (godraw %s, vega %s, vega-lite %s)\n\n",
		version, excalidraw.GodrawVersion(), chartrender.VegaVersion, chartrender.VegaLiteVersion)

	checkBin(stdout, "d2", "required only for vizctl render-d2")
	checkBin(stdout, "d2plugin-tala", "optional TALA layout plugin for D2")
	checkChrome(stdout)

	if p := tokens.ActiveProfilePath(); p != "" {
		_, _ = fmt.Fprintf(stdout, "[ok]   tokens profile: %s\n", p)
	} else {
		_, _ = fmt.Fprintln(stdout, "[info] tokens profile: embedded neutral default")
	}

	checkConfigFile(stdout, "theme.json", "VIZCTL_THEME_FILE")
	checkConfigFile(stdout, "theme-dark.json", "VIZCTL_THEME_DARK_FILE")
	checkSkills(stdout)
	return 0
}

func checkBin(w io.Writer, name, note string) {
	if p, err := exec.LookPath(name); err == nil {
		_, _ = fmt.Fprintf(w, "[ok]   %-14s %s\n", name, p)
		return
	}
	_, _ = fmt.Fprintf(w, "[miss] %-14s not found (%s)\n", name, note)
}

func checkChrome(w io.Writer) {
	if env := strings.TrimSpace(os.Getenv("CHROME_PATH")); env != "" {
		if _, err := os.Stat(env); err == nil {
			_, _ = fmt.Fprintf(w, "[ok]   %-14s %s (CHROME_PATH)\n", "chrome", env)
			return
		}
	}
	candidates := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			_, _ = fmt.Fprintf(w, "[ok]   %-14s %s\n", "chrome", c)
			return
		}
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			_, _ = fmt.Fprintf(w, "[ok]   %-14s %s\n", "chrome", p)
			return
		}
	}
	_, _ = fmt.Fprintln(w, "[miss] chrome         not found (required only for vizctl render-chart)")
}

func checkConfigFile(w io.Writer, name, envName string) {
	if env := strings.TrimSpace(os.Getenv(envName)); env != "" {
		if _, err := os.Stat(env); err == nil {
			_, _ = fmt.Fprintf(w, "[ok]   %-15s %s (%s)\n", name, env, envName)
			return
		}
		_, _ = fmt.Fprintf(w, "[miss] %-15s %s (%s not found)\n", name, env, envName)
		return
	}
	var p string
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		p = filepath.Join(xdg, "vizctl", name)
	} else if home, err := os.UserHomeDir(); err == nil && home != "" {
		p = filepath.Join(home, ".config", "vizctl", name)
	}
	if p != "" {
		if _, err := os.Stat(p); err == nil {
			_, _ = fmt.Fprintf(w, "[ok]   %-15s %s\n", name, p)
			return
		}
	}
	_, _ = fmt.Fprintf(w, "[info] %-15s embedded neutral default\n", name)
}

func checkSkills(w io.Writer) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	skills := []string{"viz-arch", "viz-chart", "viz-table", "draw-excalidraw", "draw-excalidraw-pt-br"}
	for _, s := range skills {
		p := filepath.Join(home, ".agents", "skills", s)
		if info, err := os.Lstat(p); err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				if tgt, err := os.Readlink(p); err == nil {
					_, _ = fmt.Fprintf(w, "[ok]   skill/%-22s -> %s\n", s, tgt)
					continue
				}
			}
			_, _ = fmt.Fprintf(w, "[ok]   skill/%-22s %s\n", s, p)
		} else {
			_, _ = fmt.Fprintf(w, "[miss] skill/%-22s not installed (run mise run install-skills)\n", s)
		}
	}
}
