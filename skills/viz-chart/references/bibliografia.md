# Bibliografia

Obras que sustentam as regras e o que cada uma contribuiu para esta skill. As
citações curtas em `regras.md` e `forma.md` apontam para cá.

| Citação curta | Obra | Contribuição |
|---|---|---|
| [Tufte VDQI] | Edward Tufte, *The Visual Display of Quantitative Information*, 2ª ed., 2001 | Integridade gráfica e fator de mentira (cap. 2); data-ink e redesenho (cap. 4); chartjunk (cap. 5); densidade de dados e small multiples (cap. 8) |
| [Wilkinson] | Leland Wilkinson, *The Grammar of Graphics*, 2ª ed., 2005 | Gráfico como dados + marca + escala + guia (cap. 2); base do modelo Vega-Lite e da regra R25 |
| [Munzner] | Tamara Munzner, *Visualization Analysis and Design*, 2014 | Tarefa "o quê e por quê" (cap. 2 e 3); ranking de eficácia dos canais (cap. 5); arranjo de tabelas (cap. 7); cor e canais não-espaciais (cap. 10) |
| [Wilke] | Claus Wilke, *Fundamentals of Data Visualization*, 2019 | Escalas de cor e seus três usos (cap. 4); ordenação de quantidades (cap. 6); pizza vs barras (cap. 10); tempo (cap. 13); tinta proporcional e eixos recortados (cap. 17); armadilhas de cor (cap. 19); codificação redundante e rótulo direto (cap. 20); multipainéis e escalas compartilhadas (cap. 21); títulos, legendas e fonte (cap. 22); dado e contexto, grade e moldura (cap. 23); rótulos de eixo (cap. 24); 3D (cap. 26); contar uma história (cap. 29). Sumário conferido em clauswilke.com/dataviz |
| [Tufte Envisioning] | Edward Tufte, *Envisioning Information*, 1990 | Small multiples (cap. 4); camadas e separação (cap. 3) |
| [Few] | Stephen Few, *Show Me the Numbers*, 2ª ed., 2012 | Tabela vs gráfico (cap. 3); variações fundamentais de gráficos (cap. 6); desenho de tabela e formatação de números (cap. 9); desenho geral de gráficos (cap. 11); componentes: eixos, escalas, grade, rótulos (cap. 12); gráficos a evitar, pizza e 3D (cap. 14). Sumário da 2ª ed. conferido |
| [Knaflic] | Cole Nussbaumer Knaflic, *Storytelling with Data*, 2015 | Ideia central em uma frase (cap. 1); eliminar ruído (cap. 3); atenção pré-atentiva e destaque (cap. 4); narrativa e título como mensagem (cap. 7) |
| [Bertin] | Jacques Bertin, *Sémiologie graphique*, 1967 (trad. *Semiology of Graphics*, 2011) | Variáveis visuais e sua ordem de percepção; base do ranking de canais |
| [FT Visual Vocabulary] | Financial Times, *Visual Vocabulary*, 2016 (ft.com/vocabulary) | Tabela tarefa para forma (desvio, correlação, ranking, distribuição, mudança no tempo, magnitude, parte do todo, espaço, fluxo) |
| [Machado 2009] | Machado, Oliveira e Fernandes, "A Physiologically-based Model for Simulation of Color Vision Deficiency", IEEE TVCG 2009 | Matrizes de simulação protan, deutan e tritan do `vizctl validate-palette` |
| [OKLab] | Björn Ottosson, "A perceptual color space for image processing", 2020 | Espaço de cor do validador: L, croma e dE |
| [WCAG 2.1] | W3C, *Web Content Accessibility Guidelines 2.1*, critério 1.4.11 | Contraste mínimo 3:1 de componentes gráficos contra a superfície |

Método de validação e heurística de escolha de forma implementados em
`vizctl validate-palette` (ordem fixa de matizes, seis verificações de
paleta e modo `--pairs all` para pares não adjacentes), com os limiares
documentados em `paleta.md` e os tokens do perfil ativo.
