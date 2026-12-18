# Escolher a forma

Decida a forma antes da cor. A tarefa do leitor escolhe o gráfico, e às vezes a
resposta certa não é gráfico. Cruzamento de FT Visual Vocabulary, Munzner
(cap. 5 e 7) e Few (cap. 3, 6 e 11).

## Não é gráfico

| Os dados são... | Use | Em vez de |
|---|---|---|
| Um valor atual, talvez com variação | Número em destaque com delta e, se houver série, sparkline | Barra única |
| Até 3 números | Frase ou bullets | Gráfico de barras com 3 barras |
| Mais de 7 categorias que o leitor precisa ler com precisão | Tabela (skill viz-table) | Mais cores |
| Valores exatos para consulta, não comparação | Tabela (viz-table) | Barras com rótulo em cada uma |
| Uma razão contra um limite | Barra de progresso ou bullet graph | Pizza de 2 fatias |

## Tarefa para forma

| Tarefa do leitor | Forma padrão | Alternativa | Anti-forma | Cor |
|---|---|---|---|---|
| Comparar magnitude entre categorias | Barras horizontais, ordenadas por valor | Lollipop se > 12 categorias | Pizza, barras 3D, eixo sem zero | 1 matiz (slot 1) |
| Ver ranking | Barras horizontais ordenadas | Dumbbell para antes e depois | Pizza | 1 matiz, ênfase no item de interesse |
| Tendência no tempo (1 série) | Linha | Área se o volume acumulado importa; barras se poucos períodos discretos | Linha suavizada, eixo y sem zero em área | 1 matiz |
| Tendência no tempo (2 a 6 séries) | Linhas com rótulo direto no fim | Small multiples se cruzam muito | Eixo y duplo, legenda longe do dado | CATEGORICA em ordem |
| Mudança entre dois períodos por item | Dumbbell ou slope chart | Barras agrupadas se poucos itens | Barras agrupadas com muitos itens | 2 tons de 1 matiz |
| Parte de um todo, 1 momento | Barra empilhada única ou barras simples ordenadas | Pizza só com até 3 fatias e diferença grande | Donut com 8 fatias, pizza explodida | CATEGORICA |
| Parte de um todo, ao longo do tempo | Área empilhada 100% ou barras empilhadas | Linhas de percentual se as partes importam mais que o total | Pizzas lado a lado | CATEGORICA |
| Distribuição de 1 variável | Histograma | Densidade se contínua e muitos pontos; boxplot para resumo | Barras de média sem dispersão | 1 matiz |
| Distribuição entre grupos | Boxplot ou violino por grupo | Strip plot se poucos pontos; ridgeline se muitos grupos | Barras de média com erro escondido | 1 matiz ou CATEGORICA |
| Correlação entre 2 variáveis | Scatter | Scatter com facetas por grupo; linha de tendência se pedida | Linha ligando pontos não ordenados | 1 matiz; até 3 grupos com `--pairs all` |
| Desvio de uma referência ou meta | Barras divergentes a partir do zero | Linha com referência marcada por `rule` | Duas barras (real e meta) por item | DIVERGENTE |
| Escala ordenada (Likert, sentimento) | Barra empilhada divergente centrada no neutro | Barras simples por nível | Pizza | DIVERGENTE |
| Magnitude em grade (dia x hora, serviço x métrica) | Heatmap | Tabela com fundo colorido se precisa ler valores | Barras 3D, bolhas em grade | SEQUENCIAL |
| Fluxo entre estados ou etapas | Barras de funil (horizontais, ordenadas) | Sankey só se o desvio entre caminhos é o ponto | Funil trapezoidal, pirâmide | ORDINAL |
| Espaço geográfico | Coroplético por região | Bolhas proporcionais se o valor é absoluto | Mapa de calor sem normalizar por população | SEQUENCIAL |
| Uma série importa, o resto é contexto | Ênfase: 1 matiz e o resto em `ENFASE` | Small multiples com a série destacada em cada painel | 6 linhas coloridas iguais | 1 matiz + cinza |
| Muitas séries (> 6) | Small multiples com mesma escala | Agrupar cauda em "Outros" | Gerar mais matizes | 1 matiz por painel |

## Regras que sustentam a tabela

- Posição em eixo comum é o canal mais preciso; comprimento vem depois; ângulo,
  área e cor ficam por último [Munzner cap. 5; Bertin]. Por isso barra vence
  pizza e scatter vence bolha.
- Ordene categorias nominais por valor, nunca por ordem alfabética, salvo se o
  leitor vai procurar pelo nome [Few cap. 11].
- Horizontal quando os rótulos são longos ou há mais de 6 categorias; vertical
  quando o eixo é tempo [Few cap. 6; Wilke cap. 13].
- Barras e áreas codificam por comprimento e precisam partir do zero; linhas e
  pontos codificam por posição e podem ter eixo recortado se a variação é o
  ponto, dizendo isso no título [Tufte VDQI cap. 2; Wilke cap. 17].
- Duas medidas com escalas diferentes: dois gráficos alinhados ou indexar a uma
  base comum. Nunca eixo y duplo [Few cap. 12; Wilke cap. 21].
- Sequencial é o padrão seguro para magnitude; categórica só quando as séries
  são o assunto; divergente só quando existe um zero ou meta com significado
  [Wilke cap. 4; Munzner cap. 10].
- Mais de 6 séries: agrupe, facete ou troque de forma. Nunca gere um 7º matiz.
