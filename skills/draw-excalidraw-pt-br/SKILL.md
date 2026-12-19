---
name: draw-excalidraw-pt-br
description: Desenha diagramas editáveis em Excalidraw nativo (JSON v2) em português do Brasil (PT-BR) e executa lint estrutural, leak-check e renderização PNG/SVG localmente em comando único com `vizctl render-excalidraw` (`godraw` embutido em Go). Use para pedidos de diagramas Excalidraw em PT-BR, informando assunto, público, fatos e destino.
---

# Desenho com Excalidraw (PT-BR)

Desenhe uma cena editável em Excalidraw com títulos, rótulos e legendas em português do Brasil corretamente acentuado, mantendo termos técnicos consolidados em inglês sem tradução forçada (ex.: API Gateway, Kafka, Redis, gRPC, webhook, outbox, cache miss, payload, schema, wireframe). Antes de desenhar, leia `viz-arch` (`~/.agents/skills/viz-arch/SKILL.md` ou `~/.gemini/config/skills/viz-arch/SKILL.md`) e `viz-arch/references/notacao.md` / `viz-arch/references/regras.md` para critérios de significado e legibilidade.

Cada diagrama responde a uma única pergunta: escreva essa pergunta ou a afirmação que a responde como título (nunca um rótulo vago de tópico). Ao receber um brief (afirmação/tese, leitor + destino, a pergunta central, fatos concretos/caminhos no código, delta `+`/`~`/`-`, diretório de saída), agrupe todas as dúvidas essenciais em uma única mensagem antes de desenhar, sem adivinhar. Se fatos inspecionados no código contradisserem o brief, desenhe o que é verdadeiro e aponte a divergência para corrigir a prosa.

## Quando desenhar e Micro-formas espaciais

- **Visões arquiteturais** (`viz-arch`): C4 (contexto, contêiner, componente), sequência, implantação (deployment), máquinas de estados e fluxos assíncronos de integração/mensageria (filas, webhooks, retries, outbox, mudança de fronteira/ownership).
- **Micro-diagramas espaciais** (quando o alinhamento geométrico *é* a explicação):
  - **Antes / Depois** (*Before / After*): desenhe exatamente as mesmas coordenadas duas vezes para que a invariância espacial isole apenas o delta.
  - **Anatomia de string / URI / payload**: literal monoespaçado (`fontFamily: 3`) decomposto em segmentos alinhados e rotulados.
  - **Card de mutação de registro / schema**: deltas concretos de linha/chave e invariantes explícitas (ex.: campos nunca persistidos).
  - **Wireframe de UI com delta isolado**: moldura neutra/acromática para destacar apenas o controle ou região alterada.
- **Quando NÃO desenhar (filtro de entropia e roteamento)**:
  - **Não** desenhe fluxos lineares triviais (`<= 3` passos sem ramificação), diffs só de tamanho ou mapas de arquivos/diretórios — escreva em prosa.
  - Encaminhe matrizes não topológicas de comparação de opções para `viz-table`.
  - Encaminhe séries quantitativas, linhas do tempo de métricas e proporções para `viz-chart` (nunca desenhe eixos métricos falsos).

## Semiótica de Delta, Rótulos e Acessibilidade na Cena

- **Preserve as formas arquiteturais**: mantenha as formas de `viz-arch` para indicar *o que o elemento é* (atores, sistemas, contêineres, cilindros/bancos de dados, filas/canais, fronteiras), sem achatar tudo em retângulos uniformes.
- **Delta diacrônico ortogonal (tripla redundância)**: mantenha os elementos de **baseline** inalterados neutros/acromáticos (texto e traço escuros fixos sobre preenchimento neutro claro) e codifique mudanças com três sinais simultâneos:
  - **Glifo de prefixo**: `+` adicionado, `~` modificado (restrito ao que mudou, nunca sobrecarregado para cache/opcional), `-` removido (mantenha visível com rótulo esmaecido e tachado via elemento `line` horizontal sobreposto, sem apagar em silêncio).
  - **`strokeStyle`**: `"solid"` (`+`), `"dashed"` (`~`), borda neutra `"dashed"` ou `"dotted"` (`-`).
  - **Cores compatíveis com WCAG e daltonismo (CVD)**: contraste de texto normal `>= 4.5:1` contra o preenchimento (nunca use tons médios de borda em texto pequeno sobre fundo claro); contraste de bordas e setas `>= 3.0:1` contra o fundo do canvas e o preenchimento; matizes distinguíveis sob protanopia, deuteranopia e tritanopia (nunca combine vermelho contra verde).
- **Sinais de resultado vs. delta**: mantenha sinais de resultado/valência epistêmica (`✓` validado/escolhido, `✗` falha/rejeitado com `"dotted"` ou `strokeWidth` mais espesso, `?` proposto/incerto) visualmente distintos de `+` adicionado. Em renderizações offline com `vizctl render-excalidraw` (`godraw` embutido), confira `✓`/`✗` no PNG `1x` (famílias `fontFamily` embutidas sem os glifos `U+2713`/`U+2717` ou `U+0336` combinante exibem caixa `.notdef`; use elemento `line` para tachado e troque `fontFamily` ou desenhe traços vetoriais se isso ocorrer).
- **Legenda inferior**: sempre que usar sinais, inclua legenda na base indexando apenas os sinais presentes (incluindo entrada/amostra explícita sem depender de cor para o baseline inalterado) nos termos do domínio (`+ Outbox Relay adicionado`, `✗ Reserva expirada`) — nunca nomes puros de cor (`"azul = adicionado"`, `"cinza comum"`).
- **Rótulos para leitor frio e valores concretos**: use termos claros do domínio compreensíveis sem abrir o código-fonte; explique símbolos tersos ou opacos no primeiro uso (`Diretórios (case "D")`, `grupo e outros (0077)`); use exemplos reais do domínio (`3 bloqueios em 1 lote`, nunca `foo`, `N`, `TODO`); proíba códigos inventados (`K01`, `S1`) e siglas sem explicação.
- **Vínculos de setas e canvas opaco**: ancore toda seta com `startBinding` e `endBinding` em elementos delimitados (registrando-a em `boundElements`), nunca solta sobre texto flutuante. Fixe `appState.viewBackgroundColor` claro e opaco (ex.: `"#FEFEFE"`) e `strokeColor` explícito em textos e linhas, evitando `--transparent` salvo pedido explícito para superfície controlada, para que temas escuros nunca apaguem textos ou traços escuros.

## Formato JSON v2 e autoria

- **Excalidraw nativo por padrão**, inclusive para sequências (participantes, linhas de vida, mensagens e fragmentos `alt`/`else` como elementos editáveis) com coordenadas explícitas no canvas (nunca dispute com motor de auto-layout além de 2 renderizações). Use Mermaid só se pedido explicitamente.
- Sem imagens externas, links ou recursos remotos na cena.
- JSON v2 compacto (`"type": "excalidraw"`, `"version": 2`, `"appState"`, `"elements"`):
  - Dimensione a cena para a largura de leitura (`640–940 px`, ~`700 px` em colunas de MR/PR e docs), com `fontSize` legível (`>= 14–16 px`) e ~5% de folga horizontal nos contêineres.
  - Todo elemento tem `id` único, `type`, `x`, `y`, `width` e `height` (não negativos).
  - Linhas/setas incluem `points` relativos à origem; textos incluem `text` e `fontSize`.
  - Inclua estilo, alinhamento e vínculos (`boundElements`, `containerId`, `startBinding`/`endBinding`) quando afetarem o desenho; omita defaults repetidos (`seed`, `versionNonce`, `updated`, `isDeleted`, `opacity`, arrays vazios e nulos).

### Regras finas de sequência e micro-diagramas

- **Sequência**:
  - **Máscaras de rótulo de seta**: posicione o retângulo de máscara **4–6 px ACIMA do eixo da seta** (ou encurte a largura da máscara em pelo menos `16 px` antes da ponta da seta) para **nunca** cortar pontas de seta.
  - **Ícones `✓`/`✗` junto ao passo**: ancore ícones vetoriais ou textuais `✓`/`✗` rente ao número do passo (`x` calculado a partir da borda esquerda real do rótulo, sem colidir com barras de ativação).
  - **Semântica de linha e timeout**: separe divisórias de fragmento `alt`/`else` das setas de resposta na legenda; use nota local ou indicador quebrado para `timeout (sem resposta)` em vez de uma seta saindo do par que não respondeu; mantenha o estilo tracejado (assíncrono) no consumo de fila, nunca linha sólida síncrona.
- **Micro-diagramas**:
  - **Glifo vetorial `~`**: desenhe `~` com a **mesma altura óptica e espessura de traço** (`strokeWidth`) de `+`, `-`, `✓` e `✗`.
  - **Alinhamento fino em cards e anatomias**: alinhe todos os comentários/anotações à direita em uma **única coluna `x`** nos cards de registro/schema; dê folga horizontal para delimitadores literais (`&`, `?`, `/`) ao lado de pills adjacentes; desloque tachados horizontais (`line`) de forma limpa em relação ao prefixo `-`.

## Renderização única (`vizctl render-excalidraw`), Lint `E1..E7`, Verificação `1x` e Leak Check

Renderize offline em **um único comando** com `vizctl render-excalidraw` (aliases: `excalidraw`, `draw`), que embute `github.com/alexrios/godraw` diretamente como biblioteca Go em processo (21 fontes principais embutidas, sem Node/Chromium, sem depender de binário externo `godraw` e sem encadear comandos):

```bash
# Comando único para MRs/PRs/docs: lint E1..E7 + leak-check + SVG + prévia PNG 1x (<= 700 px) para revisão por modelo de visão-linguagem (VLM)
vizctl render-excalidraw diagram.excalidraw -o diagram.svg --preview-1x diagram-1x.png

# Comando único completo (SVG + PNG 2x para Google Docs/Slides/Slack + prévia PNG 1x)
vizctl render-excalidraw diagram.excalidraw -o diagram.svg -o diagram.png --scale 2 --preview-1x diagram-1x.png

# Lint estrutural e semiótico isolado sem renderizar (opcionalmente promovendo avisos E2..E7 para exit 1 com --strict)
vizctl lint-excalidraw diagram.excalidraw [--strict] [--format text|json]
```

`vizctl render-excalidraw` analisa a cena uma única vez em memória e executa por padrão o **lint estrutural e semiótico (`E1`..`E7`)** (`E1` falha em cena vazia, `width`/`height` negativos ou `id` duplicado; `E2` avisa fundo ausente/transparente sem `--transparent`; `E3` avisa seta sem `startBinding`/`endBinding` válidos; `E4` avisa contraste WCAG `< 4.5:1` em texto normal ou `< 3.0:1` em bordas `#RRGGBB`; `E5` avisa violação da tripla redundância de delta — forma colorida sem glifo de prefixo `+`/`~`/`-`/`✓`/`✗`/`?`, `strokeStyle` incompatível ou ausência de legenda; `E6` avisa placeholders para leitor frio como `foo`/`bar`/`TODO`/`N items` ou códigos curtos inventados sem glossário como `K01`/`S1`/`RL`; `E7` avisa transbordamento estimado de largura ou altura do texto dentro da forma contêiner) mais o **`leak-check` em processo** sobre o `.excalidraw` e todos os `.svg` gerados.

Flags verificadas de `vizctl render-excalidraw <scene.excalidraw|->`: `-o`/`--out <arquivo|-|dir/>` (repetível; infere `.svg` ou `.png` pela extensão), `--preview-1x <arquivo.png>` ou `--preview` (gera `<stem>-1x.png` com `scale=1` e `max-width=700`), `--format <png|svg>`, `--scale <float>`, `--max-width <px>`, `--max-height <px>`, `--padding <px>`, `--theme <light|dark>`, `--transparent`, `--frame-id <id>`, `--all-frames` (com `-o <dir/>`), `--fonts-url <url|dir|none>`, `--timeout <ms>`, `--strict` (promove avisos `E2`..`E7` para `exit 1`), `--no-lint`, `--no-leak-check`, `--deny-list <FILE>` (mantenha fora do diretório escaneado) e `--allow-host <HOST>` (repetível). Se `vizctl` faltar no `PATH`, instale com `go install github.com/alexrios/vizctl/cmd/vizctl@latest` ou `mise run install` no diretório do clone do `vizctl`.

### Fluxo de entrega e verificação

1. Salve `.excalidraw` no destino pedido (mantenha fora do repositório, em artefatos da sessão ou anexo do MR/PR, salvo pedido explícito para documentação durável versionada).
2. **Rode `vizctl render-excalidraw` em uma única invocação** gerando a(s) saída(s) do destino (`-o diagram.svg` e/ou `-o diagram.png --scale 2` para Google Docs, Slides ou Slack) junto com `--preview-1x diagram-1x.png` (ou `--preview`), passando `--deny-list FILE` (fora do diretório-alvo) ou `--allow-host HOST` quando aplicável — `E1`..`E7` e `leak-check` já rodam em processo automaticamente.
3. **Inspecione `diagram-1x.png` na largura real `1x` do leitor** (`<= 700 px`) via `read_file` — nunca confie apenas em prévias Retina `--scale 2` (`1400 px`), que mascaram fontes pequenas demais. Confira leitura fria dos rótulos, consistência de sinais/bordas, vínculos das setas, cortes e sobreposições; se ajustar o JSON, reexecute o comando único `vizctl render-excalidraw` e reinspecione o PNG `1x`.
4. Devolva links clicáveis (`file://`) da cena e do(s) arquivo(s) exportado(s), acompanhados de **legenda de 1 frase (caption)** e **`alt text` semântico**. Mantenha o enquadramento do problema e a tese pesquisável em prosa antes da figura, indique qual parágrafo redundante de narração topológica passo a passo pode ser cortado e relate eventuais lacunas materiais de verificação.
