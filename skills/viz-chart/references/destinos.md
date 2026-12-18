# Destinos

Detalhes quando a tabela do SKILL.md não basta.

## Google Docs e Slides

- Formato: PNG com `--scale 2`, fundo branco (padrão do tema), largura de
  visualização 480 a 640 px para caber na coluna do Docs sem reduzir a fonte.
- Docs: salve o PNG ao lado do markdown e referencie `![alt](./nome.png)`; a
  exportador envia a imagem. Legenda da figura no markdown, não dentro do
  PNG.
- Slides: o PNG entra como imagem de card; use título curto no
  gráfico e deixe o achado no título do slide, sem duplicar.
- Sem SVG: o Docs rasteriza mal e perde a fonte.

## Vault Obsidian e GitLab markdown

- Formato: SVG ao lado da nota, `![alt](./nome.svg)`. GitLab renderiza SVG
  inline; o Obsidian também.
- Guarde a spec `.vl.json` junto com o SVG para regenerar; o CSV pequeno pode
  ficar embutido em `data.values`.
- O SVG gerado por `vizctl render-chart` (renderização offline em Go com
  `theme.json`, resolução local de `data.url` CSV/JSON, locales pt-BR e
  `lint-chart` + `leak-check` integrados em processo) declara `font-family` e
  não embute a fonte: quem não tem Outfit vê Helvetica ou Arial. Aceitável para
  o vault; para Docs use PNG (ou exporte ambos de uma vez com
  `vizctl render-chart nome.vl.json -o nome.svg -o nome.png --scale 2`).
- Notas em pt-BR: título e eixos em pt-BR, números com vírgula (`vizctl render-chart`
  já injeta os locales numérico e temporal pt-BR offline).

## Artifact HTML

- Duas opções: SVG inline (estático, mais simples) ou Vega-Embed via cdnjs com
  versões fixadas e o `theme.json` inline como `config`.
- Vega-Embed: carregue `vega`, `vega-lite` e `vega-embed` de
  `https://cdnjs.cloudflare.com/ajax/libs/...` com versão exata; passe
  `{"config": <theme.json>, "actions": false}`.
- Dark: respeite `prefers-color-scheme` e `data-theme`; troque `background`
  para `#1A1A3B` e textos para `#F5F5FF`/`#C1C1FB` (mesmo overlay `--dark` de
  `vizctl render-chart`). A CATEGORICA é a mesma nos dois modos; ORDINAL e
  DIVERGENTE têm variante dark em `vizctl tokens` (`~/dev/vizctl/internal/tokens/tokens.go`).
- Locale no browser: `vegaEmbed(el, spec, {formatLocale, timeFormatLocale})`
  com os mesmos dicionários pt-BR embutidos no `vizctl render-chart` (`~/dev/vizctl/internal/chartrender`).
- Tooltip é padrão em artifact: adicione `"tooltip": true` na marca. Em PNG e
  SVG não faz sentido.

## Slack

- PNG 2x, fundo branco, largura 800 px. O Slack comprime; mantenha fonte de
  eixo >= 11 pt no tamanho 1x.
