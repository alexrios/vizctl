package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/alexrios/vizctl/internal/chartrender"
	"github.com/alexrios/vizctl/internal/d2render"
	"github.com/alexrios/vizctl/internal/excalidraw"
	"github.com/alexrios/vizctl/internal/tokens"
)

func runDoctor(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if args[0] == "-h" || args[0] == "--help" {
			_, _ = io.WriteString(stdout, "Usage: vizctl doctor\n\nCheck embedded rendering engines, active token/theme profiles, and installed skill symlinks.\n")
			return 0
		}
		_, _ = fmt.Fprintln(stderr, "vizctl doctor: takes no arguments")
		return 2
	}

	_, _ = fmt.Fprintf(stdout, "vizctl %s (godraw %s, vego %s, d2 %s, iso 2.5d)\n\n",
		version, excalidraw.GodrawVersion(), chartrender.VegoVersion(), d2render.D2Version())

	if prof := tokens.ActiveProfileName(); prof != "" {
		_, _ = fmt.Fprintf(stdout, "[info] active profile: %s (VIZCTL_PROFILE)\n", prof)
	}
	if p := tokens.ActiveProfilePath(); p != "" {
		_, _ = fmt.Fprintf(stdout, "[ok]   tokens profile: %s\n", p)
	} else {
		_, _ = fmt.Fprintln(stdout, "[info] tokens profile: embedded neutral default")
	}

	checkConfigFile(stdout, "theme.json", "VIZCTL_THEME_FILE")
	checkConfigFile(stdout, "theme-dark.json", "VIZCTL_THEME_DARK_FILE")
	if profiles := tokens.ListProfiles(); len(profiles) > 0 {
		_, _ = fmt.Fprintf(stdout, "[info] named profiles: %s\n", strings.Join(profiles, ", "))
	}
	checkSkills(stdout)
	checkBinaryShadow(stdout)
	return 0
}

func checkBinaryShadow(w io.Writer) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	localBin := filepath.Join(home, ".local", "bin", "vizctl")
	info, err := os.Lstat(localBin)
	if err != nil {
		return
	}
	if info.Mode()&os.ModeSymlink == 0 {
		_, _ = fmt.Fprintf(w, "[warn] binary shadow: %s is a regular file copy, not a symlink (run `mise run install` to avoid stale versions)\n", localBin)
	}
	if found, err := exec.LookPath("vizctl"); err == nil {
		if self, err := os.Executable(); err == nil {
			rf, errF := filepath.EvalSymlinks(found)
			rs, errS := filepath.EvalSymlinks(self)
			if errF == nil && errS == nil && rf != rs {
				_, _ = fmt.Fprintf(w, "[warn] PATH vizctl (%s -> %s) differs from current executable (%s)\n", found, rf, rs)
			}
		}
	}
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
	if p := tokens.ResolveConfigFile(name, envName, ""); p != "" {
		_, _ = fmt.Fprintf(w, "[ok]   %-15s %s\n", name, p)
		return
	}
	_, _ = fmt.Fprintf(w, "[info] %-15s embedded neutral default\n", name)
}

func checkSkills(w io.Writer) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	skills := []string{"viz-arch", "viz-chart", "viz-table", "draw-excalidraw"}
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
