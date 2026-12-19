# vizctl

Single offline Go CLI for linting, leak-checking, palette validation, token inspection, and rendering Excalidraw (`godraw`), D2 (`d2` with TALA, ELK, and Dagre layout engines), Vega-Lite (`vego`), and data tables. Built in pure Go (`CGO_ENABLED=0`) without external binaries, headless browsers, or a JavaScript runtime.

![One command: lint, render, leak-check, and 1x preview](docs/pipeline.png)

*Source: [docs/pipeline.excalidraw](docs/pipeline.excalidraw), rendered with `vizctl render-excalidraw --strict`.*

## Install

On **macOS** (Homebrew Cask, published via `.goreleaser.yaml`):

```sh
brew install alexrios/tap/vizctl
```

On **Linux** (or macOS without Homebrew), download a release tarball from GitHub Releases or install with Go (`1.27+`):

```sh
go install github.com/alexrios/vizctl/cmd/vizctl@latest
```

Or build from a local clone via [`mise`](https://mise.jdx.dev) (`mise.toml` pins Go `1.27.5`):

```sh
mise run install         # build and link ~/.local/bin/vizctl
mise run install-skills  # link skills/ into ~/.agents, ~/.claude, ~/.gemini
vizctl doctor            # check embedded engines, profiles, and ~/.agents/skills/ links
```

## Agent Setup

Paste this prompt into your coding agent for first-time setup:

```text
Set up `vizctl` (`v0.8.0`, https://github.com/alexrios/vizctl) on this workstation for use with my diagram, chart, and table skills.

1. Install the binary for this OS:
   - macOS (Homebrew Cask): `brew install alexrios/tap/vizctl`
   - Linux (or without Homebrew): download the matching archive from GitHub Releases or run `go install github.com/alexrios/vizctl/cmd/vizctl@latest` (requires Go 1.27+).
2. Clone the repository at tag `v0.8.0` (detached HEAD is expected; upgrade later with `git fetch --tags && git checkout <new-tag>`):
   - `git clone --branch v0.8.0 https://github.com/alexrios/vizctl.git ~/dev/vizctl`
   - Run `mise run install-skills` inside `~/dev/vizctl` (links all 4 skills into `~/.agents/skills/`, 3 — `viz-arch`, `viz-chart`, `viz-table` — into `~/.claude/skills/`, and 2 — `viz-arch`, `draw-excalidraw` — into `~/.gemini/config/skills/`). Without `mise`, create those symlinks manually.
3. Run `vizctl doctor` and report the status of embedded engines, profiles under `~/.config/vizctl/`, and the 4 symlinks under `~/.agents/skills/` (it checks `~/.agents/skills/` only, via `os.Lstat`, not `~/.claude/skills/` or `~/.gemini/config/skills/`).
4. If I have an organization token/theme addon repo (`tokens.json`, `theme.json`, `theme-dark.json`), ask for its path before configuring `~/.config/vizctl/`. Otherwise keep the embedded neutral default profile (inspect with `vizctl tokens --format json`).
5. Verify the setup by running `vizctl version` (expected: `0.8.0`) and `vizctl tokens --scope chart --format json`.
```

## Commands

Flags and positional arguments accept any order. Render commands support repeatable `-o` targets and run lint + `leak-check` in-process by default (`--no-lint`, `--no-leak-check`).

Since `v0.5.0`, `validate-palette`, `lint-chart`, `lint-d2`, `lint-excalidraw`, and `lint-table` accept `--format text|json` (default: `text`).

| Command | Alias | Checks / Flags | Example |
|---|---|---|---|
| `render-excalidraw` | `excalidraw`, `draw` | `E1..E7` + leak-check; `--strict`, `--preview-1x` | `vizctl render-excalidraw a.excalidraw -o a.svg -o a.png --scale 2 --preview` |
| `lint-excalidraw` | — | `E1..E7` (`--strict`, `--format text\|json`) | `vizctl lint-excalidraw a.excalidraw --strict` |
| `render-d2` | `d2` | `D1, D2, D4..D7, D9` + leak-check; `--layout tala\|elk\|dagre` | `vizctl render-d2 a.d2 -o a.svg --preview-1x a-1x.png` |
| `lint-d2` | — | `D1, D2, D4..D7, D9` (`--format text\|json`) | `vizctl lint-d2 a.d2` |
| `render-chart` | `render` | `L1..L12` + leak-check; `--dark`, `--theme` | `vizctl render-chart c.vl.json -o c.svg -o c.png --scale 2 --dark` |
| `lint-chart` | `lint-spec` | `L1..L12` (`--format text\|json`) | `vizctl lint-chart c.vl.json` |
| `validate-palette` | — | OKLab + CVD + WCAG (`--pairs adjacent\|all`, `--ordinal`, `--tritan`, `--format text\|json`) | `vizctl validate-palette "#0072B2,#D55E00,#009E73" --mode light --pairs all` |
| `lint-table` | — | `T1..T14` (MD/HTML; `--max-cols` default `7`, `--locale` default `pt`, `--format text\|json`) | `vizctl lint-table t.md --max-cols 9 --locale en` |
| `leak-check` | — | paths, URLs, emails, secrets split across SVG/XML/JSON nodes | `vizctl leak-check . --deny-list ../deny.txt` |
| `tokens` | — | profile JSON/table (`--scope`, `--profile`, `--format`) | `vizctl tokens --scope chart --format json` |
| `mcp` | — | opt-in stdio MCP server (optional `--app-html FILE` / `VIZCTL_APP_HTML` for MCP App clients like `alexrios/vizctl-antigravity`) | `vizctl mcp --app-html app.html` |
| `doctor` | — | engines, profiles, `~/.agents/skills/` symlinks | `vizctl doctor` |
| `version` | `--version`, `-v` | `vizctl` and embedded engine versions | `vizctl version` |
| `help` | `-h`, `--help` | global or per-command flags | `vizctl help render-chart` |

For `leak-check`, `--deny-list` must live outside the scanned target paths (otherwise exits `2`). `--pairs adjacent` (default) checks neighboring palette entries; `--pairs all` checks every pair. `--preview` / `--preview-1x` emits a `1x` reader-width PNG (`<= 700 px`) to check legibility at column width. Run `vizctl help <command>` for full flags.

**Exit codes:** `0` ok (warnings allowed unless `--strict`) · `1` rule/leak/palette/render failure · `2` CLI usage, read/parse error, or deny-list containment error (see `render-chart` caveat in [Limitations & Non-Goals](#limitations--non-goals)).

**Glossary:** `C4` (Simon Brown's software architecture model: Context, Container, Component, Code) · `CVD` (color-vision deficiency, simulated via Machado 2009) · `Dagre` / `ELK` / `TALA` (D2 graph layout engines) · `OKLab` (perceptual color space) · `WCAG` (Web Content Accessibility Guidelines contrast ratios).

## Examples

All images below use the embedded neutral default profile (no `~/.config/vizctl/` overrides) and illustrative sample data. `docs/` and `images/` stay repo-only and are excluded from release tarballs (`.goreleaser.yaml`).

### Excalidraw

![Architecture delta diagram showing added Redis cache with solid blue border, modified Order API, and removed Legacy Poller](images/excalidraw-delta.png)

*Rendered with `vizctl render-excalidraw ... --scale 2 --strict`.*

### D2

| TALA layout | Dagre sketch layout |
|---|---|
| ![C4 container diagram showing Order API, PostgreSQL, Outbox Relay, Event Queue, and Mailer Worker with labeled edges](images/d2-architecture.png) | ![Hand-drawn Dagre sketch of the Order Platform outbox architecture with Buyer, containers, Event Queue, and legend](images/d2-sketch.png) |
| *Rendered with `vizctl render-d2 ... --layout tala --scale 1.5`.* | *Rendered with `vizctl render-d2 ... --layout dagre --sketch --scale 1.5`.* |

### Vega-Lite Charts

| Grouped bar (light) | Grouped bar (dark) |
|---|---|
| ![Grouped bar chart on light surface comparing p95 API latency before and after cache rollout across four regions](images/chart-bar-light.png) | ![Grouped bar chart on dark slate surface comparing p95 API latency before and after cache rollout across four regions](images/chart-bar-dark.png) |
| *Rendered with `vizctl render-chart ... --scale 2`.* | *Rendered with `vizctl render-chart ... --dark --scale 2`.* |

| Multi-series line | Sequential heatmap |
|---|---|
| ![Multi-series line chart showing hourly queue ingestion, processing, and retry rates peaking near 02:00 UTC](images/chart-line.png) | ![Sequential blue heatmap showing weekday error rate spikes concentrated in the 09h UTC deploy window](images/chart-heatmap.png) |
| *Rendered with `vizctl render-chart ... --scale 2`.* | *Rendered with `vizctl render-chart ... --scale 2`.* |

## Custom Org Profiles

`vizctl` ships neutral, colorblind-safe defaults. Override without modifying the repo by placing JSON files under `~/.config/vizctl/` (or `$XDG_CONFIG_HOME/vizctl/`). Run `vizctl tokens --format json` to inspect the embedded schema. Custom `theme.json` values merge underneath each spec's `config` block (spec wins).

| File | Env override | Used by |
|---|---|---|
| `tokens.json` | `VIZCTL_TOKENS_FILE` | `vizctl tokens` (`--profile NAME\|FILE`), `vizctl doctor` |
| `theme.json` | `VIZCTL_THEME_FILE` | `vizctl render-chart` (`--profile NAME`, `--theme FILE`), `vizctl doctor` |
| `theme-dark.json` | `VIZCTL_THEME_DARK_FILE` | `vizctl render-chart --dark` (`--profile NAME`), `vizctl doctor` |

To keep multiple named profiles side by side (added in `v0.6.0`), place them under `~/.config/vizctl/profiles/<NAME>/{tokens,theme,theme-dark}.json` and select one via `--profile <NAME>` or `VIZCTL_PROFILE=<NAME>`. Pass `default` to force the embedded neutral profile even when root files exist:

```sh
vizctl tokens --profile default --format json
vizctl render-chart chart.vl.json -o chart.svg --profile acme
VIZCTL_PROFILE=acme vizctl doctor
```

Resolution order: explicit `VIZCTL_*_FILE` override → `--profile FILE` (when path exists, contains `/`, or ends in `.json`) → `--profile <NAME>` / `VIZCTL_PROFILE` → root `~/.config/vizctl/<file>` → embedded neutral default.

Additional runtime environment variables:

- `EXCALIDRAW_FONTS_URL`: optional CJK font mirror, local directory, or `none` for `render-excalidraw` (same as `--fonts-url`).
- `ALLOW_HOSTS`: extends the safe URL host allow-list in `leak-check` (same as repeatable `--allow-host`).

## Limitations & Non-Goals

- **Font fallback:** `render-chart` checks `~/Library/Fonts` only (macOS path in `internal/chartrender/chartrender.go`); Linux and headless environments fall back to the Go Font Family (`BSD-3-Clause`) embedded in `vego`. `godraw` embeds 21 core fonts with optional `--fonts-url` / `EXCALIDRAW_FONTS_URL` for CJK glyphs. `d2` uses bundled and system fonts.
- **`leak-check` scope:** Scans text, Markdown, D2, SVG/XML/HTML, and JSON/Excalidraw files only; it skips raster and binary formats (`.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.ico`, `.pdf`, `.pyc`, `.woff`/`.woff2`, `.ttf`/`.otf`, `.zip`, `.gz`).
- **Tables are lint-only:** `lint-table` validates Markdown pipe tables and HTML `<table class="viz">` artifacts; there is no table-to-PNG renderer.
- **D2 multi-board PNGs:** `render-d2` rasterizes the root board only even when a source declares `layers`, `scenarios`, or `steps`.
- **Chart locale:** `render-chart` always applies `pt-BR` number and date locales (`vego.PtBRFormat()`, `vego.PtBRTimeFormat()`); there is no `--locale` flag on `render-chart` (visible as comma decimals on the heatmap colorbar above).
- **`render-chart` exit code on input errors:** Unlike other subcommands (exit `2`), `render-chart` exits `1` on spec read or JSON parse errors.
- **Offline default & opt-in network:** `d2render` and `vego` perform no runtime network calls (remote `data.url` fetches are rejected). Optional `--fonts-url` / `EXCALIDRAW_FONTS_URL` for Excalidraw CJK fonts and consumer HTML Vega-Embed snippets in the bundled skills are opt-in outside the default CLI render path.

## Bundled Skills (`skills/`)

| Skill | Scope |
|---|---|
| `viz-arch` | Architecture & spatial micro-diagram rules, entropy gate (prose vs table vs chart), clean-context brief |
| `viz-chart` | Vega-Lite chart canon, channel mapping, destination sizing |
| `viz-table` | Markdown & HTML table canon (`T1..T14`), `n/d` vs `n/a`, no em-dash |
| `draw-excalidraw` | Native Excalidraw JSON v2 authoring, delta semiotics (`+`/`~`/`-`), `1x` review |

## Dev & Releases

```sh
mise run test                      # go test -race -count=1 ./...
mise run lint                      # gofmt + go vet ./...
goreleaser check                   # validate .goreleaser.yaml
goreleaser release --snapshot --clean
```

## License

[AGPL-3.0](LICENSE). Embedded third-party notices live in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) (`godraw` MIT, `vego` MIT, `d2` MPL-2.0).
