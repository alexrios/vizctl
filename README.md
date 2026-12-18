# vizctl

Single offline Go CLI for linting, leak-checking, palette validation, token inspection, and rendering across Excalidraw (`godraw` embedded), D2, Vega-Lite, and data tables.

![One command: lint, render, leak-check, and 1x preview](docs/pipeline.png)

*Source: [docs/pipeline.excalidraw](docs/pipeline.excalidraw), rendered with `vizctl render-excalidraw --strict`.*

## Install

```sh
brew install alexrios/tap/vizctl
```

Or with Go:

```sh
go install github.com/alexrios/vizctl/cmd/vizctl@latest
```

Or from a local clone via [`mise`](https://mise.jdx.dev) (pins Go `1.27.5`):

```sh
mise run install         # build and link ~/.local/bin/vizctl
mise run install-skills  # link skills/ into ~/.agents, ~/.claude, ~/.gemini
vizctl doctor            # check d2, tala, Chrome, profiles, and skill links
```

## Agent Setup

Paste this prompt into your coding agent for first-time setup:

```text
Set up `vizctl` (`v0.2.1`, https://github.com/alexrios/vizctl) on this workstation for use with my diagram, chart, and table skills.

1. Install the binary via Homebrew tap:
   - `brew install alexrios/tap/vizctl`
2. To install the 5 bundled skills (`viz-arch`, `viz-chart`, `viz-table`, `draw-excalidraw`, `draw-excalidraw-pt-br`): clone `https://github.com/alexrios/vizctl.git` at tag `v0.2.1` into `~/dev/vizctl` and symlink each skill from `~/dev/vizctl/skills/<skill>` into `~/.agents/skills/`, `~/.claude/skills/`, and `~/.gemini/config/skills/` (if `mise` is available, run `mise run install-skills` inside `~/dev/vizctl`).
3. Run `vizctl doctor` and report the status of each item (`d2`, `d2plugin-tala`, `chrome`, profiles under `~/.config/vizctl/`, and the 5 skill symlinks). Do not install optional dependencies (`d2`, `d2plugin-tala`, Chrome) without asking first.
4. If I have an organization token/theme addon repo (`tokens.json`, `theme.json`, `theme-dark.json`), ask for its path before configuring `~/.config/vizctl/`. Otherwise keep the embedded neutral default profile.
5. Verify the setup by running `vizctl version` (expected: `0.2.1`) and `vizctl tokens --scope chart --format json`.
```

## Commands

Flags and positional arguments accept any order. Render commands support repeatable `-o` targets and run lint + `leak-check` in-process by default (`--no-lint`, `--no-leak-check`).

| Command | Alias | Checks | Example |
|---|---|---|---|
| `render-excalidraw` | `excalidraw`, `draw` | `E1..E7` + leak-check | `vizctl render-excalidraw a.excalidraw -o a.svg -o a.png --scale 2 --preview` |
| `lint-excalidraw` | — | `E1..E7` (`--strict`) | `vizctl lint-excalidraw a.excalidraw --strict` |
| `render-d2` | `d2` | `D1..D9` + leak-check | `vizctl render-d2 a.d2 -o a.svg --preview-1x a-1x.png` |
| `lint-d2` | — | `D1..D9` | `vizctl lint-d2 a.d2` |
| `render-chart` | `render` | `L1..L12` + leak-check | `vizctl render-chart c.vl.json -o c.svg -o c.png --scale 2 --dark` |
| `lint-chart` | `lint-spec` | `L1..L12` | `vizctl lint-chart c.vl.json` |
| `validate-palette` | — | OKLab + CVD + WCAG | `vizctl validate-palette "#0072B2,#D55E00,#009E73" --mode light --pairs all` |
| `lint-table` | — | `T1..T14` (MD/HTML) | `vizctl lint-table t.md --max-cols 9 --locale en` |
| `leak-check` | — | paths, URLs, secrets, split XML/JSON | `vizctl leak-check . --deny-list ../deny.txt` |
| `tokens` | — | profile JSON/table | `vizctl tokens --scope chart --format json` |
| `doctor` | — | env & symlinks | `vizctl doctor` |

Run `vizctl help <command>` for full flags.

**Exit codes:** `0` ok (warnings allowed unless `--strict`) · `1` rule/leak/palette/render failure · `2` usage, missing `d2`, or deny-list containment error.

## Custom Org Profiles

`vizctl` ships neutral, colorblind-safe defaults. Override without modifying the repo by placing JSON files under `~/.config/vizctl/` (or `$XDG_CONFIG_HOME/vizctl/`):

| File | Env override | Used by |
|---|---|---|
| `tokens.json` | `VIZCTL_TOKENS_FILE` | `vizctl tokens` (`--profile` also supported) |
| `theme.json` | `VIZCTL_THEME_FILE` | `vizctl render-chart` (`--theme` also supported) |
| `theme-dark.json` | `VIZCTL_THEME_DARK_FILE` | `vizctl render-chart --dark` |

## Bundled Skills (`skills/`)

| Skill | Scope |
|---|---|
| `viz-arch` | Architecture & spatial micro-diagram rules, entropy gate, clean-context brief |
| `viz-chart` | Vega-Lite chart canon, channel mapping, destination sizing |
| `viz-table` | Markdown & HTML table canon (`T1..T14`), `n/d` vs `n/a`, no em-dash |
| `draw-excalidraw` | Native Excalidraw JSON v2 authoring, delta semiotics, `1x` review |
| `draw-excalidraw-pt-br` | Same as `draw-excalidraw`, PT-BR conventions |

## Dev & Releases

```sh
mise run test                      # go test -race -count=1 ./...
mise run lint                      # gofmt + go vet ./...
goreleaser check                   # validate .goreleaser.yaml
goreleaser release --snapshot --clean
```

## License

[AGPL-3.0](LICENSE). Embedded third-party notices live in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) (`godraw` MIT, Vega v5 BSD-3-Clause, Vega-Lite v5 BSD-3-Clause).
