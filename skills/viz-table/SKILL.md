---
name: viz-table
description: Build data tables (markdown for vault, GitLab and Google Docs; HTML for artifacts) that follow the table canon (Schwabish, Few, Bringhurst, Butterick, Tufte, Datawrapper) and the active token profile, then lint them. Use when the user asks for a table, comparison matrix or "tabela", says "monta uma tabela com isso", "tabela comparativa", "coloca isso numa tabela", or when data has more than about 7 categories with exact values that a chart would blur. Do not use for charts (viz-chart) or architecture diagrams (viz-arch).
---

# viz-table

Produza tabelas que respondem a uma pergunta do leitor, com números alinhados, unidade no
header, sem grade e sem célula vazia, e prove isso com `vizctl lint-table` antes de entregar.

## Quando é tabela, quando não é

Use tabela quando o leitor precisa de valores exatos, vai comparar itens um a um ou
consultar um valor específico [Few cap. 3]. Use gráfico (skill `viz-chart`) quando a mensagem
é tendência, forma ou distribuição. Dois cortes rápidos:

- Até 3 números: escreva na frase, sem tabela (heurística) [Few cap. 3].
- Mais de cerca de 30 linhas sem ordenação que ajude: vire gráfico ou divida em tabelas
  menores por grupo (heurística) [Few cap. 9; Datawrapper].

## Formato por destino

Markdown é o padrão. HTML só quando o destino é um artifact.

| Destino | Formato | Como |
|---|---|---|
| Google Docs / Slides | Markdown | exportador aplica o perfil ativo no post-pass |
| Obsidian / GitLab | Markdown | renderizam `---:` nativamente |
| Artifact HTML | `<table class="viz">` com o CSS de `references/html-css.md` | `class="num"` em todo `<td>` numérico; dark via `prefers-color-scheme` |

Pergunte o destino quando não for óbvio pelo contexto (arquivo aberto, pedido explícito,
skill que chamou esta).

## Procedimento

1. Escreva a pergunta do leitor em uma frase ("qual serviço tem o pior p95?") e ordene as
   linhas por ela: por valor para ranking, alfabética para consulta, temporal para evolução
   [Schwabish G9; Few cap. 9]. Toda coluna que não ajuda a responder sai.
2. Defina as colunas: até 7, primeira coluna é o identificador em texto, cada coluna
   numérica leva unidade e escala no header, `(ms)`, `(R$ mil)`, `(%)`, `(un)`
   [Schwabish G7; Few cap. 9]. Fixe uma precisão por coluna e use a menor que responde
   à pergunta [Schwabish G5].
3. Escolha o formato pela tabela de destinos acima. Em markdown, alinhe números com `---:`
   e texto com `---`. Em HTML, copie o snippet de `references/html-css.md` e troque só o
   conteúdo.
4. Escreva a tabela com legenda numerada antes ("Tabela 1. O quê, onde, quando.") e nota
   de fonte depois. Vírgula decimal, ponto de milhar. Diferencie `n/d` (dado não coletado)
   de `n/a` (não aplicável, ex.: 0 incidentes) [Datawrapper], mantendo a proibição de
   em-dash/en-dash (`T7`). Linha Total, se houver, é a última e em negrito [Few cap. 9]:
   **nunca** agregue colunas de percentil (`p50`, `p95`, `p99`) por soma ou média ponderada
   (use `n/a` ou o percentil global medido, `T13`) e confira somas aditivas (`T14`).
5. Rode o lint até exit 0:

   ```bash
   vizctl lint-table tabela.md
   vizctl lint-table tabela.html
   vizctl lint-table tabela.md --max-cols 9 --locale en --format json
   ```

   O lint detecta markdown ou HTML pelo conteúdo, imprime `OK Tx` ou `FALHA Tx: motivo
   [fonte]` (ou JSON com `--format json`) e sai com 1 em qualquer falha. Corrija a tabela, nunca o lint. Só relaxe
   `--max-cols` quando o leitor pediu a tabela larga e sabe o custo.

## Checklist antes de entregar

Regras que o lint não vê (as demais estão em `references/regras.md` com `lint: Tx`):

- A tabela responde à pergunta escrita no passo 1 e as linhas estão na ordem dessa
  pergunta [Schwabish G9].
- Números à direita, texto à esquerda, header alinhado como o conteúdo [Schwabish G3, G4;
  Bringhurst 3.2].
- Algarismos tabulares no HTML (`tabular-nums`) [Butterick]; em markdown o destino cuida.
- Sem regras verticais, sem grade, sem zebra. Regras horizontais só sob o header, sobre o
  total e no fim [Schwabish G2; Tufte Envisioning cap. 3]. Em markdown isso é dado pelo
  renderizador; não tente simular com caracteres.
- Grupos de linhas separados por espaço, não por linha [Tufte Envisioning cap. 3].
- Destaque só com cor de estado do perfil (`#166534`, `#854D0E`, `#991B1B`), um por tabela,
  e só quando o valor tem semântica de estado [Schwabish G8]. Em células HTML destacadas,
  inclua **redundância não cromática** (negrito + nota de limiar, ex.: `> 20%`). Nenhum emoji, ícone decorativo
  ou seta em célula; sparkline ou mini barra só quando a pergunta é tendência ou ranking
  dentro da tabela [Schwabish G10; Few cap. 9].
- Sem em-dash nem en-dash em lugar nenhum: faixas com "a", dado não coletado com `n/d` e
  não aplicável com `n/a`. Convenção deste projeto; Butterick recomenda en-dash em faixas e esta skill diverge dele de propósito.
- O texto ao redor diz o que ver na tabela; a tabela prova [Few cap. 16].

## Exemplo mínimo (markdown, passa no lint)

```markdown
Tabela 1. Latência por serviço, produção, agosto de 2026.

| Serviço | Requisições (mil/dia) | p50 (ms) | p95 (ms) |
|---|---:|---:|---:|
| svc-orders | 1.240,5 | 385,0 | 5.300,0 |
| svc-billing | 312,0 | 610,2 | 6.010,4 |
| api (monólito) | 98,7 | 120,0 | 890,0 |
| **Total** | **1.651,2** | **n/a** | **n/a** |

Fonte: Datadog APM, corte em 31/08/2026. Percentis não são aditivos nem ponderáveis por média; `n/a` indica ausência de percentil global medido.
```

Falhas típicas que o lint devolve: `T1` coluna numérica com `---` em vez de `---:`; `T2`
header sem unidade; `T3` mais de 7 colunas; `T4` `385` e `610,2` na mesma coluna; `T5`
célula vazia; `T8` `385.0` em documento pt-BR; `T13` percentil agregado em linha Total;
`T14` soma da linha Total divergindo das linhas acima.

## Matriz comparativa (células de texto)

Quando a tabela compara opções por critérios (ferramenta A versus B, "tabela comparativa"),
as regras de número não se aplicam, mas o resto vale:

- Critérios nas linhas, opções nas colunas; a primeira coluna é o critério em texto.
- Célula com palavra ou frase curta ("sim", "não", "parcial: só leitura"), nunca emoji,
  check ou traço [Few cap. 9]. Ausência de informação é `n/d`.
- Uma coluna "Decisão" ou "Recomendação" só se a tabela sustenta a decisão; senão a
  decisão vai no texto e a tabela prova.
- O lint roda igual e cobre T3, T5 e T7; alinhamento e precisão ficam de fora porque não
  há coluna numérica.

## Tokens

`vizctl tokens --scope table` lê `$XDG_CONFIG_HOME/vizctl/tokens.json` ou
`~/.config/vizctl/tokens.json` (ou `$VIZCTL_TOKENS_FILE` / `--profile`) com fallback
para o perfil neutro embutido no `vizctl` (`internal/tokens/default_tokens.json`).
Valores escuros seguem `table_dark` do perfil ativo.

## Referências

- `references/regras.md`: regras A1 a F3 com fonte e `lint: Tx` ou `manual`.
- `references/html-css.md`: snippet `<table class="viz">` com CSS light e dark.
- `references/bibliografia.md`: obras e o que cada uma contribuiu.
- `vizctl lint-table`: T1 a T8 e T13 a T14 para markdown e HTML, T9 a T12 só HTML.
- `vizctl tokens --scope table`: tokens de tabela do perfil ativo (`~/.config/vizctl/tokens.json` ou default neutro).
