# vizctl

Single offline Go CLI for linting, leak-checking, palette validation, token inspection, and rendering Excalidraw (`godraw`), D2 (`d2` with TALA, ELK, and Dagre layout engines), 2.5D isometric interactive HTML (`internal/iso`), Vega-Lite (`vego`), and data tables. Built in pure Go (`CGO_ENABLED=0`) without external binaries, headless browsers, or a JavaScript runtime.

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
mise run install         # build bin/vizctl and symlink ~/.local/bin/vizctl
mise run install-skills  # link skills/ into ~/.agents, ~/.claude, ~/.gemini
vizctl doctor            # check embedded engines, profiles, and ~/.agents/skills/ links
```

If you switch between install methods (`brew`, `go install`, and `mise run install`), check that an older binary copy is not shadowing the symlink:

```sh
which -a vizctl && ls -la "$(which vizctl)" && vizctl version
```

If `~/.local/bin/vizctl` is a regular file copy from an older release instead of a symlink to `~/dev/vizctl/bin/vizctl`, run `mise run install` in `~/dev/vizctl` to replace it with a symlink (`ln -sfn`).

## Agent Setup

Paste this prompt into your coding agent for first-time setup:

```text
Set up `vizctl` (`v0.10.0`, https://github.com/alexrios/vizctl) on this workstation for use with my diagram, chart, and table skills.

1. Install the binary for this OS:
   - macOS (Homebrew Cask): `brew install alexrios/tap/vizctl`
   - Linux (or without Homebrew): download the matching archive from GitHub Releases or run `go install github.com/alexrios/vizctl/cmd/vizctl@latest` (requires Go 1.27+).
2. Clone the repository at tag `v0.10.0` (detached HEAD is expected; upgrade later with `git fetch --tags && git checkout <new-tag>`):
   - `git clone --branch v0.10.0 https://github.com/alexrios/vizctl.git ~/dev/vizctl`
   - Run `mise run install-skills` inside `~/dev/vizctl` (links all 4 skills into `~/.agents/skills/`, 3 — `viz-arch`, `viz-chart`, `viz-table` — into `~/.claude/skills/`, and 2 — `viz-arch`, `draw-excalidraw` — into `~/.gemini/config/skills/`). Without `mise`, create those symlinks manually.
3. Run `vizctl doctor` and report the status of embedded engines, profiles under `~/.config/vizctl/`, and the 4 symlinks under `~/.agents/skills/` (it checks `~/.agents/skills/` only, via `os.Lstat`, not `~/.claude/skills/` or `~/.gemini/config/skills/`).
4. If I have an organization token/theme addon repo (`tokens.json`, `theme.json`, `theme-dark.json`), ask for its path before configuring `~/.config/vizctl/`. Otherwise keep the embedded neutral default profile (inspect with `vizctl tokens --format json`).
5. Verify the setup by running `ls -la "$(which vizctl)" && vizctl version` (expected: `0.10.0`) and `vizctl tokens --scope chart --format json`.
```

## Commands

Flags and positional arguments accept any order. Render commands run lint and `leak-check` in-process by default:

- `render-excalidraw`, `render-d2`, and `render-chart` accept repeatable `-o` / `--out` targets and skip gates with `--no-lint` and `--no-leak-check`.
- `render-iso` accepts a **single required** `-o` / `--output` / `--out <file.html>` target and skips gates with `--no-lint` (`--skip-lint`) and `--no-leak-check` (`--skip-leak-check`).

`validate-palette`, `lint-chart`, `lint-d2`, `lint-excalidraw`, `lint-iso`, and `lint-table` accept `--format text|json` (default: `text`).

| Command | Alias | Checks / Flags | Example |
| --- | --- | --- | --- |
| `render-excalidraw` | `excalidraw`, `draw` | `E1..E7` + leak-check; `--strict`, `--preview-1x` | `vizctl render-excalidraw a.excalidraw -o a.svg -o a.png --scale 2 --preview` |
| `lint-excalidraw` | — | `E1..E7` (`--strict`, `--format text\|json`) | `vizctl lint-excalidraw a.excalidraw --strict` |
| `render-d2` | `d2` | `D1, D2, D4..D7, D9` + leak-check; `--layout tala\|elk\|dagre` | `vizctl render-d2 a.d2 -o a.svg --preview-1x a-1x.png` |
| `lint-d2` | — | `D1, D2, D4..D7, D9` (`--format text\|json`) | `vizctl lint-d2 a.d2` |
| `render-iso` | `iso` | `I1..I4` + leak-check; single `-o`/`--output`/`--out`, `--profile NAME`, `--embed`, `--preview-1x`, `--step`, `--strict`, `--no-lint`/`--skip-lint`, `--no-leak-check`/`--skip-leak-check`, `--deny-list`, `--allow-host` | `vizctl render-iso s.iso.json -o s.html --preview-1x s-1x.png` |
| `lint-iso` | — | `I1..I4` (`--strict`, `--format text\|json`) | `vizctl lint-iso s.iso.json --strict` |
| `render-chart` | `render` | `L1..L12` + leak-check; `--dark`, `--theme` | `vizctl render-chart c.vl.json -o c.svg -o c.png --scale 2 --dark` |
| `lint-chart` | `lint-spec` | `L1..L12` (`--format text\|json`) | `vizctl lint-chart c.vl.json` |
| `validate-palette` | — | OKLab + CVD + WCAG (`--pairs adjacent\|all`, `--ordinal`, `--tritan`, `--format text\|json`) | `vizctl validate-palette "#0072B2,#D55E00,#009E73" --mode light --pairs all` |
| `lint-table` | — | `T1..T14` (MD/HTML; `--max-cols` default `7`, `--locale` default `pt`, `--format text\|json`) | `vizctl lint-table t.md --max-cols 9 --locale en` |
| `leak-check` | — | paths, URLs, emails, secrets split across SVG/XML/HTML/JSON nodes | `vizctl leak-check . --deny-list ../deny.txt` |
| `tokens` | — | profile JSON/table (`--scope`, `--profile`, `--format`) | `vizctl tokens --scope chart --format json` |
| `mcp` | — | opt-in stdio MCP server (optional `--app-html FILE` / `VIZCTL_APP_HTML` for MCP App clients; 6 model+app tools including `preview_iso`, plus 6 app-only callbacks including `render_iso_app` — see [`alexrios/vizctl-antigravity`](https://github.com/alexrios/vizctl-antigravity)) | `vizctl mcp --app-html app.html` |
| `doctor` | — | prints `vizctl 0.10.0 (godraw v0.1.0, vego v0.1.1, d2 v0.9.0, iso 2.5d)`, profiles, `~/.agents/skills/` symlinks | `vizctl doctor` |
| `version` | `--version`, `-v` | prints `vizctl 0.10.0 (godraw v0.1.0, vego v0.1.1, d2 v0.9.0, iso 2.5d)` | `vizctl version` |
| `help` | `-h`, `--help` | global or per-command flags | `vizctl help render-iso` |

For `leak-check` (and `render-iso` / other render commands that forward `--deny-list` and repeatable `--allow-host`), `--deny-list` must live outside the scanned target paths (otherwise exits `2`). `leak-check` explicitly parses `.html` (XML node scan) and `.json`/`.iso.json` (JSON scan) in addition to `.svg`, `.d2`, and `.excalidraw`. `--pairs adjacent` (default) checks neighboring palette entries; `--pairs all` checks every pair. `--preview` / `--preview-1x` emits a `1x` reader-width PNG (`<= 700 px`) to check legibility at column width. Run `vizctl help <command>` for full flags and rule text.

**Exit codes:** `0` ok (warnings allowed unless `--strict`) · `1` rule/leak/palette/render failure (and input read/JSON parse errors in `render-chart`, `lint-iso`, and `render-iso`) · `2` CLI usage, read/parse error (other subcommands), or deny-list containment error.

**Glossary:** `C4` (Simon Brown's software architecture model: Context, Container, Component, Code) · `CVD` (color-vision deficiency, simulated via Machado 2009) · `Dagre` / `ELK` / `TALA` (D2 graph layout engines) · `MCP` / `MCP App` (Model Context Protocol; interactive UI extension served over stdio) · `OKLab` (perceptual color space) · `WCAG` (Web Content Accessibility Guidelines contrast ratios).

## Examples

All images below use the embedded neutral default profile (no `~/.config/vizctl/` overrides) and illustrative sample data. `docs/`, `images/`, and `examples/iso/` stay repo-only and are excluded from release tarballs (`.goreleaser.yaml`).

### Excalidraw

![Architecture delta diagram showing added Redis cache with solid blue border, modified Order API, and removed Legacy Poller](images/excalidraw-delta.png)

*Rendered with `vizctl render-excalidraw ... --scale 2 --strict`.*

### D2

| TALA layout | Dagre sketch layout |
| --- | --- |
| ![C4 container diagram showing Order API, PostgreSQL, Outbox Relay, Event Queue, and Mailer Worker with labeled edges](images/d2-architecture.png) | ![Hand-drawn Dagre sketch of the Order Platform outbox architecture with Buyer, containers, Event Queue, and legend](images/d2-sketch.png) |
| *Rendered with `vizctl render-d2 ... --layout tala --scale 1.5`.* | *Rendered with `vizctl render-d2 ... --layout dagre --sketch --scale 1.5`.* |

### 2.5D Isometric (`render-iso`)

`internal/iso` turns a declarative `.iso.json` spec into a dual output: a self-contained, offline HTML/SVG player (`ToSVGScoped`, with zero external CDNs or scripts) and an optional `<= 700 px` `1x` PNG preview rasterized in pure Go via `d2scene` and `d2raster`.

```sh
vizctl lint-iso examples/iso/checkout-evolution.iso.json --strict
vizctl render-iso examples/iso/checkout-evolution.iso.json -o out/checkout-evolution.html --step 0 --preview-1x out/step0-1x.png
```

Key `.iso.json` capabilities (authoritative schema in `internal/iso/schema.go`; rules `I1..I4` via `vizctl help lint-iso`):

- **Spec versions:** `version: 1` (single-state `scene`) and `version: 2` (multi-state `steps[]` evolution with `Prev`/`Next` stepper and change chips).
- **Layout:** `layout: "auto"` runs a deterministic topological grid layout (Kahn + barycenter). If **any** entity omits `x` or `y`, full auto-layout runs and overwrites **all** entities' coordinates even when `layout: "manual"` is set.
- **Entities & annotations:** closed set of 7 kinds (`client`, `lb`, `service`, `db`, `cache`, `queue`, `external`), optional `sublabel`, floating `badge` (`{text, tone}`), `replicas`, `detail`, and delta states (`none`, `added`, `modified`, `removed`, `fault`).
- **Tones:** closed enum `neutral`, `primary`, `secondary`, `ok`, `warn`, `danger`.
- **Player chrome & embed:** `lang: "en" | "pt-BR"` (default `"en"`), dark-mode toggle with golden hover/selection highlight (`#F5B942`), animated flow packets (`rate`, `bounce`), and `--embed` compact mode with `vizctl:resize` auto-height messaging.
- **Lint rules (`I1..I4`):** `I1` schema/version/lang/layout/badge tone/unique IDs · `I2` referential integrity (`links`, `zones.members`, contiguous `flows.route`) · `I3` grid collision check (post auto-layout) · `I4` density budget (`> 12` entities or `> 18` links warns) and required legend.

Ready-to-run specs in `examples/iso/` (`examples/iso/out/` is gitignored):

- `auto-layout-demo.iso.json`
- `checkout-cache.iso.json`
- `checkout-evolution.iso.json`
- `edge-read-replicas.iso.json`
- `payments-async.iso.json`

<!-- Optional visual walkthrough GIF/screenshot of checkout-evolution.html (step switching, golden dark-mode highlight, packet animation) can be captured under images/ and linked here later. -->

### Vega-Lite Charts

| Grouped bar (light) | Grouped bar (dark) |
| --- | --- |
| ![Grouped bar chart on light surface comparing p95 API latency before and after cache rollout across four regions](images/chart-bar-light.png) | ![Grouped bar chart on dark slate surface comparing p95 API latency before and after cache rollout across four regions](images/chart-bar-dark.png) |
| *Rendered with `vizctl render-chart ... --scale 2`.* | *Rendered with `vizctl render-chart ... --dark --scale 2`.* |

| Multi-series line | Sequential heatmap (`pt-BR` locale) |
| --- | --- |
| ![Multi-series line chart showing hourly queue ingestion, processing, and retry rates peaking near 02:00 UTC](images/chart-line.png) | ![Sequential blue heatmap showing weekday error rate spikes concentrated in the 09h UTC deploy window](images/chart-heatmap.png) |
| *Rendered with `vizctl render-chart ... --scale 2`.* | *Rendered with `vizctl render-chart ... --scale 2`.* |

## Custom Org Profiles

`vizctl` ships neutral, colorblind-safe defaults. Override without modifying the repo by placing JSON files under `~/.config/vizctl/` (or `$XDG_CONFIG_HOME/vizctl/`). Run `vizctl tokens --format json` to inspect the embedded schema. Custom `theme.json` values merge underneath each spec's `config` block (spec wins).

| File | Env override | Used by |
| --- | --- | --- |
| `tokens.json` | `VIZCTL_TOKENS_FILE` | `vizctl tokens` (`--profile NAME\|FILE`), `vizctl doctor` |
| `theme.json` | `VIZCTL_THEME_FILE` | `vizctl render-chart` (`--profile NAME`, `--theme FILE`), `vizctl doctor` |
| `theme-dark.json` | `VIZCTL_THEME_DARK_FILE` | `vizctl render-chart --dark` (`--profile NAME`), `vizctl doctor` |
| `iso.json` | `VIZCTL_ISO_FILE` | `vizctl render-iso` (`--profile NAME`) |

To keep multiple named profiles side by side (added in `v0.6.0`), place them under `~/.config/vizctl/profiles/<NAME>/{tokens,theme,theme-dark,iso}.json` and select one via `--profile <NAME>` or `VIZCTL_PROFILE=<NAME>`. Pass `default` to force the embedded neutral profile even when root files exist:

```sh
vizctl tokens --profile default --format json
vizctl render-chart chart.vl.json -o chart.svg --profile acme
VIZCTL_PROFILE=acme vizctl doctor
```

Resolution order (`internal/tokens/tokens.go`):

- **`tokens.json` (`loadProfile`):** explicit `--profile FILE|NAME` (when path exists, contains `/` or `\`, or ends in `.json`, reads that file) → `VIZCTL_TOKENS_FILE` → `VIZCTL_PROFILE` → root `~/.config/vizctl/tokens.json` → embedded neutral default.
- **`theme.json` / `theme-dark.json` (`ResolveConfigFile`):** explicit `VIZCTL_*_FILE` override → `--profile <NAME>` / `VIZCTL_PROFILE` (does not accept `--profile FILE`) → root `~/.config/vizctl/<file>` → embedded neutral default.

### Isometric color profiles

Place an optional `iso.json` in `~/.config/vizctl/profiles/acme/`. Each key is a built-in color from the ISO canvas or player template. Each value replaces that color wherever the renderer uses it, including light and dark styles and PNG previews. Both must be six-digit hex colors. Overriding a solid face color also replaces its SVG gradient with the same solid color as the PNG preview. Partial maps retain all other defaults. For example, this changes the light and dark canvas backgrounds and the light primary color.

```json
{"#F6F1E9": "#F8FAFC", "#11161D": "#101827", "#0060A8": "#3154AF"}
```

```sh
vizctl render-iso examples/iso/checkout-evolution.iso.json --profile acme -o checkout.html --preview-1x checkout.png
```

`VIZCTL_ISO_FILE` takes precedence over `--profile`, then `VIZCTL_PROFILE`. With no name, vizctl checks the root `iso.json`. A named profile without this file uses the built-in palette, as does `--profile default` when no file override is set. The MCP ISO tools still use the built-in palette.

Additional runtime environment variables:

- `EXCALIDRAW_FONTS_URL`: optional CJK font mirror, local directory, or `none` for `render-excalidraw` (same as `--fonts-url`).
- `ALLOW_HOSTS`: extends the safe URL host allow-list in `leak-check` (same as repeatable `--allow-host`).

## Limitations & Non-Goals

- **Font fallback:** `render-chart` checks `~/Library/Fonts` only (macOS path in `internal/chartrender/chartrender.go`); Linux and headless environments fall back to the Go Font Family (`BSD-3-Clause`) embedded in `vego`. `godraw` embeds 21 core fonts with optional `--fonts-url` / `EXCALIDRAW_FONTS_URL` for CJK glyphs. `d2` uses bundled and system fonts. For `render-iso`, `--preview-1x` measures and renders text with bundled `d2` fonts (`SourceSansPro`, `SourceCodePro`) whereas standalone HTML relies on OS system font stacks.
- **`leak-check` scope & atomic `render-iso` output:** Scans text, Markdown, D2, SVG/XML/HTML, and JSON/Excalidraw/`.iso.json` files only; skips raster and binary formats (`.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.ico`, `.pdf`, `.pyc`, `.woff`/`.woff2`, `.ttf`/`.otf`, `.zip`, `.gz`). `render-iso` stages HTML in a temporary file, runs `leak-check`, and only moves it into `-o` on pass (no leaked HTML or `--preview-1x` PNG is left on disk).
- **MCP preview `leak-check`:** `preview_chart`, `preview_excalidraw`, `preview_d2`, and `preview_iso` all run `leak-check` in-process and block leaked previews with a render error.
- **Tables are lint-only:** `lint-table` validates Markdown pipe tables and HTML `<table class="viz">` artifacts; there is no table-to-PNG renderer.
- **D2 multi-board PNGs:** `render-d2` rasterizes the root board only even when a source declares `layers`, `scenarios`, or `steps`.
- **Chart locale:** `render-chart` always applies `pt-BR` number and date locales (`vego.PtBRFormat()`, `vego.PtBRTimeFormat()`); there is no `--locale` flag on `render-chart` (visible as comma decimals on the [heatmap colorbar above](#vega-lite-charts)).
- **Input read/parse exit codes:** Unlike other subcommands (exit `2`, including `lint-iso` and `render-iso`), `render-chart` exits `1` on spec read or JSON parse errors.
- **2.5D Isometric (`render-iso`) scope & parity:**
  - Closed 7 entity kinds, closed 2 UI locales (`en`, `pt-BR`), and closed semantic tones/deltas (no arbitrary hex colors; no org profile theming; `LightPalette` passes full WCAG + OKLab + Machado 2009 CVD validation via `internal/palette`, and `DarkPalette` passes WCAG + CVD floor + surface contrast).
  - `layout: "auto"` uses a deterministic layered Kahn + barycenter grid (omitting any single `x` or `y` overwrites all coordinates). Link routing uses L-bends and 1-midline doglegs only, not general multi-obstacle routing, so dense graphs can crowd labels and badges.
  - `I4` warns (fails under `--strict`) above `12` entities or `18` links per step.
  - `--preview-1x` (`d2raster`) renders flat solid fills and omits SVG gradients, `<filter>` blur/drop shadows, dark-mode CSS overrides, hover/selection golden glow (`#F5B942`), and packet animation. Use `1x` PNG previews to verify geometry and label legibility, not final HTML effects.
  - Standalone HTML `--embed` posts `{ type: "vizctl:resize", height }` via `ResizeObserver` (`>= 2px` debounce, height clamped to `0..10000`) targeting `document.referrer` origin, then `window.location.origin`, falling back to `"*"` only for opaque/`file://` iframes. Parent hosts should validate `ev.data?.type === "vizctl:resize"` and check for a finite number.
- **Offline default & opt-in network:** `d2render`, `vego`, and `internal/iso` perform no runtime network calls (remote `data.url` fetches are rejected; `player.html.tmpl` has zero external CDNs or scripts). Optional `--fonts-url` / `EXCALIDRAW_FONTS_URL` for Excalidraw CJK fonts and consumer HTML Vega-Embed snippets in the bundled skills are opt-in outside the default CLI render path.

## Bundled Skills (`skills/`)

| Skill | Scope |
| --- | --- |
| `viz-arch` | Architecture & spatial micro-diagram rules, entropy gate (prose vs table vs chart), 2.5D isometric HTML (`render-iso`/`lint-iso`) workflow, clean-context brief |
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
