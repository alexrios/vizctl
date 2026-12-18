# Paleta de gráficos (default acessível + perfil custom)

Derivada do perfil de tokens ativo (default neutro: primário `#0072B2`, ou perfil custom em `~/.config/vizctl/tokens.json`) e
congelada só depois de `vizctl validate-palette` passar nos dois modos.
Fonte única (SSOT): `~/dev/vizctl/internal/tokens/tokens.go` (`vizctl tokens`).
`~/.config/vizctl/theme.json` e `custom .mplstyle` copiam os mesmos hexes.
Mudou um hex: rode o validador, cole o relatório novo aqui.

## Superfícies

| Modo | Superfície | Texto | Texto secundário | Linhas e grade |
|---|---|---|---|---|
| light | `#FFFFFF` | `#1F2233` | `#4A5169` | `#E0E4F0` |
| dark | `#1A1A3B` (dark surface, derivada; o DS não publica tokens dark) | `#F5F5FF` | `#C1C1FB` | `#3E3E99` |

## CATEGORICA (identidade, até 6 séries, ordem fixa)

| Slot | Matiz | Hex | Contraste light | Contraste dark |
|---|---|---|---|---|
| 1 | primary | `#6161FF` | 4,50 | 3,72 |
| 2 | laranja | `#EA580C` | 3,56 | 4,70 |
| 3 | teal | `#0D9488` | 3,74 | 4,47 |
| 4 | magenta | `#C026D3` | 4,71 | 3,55 |
| 5 | âmbar | `#A16207` | 4,92 | 3,40 |
| 6 | lima | `#65A30D` | 3,09 | 5,42 |

Um único conjunto serve aos dois modos: todos os hexes têm L OKLCH entre
0,55 e 0,67, dentro da interseção das bandas light (0,43 a 0,77) e dark (0,48 a
0,67). A ordem é o mecanismo de segurança para daltonismo: atribuir em
sequência, nunca ciclar, nunca reordenar por valor. A 7ª série vira "Outros" ou
small multiples. Sementes do plano mantidas nos slots 1 a 3; `#FBBF24` e
`#F59E0B` (CHART antigo de slide exporter) caíram por L 0,84 e 0,77 e contraste
1,7 e 2,2 no branco; `#164E63` caiu por croma 0,07 e contraste 1,8 no escuro.

Seleção: 11 candidatos de matizes distintos, todas as permutações de 5 e 6
slots com `#6161FF` fixo no slot 1, filtradas pelo validador em light e dark;
4.164 ordens de 6 passam; esta foi escolhida por manter as sementes e pelo
melhor pior-par (CVD 9,0). Scatter, bolhas e mapas usam só os 3 primeiros slots
(`--pairs all`).

```
Paleta (light, superfície #FFFFFF, categórica, pares adjacent): 6 cores
  [PASS] Banda de luminosidade      6 dentro de L 0.43..0.77
  [PASS] Croma mínimo               todos >= 0.1
  [PASS] Separação CVD              pior par adjacent #A16207 x #65A30D dE 9.0 (deutan); alvo >= 8.0, piso 6.0
  [PASS] Piso visão normal          pior par adjacent #A16207 x #65A30D dE 19.1; piso 15.0
  [PASS] Contraste vs superfície    todos >= 3.0:1
  -> OK
Paleta (dark, superfície #1A1A3B, categórica, pares adjacent): 6 cores
  [PASS] Banda de luminosidade      6 dentro de L 0.48..0.67
  [PASS] Croma mínimo               todos >= 0.1
  [PASS] Separação CVD              pior par adjacent #A16207 x #65A30D dE 9.0 (deutan); alvo >= 8.0, piso 6.0
  [PASS] Piso visão normal          pior par adjacent #A16207 x #65A30D dE 19.1; piso 15.0
  [PASS] Contraste vs superfície    todos >= 3.0:1
  -> OK
```

## SEQUENCIAL (magnitude contínua)

escala sequencial do perfil: `#DCDCFD #C1C1FB #9191FA #6161FF #4949E6 #3E3E99 #2E2E80`.
Use em heatmap, coroplético e qualquer escala contínua; o extremo claro pode
recuar até a superfície porque significa "perto de zero". Em dark, inverta a
direção (claro = maior) para o valor alto continuar sendo o mais visível.

A rampa completa falha o teste `--ordinal` só no contraste do extremo claro
(`#DCDCFD` 1,34:1 no branco). Isso é esperado para escala contínua e não foi
"corrigido": o ajuste mínimo foi recortar a rampa quando ela vira marcas
discretas, abaixo.

## ORDINAL (categorias ordenadas como marcas discretas)

Funil, faixas, tiers: uma rampa recortada por modo para o extremo mais próximo
da superfície manter >= 2:1.

| Modo | Degraus ordinais | Hexes |
|---|---|---|
| light | 400 a 800 | `#9191FA #6161FF #4949E6 #3E3E99 #2E2E80` |
| dark | 200 a 600 | `#DCDCFD #C1C1FB #9191FA #6161FF #4949E6` |

```
Paleta (light, superfície #FFFFFF, rampa ordinal): 5 cores
  [PASS] L monótona                 degraus em ordem
  [PASS] Delta L adjacente          todos >= 0.06
  [PASS] Contraste do extremo claro #9191FA a 2.75:1 vs superfície; piso 2.0:1
  [PASS] Matiz único                amplitude de matiz 7 graus; limite 40
  -> OK
Paleta (dark, superfície #1A1A3B, rampa ordinal): 5 cores
  [PASS] L monótona                 degraus em ordem
  [PASS] Delta L adjacente          todos >= 0.06
  [PASS] Contraste do extremo claro #4949E6 a 2.69:1 vs superfície; piso 2.0:1
  [PASS] Matiz único                amplitude de matiz 11 graus; limite 40
  -> OK
```

Mais de 5 níveis ordinais: agrupe. A rampa não cresce.

## DIVERGENTE (polaridade)

Polo quente `#EA580C` (slot 2, já validado contra `#6161FF`), polo frio
`#6161FF`, neutro sem matiz. Meios-termos interpolados em OKLab a 50% entre
polo e neutro.

| Modo | Hexes (quente para frio) |
|---|---|
| light | `#EA580C #ECA48E #E0E4F0 #9AA7FC #6161FF` |
| dark | `#EA580C #9B5C51 #4A5169 #535DB2 #6161FF` |

O neutro é sempre o zero ou a meta; nunca coloque um matiz no meio. Mesmo
número de degraus por braço.

## ESTADO (reservadas, nunca série)

| Papel | Hex | Uso |
|---|---|---|
| sucesso | `#197B42` | meta atingida, saudável |
| alerta | `#754E13` | degradação, atenção |
| erro | `#B6363A` | falha, incidente |

Só os `_FG` do DS têm croma e contraste para virar marca. Uma série que
significa bom ou ruim (taxa de erro, SLO) veste estado; uma série que é só "a
4ª" veste CATEGORICA; nunca as duas no mesmo gráfico. Estado sempre vem com
rótulo ou ícone, nunca cor sozinha.

## ENFASE

Uma série no primário `#6161FF`, o resto em `#C1C1FB` (light) ou `#3E3E99`
(dark). Costuma ser a resposta honesta para "deixa esse gráfico mais claro".

## Rodar o validador

```bash
vizctl validate-palette "#6161FF,#EA580C,#0D9488,#C026D3,#A16207,#65A30D" --mode light
vizctl validate-palette "#6161FF,#EA580C,#0D9488,#C026D3,#A16207,#65A30D" --mode dark --surface "#1A1A3B"
vizctl validate-palette "#9191FA,#6161FF,#4949E6,#3E3E99,#2E2E80" --ordinal
```

Limiares: L 0,43 a 0,77 light e 0,48 a 0,67 dark; croma >= 0,10; dE adjacente
sob protan e deutan (Machado 2009) >= 8, entre 6 e 8 é WARN e exige rótulo
direto; dE visão normal >= 15; contraste >= 3:1 (WARN abaixo, exige rótulo).
`--ordinal`: L monótona, delta L >= 0,06, extremo claro >= 2:1, matiz único.
