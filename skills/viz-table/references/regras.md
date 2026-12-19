# Regras de tabela

Cada regra cita a fonte em forma curta (obras em `bibliografia.md`) e declara se o
`vizctl lint-table` a verifica (`lint: Tx`) ou se é julgamento (`manual`). Numeração de
Schwabish segue as dez guidelines de "Ten Guidelines for Better Tables" (2020). Few é
"Show Me the Numbers", 2ª edição: cap. 3 "Differing roles of tables and graphs", cap. 4
"Fundamental variations of tables", cap. 9 "Table design". Limiares marcados como
`heurística` são escolha desta skill, não número dos autores.

## A. Antes de desenhar

| Id | Regra | Fonte | Verificação |
|---|---|---|---|
| A1 | Use tabela quando o leitor precisa de valores exatos, vai comparar itens individuais ou consultar um valor específico. Use gráfico quando a mensagem é forma, tendência ou distribuição. | Few cap. 3 | manual |
| A2 | Até 3 números viram frase no texto; a tabela não paga o custo de leitura. Heurística. | Few cap. 3 | manual |
| A3 | Mais de cerca de 30 linhas sem ordenação útil vira gráfico ou se divide em tabelas menores por grupo. Heurística. | Few cap. 9; Datawrapper | manual |
| A4 | Escreva a pergunta que o leitor faz à tabela antes de escolher colunas. Toda coluna responde a essa pergunta ou sai. | Few cap. 9; Tufte Envisioning cap. 3 | manual |
| A5 | Ordene as linhas pela pergunta: por valor quando a pergunta é "quem é maior", alfabética quando é consulta, temporal quando é evolução. Nunca pela ordem em que os dados chegaram. | Schwabish G9; Few cap. 9 | manual |

## B. Colunas e cabeçalho

| Id | Regra | Fonte | Verificação |
|---|---|---|---|
| B1 | Até 7 colunas. Acima disso, divida a tabela ou mova colunas para uma segunda tabela. Heurística. | Few cap. 9 | lint: T3 |
| B2 | Unidade e escala no header (`(ms)`, `(R$ mil)`, `(%)`), nunca repetida em cada célula. Contagens levam `(un)` ou `(n)`. | Schwabish G7 | lint: T2 |
| B3 | Header alinhado como o conteúdo da coluna: à direita sobre números, à esquerda sobre texto. | Schwabish G3, G4; Bringhurst 3.2 | lint: T1 (md), T11 (HTML, só `td`; `th` manual) |
| B4 | Header visualmente separado do corpo: fundo `#F1F5F9` e regra abaixo, ou negrito, nunca os dois mais caixa alta. | Schwabish G1 | lint: T12 (HTML); manual (md) |
| B5 | Primeira coluna é o identificador da linha, em texto, à esquerda. | Few cap. 9 | manual |

## C. Números

| Id | Regra | Fonte | Verificação |
|---|---|---|---|
| C1 | Números alinhados à direita, com `---:` em markdown e `class="num"` em HTML. | Schwabish G3; Bringhurst 3.2 | lint: T1, T11 |
| C2 | Algarismos tabulares (`font-variant-numeric: tabular-nums`) para as colunas se empilharem. Em markdown isso é dado pelo destino; no HTML é obrigatório. | Butterick, "alternate figures"; Bringhurst 3.2 | lint: T10 |
| C3 | Mesma precisão em toda a coluna. Escolha a menor precisão que responde à pergunta. | Schwabish G5; Few cap. 9 | lint: T4 |
| C4 | Vírgula decimal e ponto de milhar (pt-BR). Use `--locale en` só se o documento inteiro estiver em inglês. | Datawrapper; convenção do projeto | lint: T8 |
| C5 | Célula vazia é proibida. Diferencie `n/d` (dado não coletado) de `n/a` (não aplicável, ex.: 0 incidentes) e, se a razão importar, explique na nota de rodapé. | Datawrapper | lint: T5 |
| C6 | Sinal negativo com hífen-menos simples; percentuais com o símbolo colado ao número (`12,5%`). | Butterick | manual |

## D. Linhas, regras e espaço

| Id | Regra | Fonte | Verificação |
|---|---|---|---|
| D1 | Sem regras verticais. Sem grade. Regras horizontais só sob o header, sobre o total e no fim. | Schwabish G2; Tufte Envisioning cap. 3 | lint: T9 (HTML); manual (md) |
| D2 | Agrupe linhas com espaço em branco ou linha em branco, não com regras nem zebra. | Schwabish G6, G9; Tufte Envisioning cap. 3 | manual |
| D3 | Linha Total, quando existir, é a última, em negrito. | Few cap. 9 | lint: T6 |
| D3a | Nunca agregue colunas de percentil (`p50`, `p90`, `p95`, `p99`) por soma ou média ponderada na linha Total; use `n/a` ou o percentil global medido. | Few cap. 9 | lint: T13 |
| D3b | Somas de colunas aditivas na linha Total devem bater com a soma das linhas precedentes (dentro da tolerância de arredondamento). | Few cap. 9 | lint: T14 |
| D4 | Sem em-dash nem en-dash em célula. Para faixas use "a" (`10 a 20`); para dado não coletado use `n/d`; para não aplicável use `n/a`. Convenção deste projeto para texto assinado. Butterick recomenda en-dash em faixas; esta skill diverge dele de propósito. | convenção do projeto | lint: T7 |
| D5 | Tamanho 11pt conforme perfil ativo (`vizctl tokens --scope table`, `size_table_pt`); padding 6pt vertical, 8pt horizontal no snippet HTML (`references/html-css.md`). | perfil de tokens / snippet | manual |

## E. Destaque e camadas

| Id | Regra | Fonte | Verificação |
|---|---|---|---|
| E1 | Destaque só com as cores de estado do perfil ativo e só quando o valor tem semântica de estado. Nunca cor para "chamar atenção". Em HTML, inclua redundância não cromática (negrito + nota de limiar, ex.: `> 20%`). | Schwabish G8; perfil de tokens | manual |
| E2 | Um único destaque por tabela. Dois destaques competem; três são ruído. | Schwabish G8; Tufte Envisioning cap. 3 | manual |
| E3 | Camadas: dado em primeiro plano, estrutura (regras, fundo de header) em segundo, quase invisível. Se a estrutura aparece antes do dado, remova. | Tufte Envisioning cap. 3 | manual |
| E4 | Sem emoji, ícone decorativo ou seta em célula. Sparkline, mini barra ou fundo graduado (heatmap) são bem-vindos quando a pergunta do leitor é tendência ou ranking dentro da tabela; em markdown isso vira coluna numérica de variação, em HTML vira `<svg>` inline na célula. | Schwabish G10; Few cap. 9; Datawrapper | manual |

## F. Texto ao redor

| Id | Regra | Fonte | Verificação |
|---|---|---|---|
| F1 | Legenda numerada antes da tabela ("Tabela 1. ...") dizendo o que, onde e quando. | Few cap. 9; Wilke cap. 22 | manual |
| F2 | Fonte dos dados e data de corte em nota logo após a tabela. | Datawrapper; Wilke cap. 22 | manual |
| F3 | O texto ao redor cita o achado; a tabela prova. Nunca "veja a tabela abaixo" sem dizer o que ver. | Few cap. 16 | manual |
