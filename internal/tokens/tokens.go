// Package tokens serves design tokens and chart palettes from an extensible
// JSON profile (--profile, VIZCTL_TOKENS_FILE, or ~/.config/vizctl/tokens.json),
// falling back to an embedded neutral, colorblind-safe default profile.
package tokens

import (
	"bytes"
	_ "embed"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
)

//go:embed default_tokens.json
var defaultTokensJSON []byte

// DefaultTokensJSON returns a copy of the embedded neutral default token profile.
func DefaultTokensJSON() []byte {
	return bytes.Clone(defaultTokensJSON)
}

const usageText = `Usage: vizctl tokens [--scope all|chart|table] [--format table|json] [--profile NAME|FILE]

Inspect the active design-token profile. Resolution order:
  1. --profile FILE (when path exists, contains '/' or '\', or ends in .json)
     or --profile NAME ('default' forces embedded neutral;
     otherwise resolves <config>/profiles/<NAME>/tokens.json)
  2. $VIZCTL_TOKENS_FILE
  3. $VIZCTL_PROFILE ('default' forces embedded neutral;
     otherwise resolves <config>/profiles/<NAME>/tokens.json)
  4. $XDG_CONFIG_HOME/vizctl/tokens.json (or ~/.config/vizctl/tokens.json)
  5. embedded neutral default profile

Flags:
  --scope <all|chart|table>   Filter displayed token groups (default: all)
  --format <table|json>       Output format (default: table)
  --profile <NAME|FILE>       Named profile (e.g. default, flipcars) or JSON path
  -h, --help                  Show this help message and exit

Exit codes: 0 success, 2 CLI or profile error.
`

type cliOptions struct {
	scope   string
	format  string
	profile string
	help    bool
}

// ConfigDir returns the active vizctl configuration directory
// ($XDG_CONFIG_HOME/vizctl or ~/.config/vizctl).
func ConfigDir() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "vizctl")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "vizctl")
}

// ActiveProfileName returns $VIZCTL_PROFILE trimmed, or "" when unset.
func ActiveProfileName() string {
	return strings.TrimSpace(os.Getenv("VIZCTL_PROFILE"))
}

// IsValidProfileName reports whether name is a safe single-segment profile name.
func IsValidProfileName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	return !strings.ContainsAny(name, `/\`)
}

// ListProfiles returns sorted named profile directories under
// <ConfigDir()>/profiles/ that contain at least one profile JSON file.
func ListProfiles() []string {
	dir := ConfigDir()
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(dir, "profiles"))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() || !IsValidProfileName(e.Name()) {
			continue
		}
		pdir := filepath.Join(dir, "profiles", e.Name())
		for _, fname := range []string{"tokens.json", "theme.json", "theme-dark.json"} {
			if _, err := os.Stat(filepath.Join(pdir, fname)); err == nil {
				out = append(out, e.Name())
				break
			}
		}
	}
	slices.Sort(out)
	return out
}

// ResolveConfigFile resolves a profile file (tokens.json, theme.json, or
// theme-dark.json) following the order: explicit env override -> named profile
// (explicitProfile or $VIZCTL_PROFILE; "default" returns "") -> root config dir
// -> "". Named profiles return the path if it exists on disk.
func ResolveConfigFile(name, envName, explicitProfile string) string {
	if envName != "" {
		if env := strings.TrimSpace(os.Getenv(envName)); env != "" {
			return env
		}
	}
	prof := strings.TrimSpace(explicitProfile)
	if prof == "" {
		prof = ActiveProfileName()
	}
	if prof != "" {
		if prof == "default" {
			return ""
		}
		if IsValidProfileName(prof) {
			if dir := ConfigDir(); dir != "" {
				p := filepath.Join(dir, "profiles", prof, name)
				if _, err := os.Stat(p); err == nil {
					return p
				}
			}
		}
		return ""
	}
	if cfg := configFilePath(name); cfg != "" {
		if _, err := os.Stat(cfg); err == nil {
			return cfg
		}
	}
	return ""
}

// ActiveProfilePath returns the external token profile path if configured or
// present on disk, or "" when falling back to the embedded default profile.
func ActiveProfilePath() string {
	return ResolveConfigFile("tokens.json", "VIZCTL_TOKENS_FILE", "")
}

func configFilePath(name string) string {
	dir := ConfigDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, name)
}

func isFilePathArg(arg string) bool {
	if strings.ContainsAny(arg, `/\`) || strings.HasSuffix(strings.ToLower(arg), ".json") {
		return true
	}
	_, err := os.Stat(arg)
	return err == nil
}

func loadProfile(explicit string) ([]byte, string, error) {
	explicit = strings.TrimSpace(explicit)
	if explicit != "" {
		if explicit == "default" && !isFilePathArg(explicit) {
			return defaultTokensJSON, "embedded:default", nil
		}
		if isFilePathArg(explicit) {
			b, err := os.ReadFile(explicit)
			if err != nil {
				return nil, "", fmt.Errorf("read profile %q: %w", explicit, err)
			}
			return b, explicit, nil
		}
		if !IsValidProfileName(explicit) {
			return nil, "", fmt.Errorf("invalid profile name %q", explicit)
		}
		dir := ConfigDir()
		if dir == "" {
			return nil, "", fmt.Errorf("cannot locate config dir for profile %q", explicit)
		}
		p := filepath.Join(dir, "profiles", explicit, "tokens.json")
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, "", fmt.Errorf("profile %q not found (%s): %w", explicit, p, err)
		}
		return b, p, nil
	}
	if env := strings.TrimSpace(os.Getenv("VIZCTL_TOKENS_FILE")); env != "" {
		b, err := os.ReadFile(env)
		if err != nil {
			return nil, "", fmt.Errorf("read profile %q: %w", env, err)
		}
		return b, env, nil
	}
	if prof := ActiveProfileName(); prof != "" {
		if prof == "default" {
			return defaultTokensJSON, "embedded:default", nil
		}
		if !IsValidProfileName(prof) {
			return nil, "", fmt.Errorf("invalid VIZCTL_PROFILE %q", prof)
		}
		dir := ConfigDir()
		if dir == "" {
			return nil, "", fmt.Errorf("cannot locate config dir for VIZCTL_PROFILE %q", prof)
		}
		p := filepath.Join(dir, "profiles", prof, "tokens.json")
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, "", fmt.Errorf("profile %q not found (%s): %w", prof, p, err)
		}
		return b, p, nil
	}
	if p := ActiveProfilePath(); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, "", fmt.Errorf("read profile %q: %w", p, err)
		}
		return b, p, nil
	}
	return defaultTokensJSON, "embedded:default", nil
}

// Run executes the `vizctl tokens` subcommand.
func Run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl tokens: %v\n", err)
		return 2
	}
	if opts.help {
		_, _ = io.WriteString(stdout, usageText)
		return 0
	}

	raw, source, err := loadProfile(opts.profile)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl tokens: %v\n", err)
		return 2
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl tokens: invalid JSON in %s: %v\n", source, err)
		return 2
	}

	filtered := filterScope(doc, opts.scope)
	if opts.format == "json" {
		out, err := json.Marshal(filtered, jsontext.WithIndent("  "))
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "vizctl tokens: marshal JSON: %v\n", err)
			return 2
		}
		_, _ = fmt.Fprintln(stdout, string(out))
		return 0
	}

	return writeTable(stdout, source, opts.scope, filtered)
}

func filterScope(doc map[string]any, scope string) map[string]any {
	out := make(map[string]any, len(doc))
	if scope == "all" {
		for k, v := range doc {
			out[k] = v
		}
		out["scope"] = "all"
		return out
	}

	keep := map[string]bool{
		"profile":        true,
		"typography":     true,
		"semantic_light": true,
		"state":          true,
	}
	if scope == "chart" {
		keep["chart_surfaces"] = true
		keep["chart_palettes"] = true
	}
	if scope == "table" {
		keep["table_dark"] = true
	}
	for k, v := range doc {
		if keep[k] {
			out[k] = v
		}
	}
	out["scope"] = scope
	return out
}

func writeTable(w io.Writer, source, scope string, doc map[string]any) int {
	_, _ = fmt.Fprintf(w, "Design Tokens (profile: %s, scope: %s)\n\n", source, scope)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	keys := make([]string, 0, len(doc))
	for k := range doc {
		if k == "scope" || k == "profile" {
			continue
		}
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		flattenSection(tw, k, doc[k])
	}
	_ = tw.Flush()
	return 0
}

func flattenSection(tw *tabwriter.Writer, prefix string, val any) {
	switch v := val.(type) {
	case map[string]any:
		subKeys := make([]string, 0, len(v))
		for k := range v {
			subKeys = append(subKeys, k)
		}
		slices.Sort(subKeys)
		for _, k := range subKeys {
			flattenSection(tw, prefix+"."+k, v[k])
		}
	case []any:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			parts = append(parts, fmt.Sprint(item))
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\n", prefix, strings.Join(parts, ", "))
	default:
		_, _ = fmt.Fprintf(tw, "%s\t%v\n", prefix, v)
	}
}

func parseArgs(args []string) (cliOptions, error) {
	opts := cliOptions{scope: "all", format: "table"}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			opts.help = true
		case arg == "--scope":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--scope requires a value")
			}
			i++
			opts.scope = args[i]
		case strings.HasPrefix(arg, "--scope="):
			opts.scope = strings.TrimPrefix(arg, "--scope=")
		case arg == "--format":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--format requires a value")
			}
			i++
			opts.format = args[i]
		case strings.HasPrefix(arg, "--format="):
			opts.format = strings.TrimPrefix(arg, "--format=")
		case arg == "--profile":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--profile requires a file path")
			}
			i++
			opts.profile = args[i]
		case strings.HasPrefix(arg, "--profile="):
			opts.profile = strings.TrimPrefix(arg, "--profile=")
		default:
			return opts, fmt.Errorf("unknown argument %q", arg)
		}
	}
	if opts.help {
		return opts, nil
	}
	if opts.scope != "all" && opts.scope != "chart" && opts.scope != "table" {
		return opts, fmt.Errorf("invalid --scope %q (expected all, chart, or table)", opts.scope)
	}
	if opts.format != "table" && opts.format != "json" {
		return opts, fmt.Errorf("invalid --format %q (expected table or json)", opts.format)
	}
	return opts, nil
}
