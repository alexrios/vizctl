# Paleta de gráficos (default acessível + perfil custom)

Derivada do perfil de tokens ativo (default neutro: primário `#0072B2`, ou perfil custom em `~/.config/vizctl/tokens.json`) e
congelada só depois de `vizctl validate-palette` passar nos dois modos.
Fonte única (SSOT): `internal/tokens/default_tokens.json` (`vizctl tokens`).
`~/.config/vizctl/theme.json` (e eventual `.mplstyle` opcional no perfil do
usuário/organização) copiam os mesmos hexes.
Mudou um hex: rode o validador, cole o relatório novo aqui.

## Superfícies

| Modo | Superfície | Texto | Texto secundário | Linhas e grade |
|---|---|---|---|---|
| light | `#FFFFFF` | `#1F2937` | `#4B5563` | `#E5E7EB` |
| dark | `#0F172A` | `#F8FAFC` | `#CBD5E1` | `#334155` |

## CATEGORICA (identidade, até 6 séries, ordem fixa)

| Slot | Matiz | Hex |
|---|---|---|
| 1 | azul | `#0072B2` |
| 2 | laranja | `#D55E00` |
| 3 | verde-água | `#009E73` |
| 4 | magenta | `#C026D3` |
| 5 | âmbar | `#A16207` |
| 6 | ciano | `#0284C7` |

Um único conjunto serve aos dois modos: todos os hexes ficam na interseção das
bandas light (L OKLCH 0,43 a 0,77) e dark (0,48 a 0,67). A ordem é o mecanismo
de segurança para daltonismo: atribuir em sequência, nunca ciclar, nunca
reordenar por valor. A 7ª série vira "Outros" ou small multiples. Scatter,
bolhas e mapas usam só os 3 primeiros slots (`--pairs all`).

```
Paleta (light, superfície #FFFFFF, categórica, pares adjacent): 6 cores
  [PASS] Banda de luminosidade      6 dentro de L 0.43..0.77
  [PASS] Croma mínimo               todos >= 0.1
  [PASS] Separação CVD              pior par adjacent #D55E00 x #009E73 dE 11.0 (deutan); alvo >= 8.0, piso 6.0
  [PASS] Piso visão normal          pior par adjacent #D55E00 x #009E73 dE 25.8; piso 15.0
  [PASS] Contraste vs superfície    todos >= 3.0:1
  -> OK
Paleta (dark, superfície #0F172A, categórica, pares adjacent): 6 cores
  [PASS] Banda de luminosidade      6 dentro de L 0.48..0.67
  [PASS] Croma mínimo               todos >= 0.1
  [PASS] Separação CVD              pior par adjacent #D55E00 x #009E73 dE 11.0 (deutan); alvo >= 8.0, piso 6.0
  [PASS] Piso visão normal          pior par adjacent #D55E00 x #009E73 dE 25.8; piso 15.0
  [PASS] Contraste vs superfície    todos >= 3.0:1
  -> OK
```

## SEQUENCIAL (magnitude contínua)

Escala sequencial do perfil neutro (`default_tokens.json`): `#DBEAFE #BFDBFE #93C5FD #60A5FA #3B82F6 #2563EB #1D4ED8`.
Use em heatmap, coroplético e qualquer escala contínua; o extremo claro pode
recuar até a superfície porque significa "perto de zero". Em dark, inverta a
direção (claro = maior) para o valor alto continuar sendo o mais visível.

Quando a rampa vira marcas discretas, recorte os extremos conforme a seção
ORDINAL abaixo e valide com `--ordinal`.

## ORDINAL (categorias ordenadas como marcas discretas)

Funil, faixas, tiers: uma rampa recortada por modo para o extremo mais próximo
da superfície manter >= 2:1.

| Modo | Hexes |
|---|---|
| light | `#60A5FA #3B82F6 #2563EB #1E40AF #172554` |
| dark | `#DBEAFE #93C5FD #60A5FA #3B82F6 #2563EB` |

```
Paleta (light, superfície #FFFFFF, rampa ordinal): 5 cores
  [PASS] L monótona                 degraus em ordem
  [PASS] Delta L adjacente          todos >= 0.06
  [PASS] Contraste do extremo claro #60A5FA a 2.54:1 vs superfície; piso 2.0:1
  [PASS] Matiz único                amplitude de matiz 13 graus; limite 40
  -> OK
Paleta (dark, superfície #0F172A, rampa ordinal): 5 cores
  [PASS] L monótona                 degraus em ordem
  [PASS] Delta L adjacente          todos >= 0.06
  [PASS] Contraste do extremo claro #2563EB a 3.45:1 vs superfície; piso 2.0:1
  [PASS] Matiz único                amplitude de matiz 11 graus; limite 40
  -> OK
```

> **Nota de divergência conhecida:** os valores atualmente embutidos em
> `internal/tokens/default_tokens.json` e `default_theme.json` /
> `default_theme_dark.json` (`["#60A5FA", "#3B82F6", "#2563EB", "#1D4ED8", "#1E40AF"]`
> em light e `["#DBEAFE", "#BFDBFE", "#93C5FD", "#60A5FA", "#3B82F6"]` em dark)
> **divergem** das rampas aprovadas acima e falham em `Delta L adjacente` no
> `vizctl validate-palette --ordinal --format json` (`#2563EB` vs `#1D4ED8`:
> `0.058 < 0.06` em light; `#DBEAFE` vs `#BFDBFE`: `0.05 < 0.06` em dark).

Mais de 5 níveis ordinais: agrupe. A rampa não cresce.

## DIVERGENTE (polaridade)

Polo quente `#D55E00` (slot 2), polo frio `#0072B2` (slot 1), neutro sem matiz.
Meios-termos interpolados em OKLab a 50% entre polo e neutro.

| Modo | Hexes (quente para frio) |
|---|---|
| light | `#D55E00 #EBB194 #E5E7EB #8BB8D9 #0072B2` |
| dark | `#D55E00 #9E5C3E #475569 #3B6E94 #0072B2` |

O neutro é sempre o zero ou a meta; nunca coloque um matiz no meio. Mesmo
número de degraus por braço.

## ESTADO (reservadas, nunca série)

| Papel | Hex | Uso |
|---|---|---|
| sucesso | `#166534` | meta atingida, saudável |
| alerta | `#854D0E` | degradação, atenção |
| erro | `#991B1B` | falha, incidente |

Uma série que significa bom ou ruim (taxa de erro, SLO) veste estado; uma série
que é só "a 4ª" veste CATEGORICA; nunca as duas no mesmo gráfico. Estado sempre
vem com rótulo ou ícone, nunca cor sozinha.

## ENFASE

Uma série no primário `#0072B2`, o resto em `#CBD5E1` (light) ou `#334155`
(dark). Costuma ser a resposta honesta para "deixa esse gráfico mais claro".

## Rodar o validador

```bash
vizctl validate-palette "#0072B2,#D55E00,#009E73,#C026D3,#A16207,#0284C7" --mode light [--format text|json]
vizctl validate-palette "#0072B2,#D55E00,#009E73,#C026D3,#A16207,#0284C7" --mode dark --surface "#0F172A" [--format text|json]
vizctl validate-palette "#60A5FA,#3B82F6,#2563EB,#1E40AF,#172554" --ordinal [--format text|json]
```

Limiares: L (luminosidade OKLCH) 0,43 a 0,77 light e 0,48 a 0,67 dark; croma
>= 0,10; dE (distância de cor delta E) adjacente sob protanopia e deuteranopia
(Machado 2009) >= 8, entre 6 e 8 é WARN e exige rótulo direto; dE visão normal
>= 15; contraste >= 3:1 (WARN abaixo, exige rótulo). `--ordinal`: L monótona,
delta L >= 0,06, extremo claro >= 2:1, matiz único. `--tritan` adiciona
simulação de tritanopia.
