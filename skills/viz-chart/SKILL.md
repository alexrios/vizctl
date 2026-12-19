---
name: viz-chart
description: Create charts (bar, line, area, scatter, heatmap, sparkline, small multiples) as Vega-Lite specs rendered to SVG or PNG, or matplotlib/plotnine figures, following the chart canon (Tufte, Wilkinson, Munzner, Wilke, Few, Knaflic, Bertin, FT Visual Vocabulary) and a CVD-validated token profile, then lint them. Use when the user asks for a chart, graph, plot, figure or "gráfico", says "visualizar esses dados", "faz um gráfico disso", "plota isso", "mostra a tendência", or needs a figure for Google Docs, Slides, Obsidian, GitLab markdown or an HTML artifact. Do not use for tables (viz-table) or architecture diagrams (viz-arch).
---

# viz-chart

Gere gráficos que um leitor lê certo na primeira olhada e que parecem parte do
mesmo sistema: perfil de tokens ativo, paleta validada para daltonismo, texto em
pt-BR e regras do cânone conferidas com `vizctl` antes de renderizar.

## Quando não é gráfico

- Até 3 números: escreva a frase.
- Valores exatos para consulta ou mais de 7 categorias com significado: use a
  skill viz-table.
- Um valor atual com delta: número em destaque, sparkline só se houver série.
- Arquitetura, fluxo de serviços, sequência: skill viz-arch.

## Procedimento

Siga na ordem. A cor vem por último e vem do tema, não da spec.

### 1. Declarar a tarefa

Escreva em uma linha o que o leitor precisa fazer e por quê: comparar
magnitude, ver tendência, achar desvio de meta, ver parte do todo, ver
distribuição, ver correlação [Munzner cap. 2 e 3]. Anote a audiência e o
destino (Docs, Slides, vault, GitLab, artifact). Sem destino óbvio, pergunte.

### 2. Escolher a forma

Consulte `references/forma.md` e pegue a forma padrão da tarefa. Registre a
anti-forma que está evitando. Regras fixas: barras horizontais ordenadas por
valor para comparar categorias; linha para tempo; sem pizza acima de 3 fatias;
sem eixo y duplo; mais de 6 séries vira small multiples ou "Outros".

### 3. Mapear canais

Posição em eixo comum > comprimento > ângulo > área > cor [Munzner cap. 5;
Bertin]. A variável mais importante ocupa o canal mais eficaz. Cor faz um só
trabalho por gráfico: identidade (CATEGORICA), magnitude (SEQUENCIAL), ordem
(ORDINAL), polaridade (DIVERGENTE) ou estado (ESTADO). Nunca dois ao mesmo
tempo.

### 4. Escrever a spec Vega-Lite

Salve como `nome.vl.json` ao lado dos dados. Regras da escrita:

- Sem cor inline em `mark` nem `scale.range`: o tema embutido
  (`default_theme.json`) traz a paleta neutra e pode ser sobrescrito por
  `$VIZCTL_THEME_FILE`, `$XDG_CONFIG_HOME/vizctl/theme.json` ou
  `~/.config/vizctl/theme.json`. Exceções semânticas: ESTADO e ENFASE, com
  `scale.domain` e `scale.range` explícitos e comentário no título do porquê.
- `title.text` declarativo com verbo, afirmando o achado [Knaflic cap. 1 e 7].
  `title.subtitle` com o que está sendo medido, fonte e data.
- Unidade no título do eixo quantitativo usando tokens reconhecidos pelo
  `speclint` (`ms`, `s`, `min`, `h`, `dia`, `dias`, `meses`, `un`),
  substrings (`%`, `R$`, `(`, `/`) ou `axis.format` que já formata
  [Few cap. 12]. Para `mil`, escreva entre parênteses (ex.: `(mil)`) para não
  disparar `L5`.
- Datas ISO em CSV: declare `"format": {"parse": {"campo": "date:'%Y-%m-%d'"}}`
  na `data`, senão o Vega interpreta como UTC e o mês recua um dia em UTC-3.
- Números e datas pt-BR saem do locale que o `vizctl render-chart` injeta
  offline; use formatos d3 (`,.0f`, `.1%`, `$,.2f` vira `R$`). Não dependa de
  `config.locale` na spec.
- `data.url` relativo é aceito: `vizctl render-chart` embute o CSV ou JSON ao
  lado da spec.
- Séries com 2 ou mais valores nominais: prefira **rótulos diretos no fim da linha ou dentro da fatia** (nunca dependa só de cor + legenda externa em linhas multi-série ou gráficos `arc`/pizza).
- Unidades citadas em `title.subtitle` (ex.: `R$ mi`) precisam aparecer de fato nos valores renderizados, títulos ou formatos dos eixos.
- Gráficos de dispersão (*scatter*) cujo título afirma tendência ou correlação devem incluir linha de regressão e rotular outliers relevantes.
- Aplique folga no domínio/escala X para que ticks e pontos das extremidades não fiquem cortados ou apertados; evite grade horizontal redundante atrás de barras horizontais já rotuladas diretamente.

Modelo mínimo:

```json
{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": {"text": "MAU cresceu 13% entre março e agosto",
            "subtitle": "Usuários ativos por mês. Fonte: analytics.mau, 08/09/2026"},
  "data": {"url": "mau.csv", "format": {"parse": {"mes": "date:'%Y-%m-%d'"}}},
  "mark": "bar",
  "encoding": {
    "x": {"field": "mes", "type": "ordinal", "timeUnit": "yearmonth",
          "axis": {"title": null, "format": "%b/%y"}},
    "y": {"field": "mau", "type": "quantitative",
          "axis": {"title": "Usuários ativos (un)", "format": ",.0f"}}
  }
}
```

### 5. Rodar o lint até exit 0

Para validar apenas a spec sem renderizar (`vizctl render-chart` já executa este
lint automaticamente em processo por padrão):

```bash
vizctl lint-chart nome.vl.json [--format text|json]
```

L1 título declarativo; L2 sem eixo y duplo; L3 barra e área partem do zero;
L4 cor nominal até 6 valores e sem `scheme` fora do tema; L5 unidade no eixo
(aviso); L6 pizza até 3 fatias; L7 legenda com várias séries (aviso); L8 cor
quantitativa sem `scheme`; L9 `data.url` relativo (aviso); L10 unidade
monetária do `subtitle` ausente nos eixos/formatos ou camada `text` (aviso);
L11 *scatter* com título de tendência/correlação sem linha de regressão ou
rótulos de outliers (aviso); L12 linha multi-série nominal ou `arc` sem camada
`text` de rótulos diretos (aviso). Cada regra e sua fonte estão em
`references/regras.md`. Corrija a spec, nunca o lint.

### 6. Renderizar

```bash
# Comando único: executa lint-chart (L1..L12) + leak-check em processo e exporta SVG e PNG 2x na mesma passagem
vizctl render-chart nome.vl.json -o nome.svg -o nome.png --scale 2

# Saída única ou superfície escura (--dark)
vizctl render-chart nome.vl.json -o nome.svg
vizctl render-chart nome.vl.json -o nome.png --scale 2 --dark
```

`vizctl render-chart` (alias: `render`) aceita `-o`/`--out` repetível para gerar
múltiplos alvos `.svg` e `.png` em uma única passagem em Go puro (sem Chrome e
sem JavaScript, via `vego` embutido) e executa **`lint-chart` (`L1`..`L12`) e
`leak-check` em processo por padrão** (abortando com `exit 1` antes de
renderizar em qualquer falha `L1`..`L8` ou se houver vazamento na spec ou nos
SVGs; `--no-lint` e `--no-leak-check` desativam quando necessário, e
`--deny-list FILE` / `--allow-host HOST` são repassados ao `leak-check`). O
binário embute o motor Vega-Lite v5 offline em Go puro (`vego`): funde
`theme.json` embutido por baixo do `config` da spec (a spec vence), embute
dados locais de `data.url` (`.csv` ou `.json`), carrega fontes de
`~/Library/Fonts` no macOS (com fallback para a família Go Font embutida em
Linux/CI sem tofu) e injeta os locales numérico e temporal pt-BR sem
dependências externas. `--dark` troca a superfície para `#0F172A` por padrão e os
textos para os tons claros (`theme-dark.json` pode sobrescrever; `--no-theme`
desativa o tema padrão e `--theme ARQUIVO` aplica um JSON customizado).

`vizctl` substitui todos os scripts locais desta skill. Perfis de tema e
stylesheets opcionais (por exemplo, um `.mplstyle` para matplotlib ou plotnine)
pertencem ao perfil organizacional ou à configuração do usuário fora deste
repositório; em matplotlib/plotnine, defina o ciclo de cores como a CATEGORICA
e salve com 200 dpi (`ax.bar` e `ax.plot` têm ciclos separados no matplotlib,
então passe `color=` ao misturar marcas).

### 7. Olhar o resultado

Inspecione o PNG via `read_file`. Verifique: rótulos colidindo ou cortados, título cabendo em
uma linha, eixo x legível sem rotação, barras partindo do zero, legenda perto
do dado, cor fazendo um só trabalho, nada de grade vertical. O validador de
paleta cobre cor; layout só o olho cobre. Se algo colidir, ajuste `width`,
`height`, `labelLimit` ou troque para horizontal e volte ao passo 5.

## Checklist antes de entregar

1. Título afirma o achado, não descreve os eixos [Knaflic cap. 1 e 7].
2. Fonte e data no subtitle [Wilke cap. 22].
3. Barras e áreas começam no zero [Tufte VDQI cap. 2].
4. Um eixo y [Few cap. 12; Wilke cap. 21].
5. Categorias ordenadas por valor, não alfabéticas [Few cap. 11; Wilke cap. 6].
6. Até 6 séries (heurística), cor da CATEGORICA em ordem fixa [Munzner cap. 10; Wilke cap. 19].
7. Sequencial é um matiz, claro para escuro; divergente tem neutro no centro
   [Wilke cap. 4].
8. Sem grade vertical, sem moldura, sem 3D [Tufte VDQI cap. 4 e 5; Wilke cap. 26].
9. Rótulo direto só no ponto que sustenta o título [Knaflic cap. 4].
10. Números com vírgula decimal e unidade visível [Few cap. 12].

## Destinos

| Destino | Formato | Como |
|---|---|---|
| Google Docs / Slides | PNG 2x, fundo branco | imagem no markdown ou slide |
| Obsidian / GitLab markdown | SVG ao lado da nota, `![alt](./nome.svg)`; guarde a `.vl.json` junto | GitLab e Obsidian renderizam SVG |
| Artifact HTML | Vega-Embed via cdnjs (versões fixadas; exige rede, diferente do render offline do `vizctl`) com `theme.json` inline, ou SVG inline | respeitar `prefers-color-scheme` com `SUPERFICIE["dark"]` |

Detalhes em `references/destinos.md`.

## Paleta

Fonte única (SSOT) em `internal/tokens/default_tokens.json` (consultável com
`vizctl tokens`); `~/.config/vizctl/theme.json` (e eventual `.mplstyle` do
perfil do usuário) copiam os mesmos hexes.

| Papel | Hexes |
|---|---|
| CATEGORICA | `#0072B2 #D55E00 #009E73 #C026D3 #A16207 #0284C7` |
| SEQUENCIAL | escala sequencial do perfil |
| ORDINAL light / dark | rampa ordinal do perfil ativo (light / dark) |
| DIVERGENTE light | `#D55E00 #EBB194 #E5E7EB #8BB8D9 #0072B2` |
| ESTADO | `#166534 #854D0E #991B1B`, nunca como série |
| SUPERFICIE | `#FFFFFF` / `#0F172A` |

Mudou um hex em `internal/tokens/default_tokens.json` (ou em `~/.config/vizctl/tokens.json`): rode

```bash
vizctl validate-palette "#hex,#hex,..." --mode light [--format text|json]
vizctl validate-palette "#hex,#hex,..." --mode dark --surface "#0F172A" [--format text|json]
vizctl validate-palette "#hex,#hex,..." --ordinal [--format text|json]
```

até exit 0 nos dois modos, replique em `~/.config/vizctl/theme.json` (e no ativo
embutido do `vizctl`) e em eventuais stylesheets do perfil do usuário, e cole os
relatórios em `references/paleta.md`. Rampas passam com `--ordinal`; scatter,
bolhas e mapas exigem `--pairs all` e ficam nos 3 primeiros slots (`--tritan`
adiciona simulação de tritanopia).

## Fontes

O tema embutido (`internal/chartrender/assets/default_theme.json`) usa a pilha
sans de sistema (`-apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif`),
com fallback para a família Go Font embutida em Linux/CI. Apenas se um
`theme.json` customizado pedir `Outfit` ausente em `~/Library/Fonts`,
`vizctl render-chart` emite aviso (`MissingOutfitWarning`) e cai para a família
Go Font embutida; em SVGs, `font-family` depende das fontes de quem abre o
arquivo.

## Referências

- `references/forma.md`: tarefa para forma, alternativa e anti-forma; quando
  não é gráfico.
- `references/regras.md`: R1 a R25 com citação conferida, `lint: Lx` ou `manual`, e a
  lista de divergências deliberadas do cânone.
- `references/paleta.md`: paletas, relatórios do validador, como derivar.
- `references/destinos.md`: detalhes por destino.
- `references/bibliografia.md`: obras e o que cada uma contribuiu.
