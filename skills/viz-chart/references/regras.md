# Regras R1 a R25

Cada regra cita a fonte e diz se o `vizctl lint-chart` confere (`lint: Lx`)
ou se é julgamento (`manual`). Falha de lint bloqueia o render; regra manual
entra na leitura do PNG antes de entregar.

Limiares numéricos marcados como `heurística` são escolha desta skill, não
número dos autores.

## Integridade

- R1. Barras e áreas partem do zero; o comprimento é a codificação e um eixo
  recortado mente. [Tufte VDQI cap. 2; Wilke cap. 17] lint: L3
- R2. Um único eixo y. Duas medidas de escala diferente viram dois gráficos ou
  índice comum. [Few cap. 12; Wilke cap. 21] lint: L2
- R3. Sem 3D, sombra, gradiente ou perspectiva: distorcem comprimento e área.
  [Tufte VDQI cap. 5; Few cap. 14; Wilke cap. 26] manual
- R4. Fator de mentira igual a 1: a variação visual é proporcional à variação
  nos dados. Áreas e bolhas codificam por área, não por raio. [Tufte VDQI
  cap. 2; Wilke cap. 17] manual
- R5. Eixo de tempo linear e contínuo, sem pular períodos vazios. Dê folga
  no domínio X para que ticks e pontos das extremidades não fiquem cortados ou
  apertados. [Wilke cap. 13] manual
- R6. Fonte e data dos dados no `subtitle`. [Wilke cap. 22; Few cap. 12] manual

## Data-ink

- R7. Sem grade vertical; grade horizontal só se o leitor precisa ler valores,
  em `#E5E7EB` tracejado (`default_theme.json`). Evite grade horizontal redundante atrás de barras
  horizontais com rótulos diretos. O tema já faz isso; não reative `axisX.grid`.
  [Tufte VDQI cap. 4; Few cap. 11; Wilke cap. 23] manual
- R8. Sem moldura nem borda em volta do gráfico (`view.stroke: "transparent"` no tema).
  [Tufte VDQI cap. 4; Wilke cap. 23] manual
- R9. Sem rótulo de valor em toda marca; rótulo direto só no ponto que sustenta
  o título. [Knaflic cap. 3 e 4; Wilke cap. 20] manual
- R10. Legenda só com 2 ou mais séries; com 1 série o título nomeia. Prefira
  rótulo direto no fim da linha ou dentro da fatia (nunca dependa só de cor +
  legenda externa em séries múltiplas ou `arc`). [Wilke cap. 20; Knaflic cap. 3]
  lint: L7, L12 (aviso)
- R11. Rótulos de eixo em `#4B5563` e ticks em `#CBD5E1` (`default_theme.json`); nada de eixo mais escuro que o
  dado. [Tufte VDQI cap. 4; Few cap. 11] manual

## Codificação

- R12. Eficácia dos canais: posição em eixo comum > comprimento > ângulo > área
  > cor. Use o canal mais eficaz que a forma permitir. [Munzner cap. 5;
  Bertin] manual
- R13. Cor nominal até 6 valores, sempre da CATEGORICA em ordem fixa. Sem
  `scale.scheme` fora do tema. O limite de 6 é heurística desta skill, alinhada
  ao "poucas categorias" dos autores. [Munzner cap. 10; Wilke cap. 19] lint: L4
- R14. Cor quantitativa usa a rampa do tema, um matiz, claro para escuro. Sem
  arco-íris. [Wilke cap. 4 e 19; Munzner cap. 10] lint: L8
- R15. Divergente só com zero ou meta significativa, neutro sem matiz no
  centro. [Wilke cap. 4; Munzner cap. 10] manual
- R16. Cores de estado (`#166534`, `#854D0E`, `#991B1B`) só para significado de
  estado, com rótulo; nunca como série. [Wilke cap. 19; convenção perfil de tokens]
  manual
- R17. Pizza ou donut só com até 3 fatias e diferença visível; senão barras.
  O limite de 3 é heurística. [Few cap. 14; Wilke cap. 10] lint: L6
- R18. Ênfase por contraste: uma série no primário, o resto em `ENFASE`. Não
  destaque duas coisas. [Knaflic cap. 4] manual
- R19. Identidade nunca só por cor: rótulo direto, forma ou textura acompanham
  em linhas multi-série, `arc`/pizza ou quando há 4 ou mais séries. [Wilke cap. 20;
  Munzner cap. 10] lint: L12 (aviso)

## Texto

- R20. Título declarativo: afirma o achado em uma frase, com verbo. Nunca o nome
  do campo nem "X por Y". Em *scatter*, títulos que afirmam tendência ou
  correlação pedem linha de regressão e outliers rotulados. [Knaflic cap. 1 e 7;
  Wilke cap. 29] lint: L1, L11 (aviso)
- R21. Unidade no título do eixo quantitativo usando tokens reconhecidos pelo
  `speclint` (`ms`, `s`, `min`, `h`, `dia`, `dias`, `meses`, `un`), substrings
  (`%`, `R$`, `(`, `/`) ou `format` aplicado; para `mil`, escreva entre
  parênteses `(mil)`. Toda unidade monetária prometida no `subtitle` (ex.: `R$ mi`)
  deve aparecer nos valores ou eixos renderizados. [Few cap. 12; Wilke cap. 22]
  lint: L5, L10 (aviso)
- R22. Números em pt-BR: vírgula decimal, ponto de milhar, `R$` antes do valor,
  meses abreviados em minúsculas. O render injeta o locale. [Few cap. 9;
  convenção do projeto] manual
- R23. Rótulos horizontais; eixo x com rótulos longos vira gráfico horizontal.
  Mantenha `labelAngle: 0` explícito quando necessário (`default_theme.json` não define `labelAngle`). [Few cap. 12; Wilke cap. 24] manual

## Composição e gramática

- R24. Small multiples partilham escala e ordem; um painel por categoria, mesma
  forma. [Tufte VDQI cap. 8; Tufte Envisioning cap. 4; Wilke cap. 21] manual
- R25. Uma spec segue a gramática: dados, transformação, escala, marca,
  codificação e guias, nessa ordem de decisão. Cor não entra na marca quando o
  `config` do tema já a fornece pela escala. Exceção: estado e ênfase, que são
  semânticos. [Wilkinson cap. 2; Munzner cap. 5] lint: L4 (aviso para `range`
  inline)

## Divergências deliberadas do cânone

- O tema embutido (`default_theme.json`) usa ponta arredondada de 3 px nas barras
  (`"cornerRadiusEnd": 3`). Pontos sobre linhas não vêm ligados por padrão
  (`line` define apenas `color` e `strokeWidth: 2.2`; ative `"point": true` na
  spec quando precisar). Tufte trataria como tinta não-dado [VDQI cap. 4]; Wilke
  tolera marcas que ajudam a ler pontos discretos [cap. 13]. Escolha estética do
  perfil de tokens, não regra dos autores.
- Sem em-dash nem en-dash em título, subtítulo ou rótulo. Convenção deste
  projeto para todo texto assinado, não regra tipográfica dos autores.

## Mapa lint para regra

| Lint | Regra | Severidade |
|---|---|---|
| L1 | R20 | falha |
| L2 | R2 | falha |
| L3 | R1 | falha |
| L4 | R13, R25 | falha (scheme, > 6 valores), aviso (range inline) |
| L5 | R21 | aviso |
| L6 | R17 | falha |
| L7 | R10 | aviso |
| L8 | R14 | falha |
| L9 | `data.url` relativo | aviso (o render embute o arquivo) |
| L10 | R21 | aviso (unidade monetária no `subtitle` ausente nos eixos/formatos/`text`) |
| L11 | R20 | aviso (*scatter* com título de tendência/correlação sem regressão ou outliers rotulados) |
| L12 | R10, R19 | aviso (linha multi-série nominal ou `arc` sem camada `text` de rótulos diretos) |
