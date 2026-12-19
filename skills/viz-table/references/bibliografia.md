# Bibliografia

Forma curta usada em `regras.md` e nas mensagens do lint, seguida da obra e do que
ela contribuiu para esta skill.

| Forma curta | Obra | O que contribuiu |
|---|---|---|
| Schwabish G1 a G10 | Jonathan Schwabish, "Ten Guidelines for Better Tables", Journal of Benefit-Cost Analysis, 2020. Retomado em "Better Data Visualizations", Columbia University Press, 2021, cap. 11. | Espinha dorsal das regras B, C e D: header separado do corpo (G1), divisores sutis em vez de grade (G2), números à direita (G3), texto à esquerda (G4), precisão adequada (G5), espaço entre linhas e colunas (G6), unidade sem repetição (G7), destaque de outliers (G8), agrupamento e espaço branco (G9), visualização quando ajuda (G10). |
| Few cap. 3, 4, 9, 16 | Stephen Few, "Show Me the Numbers", 2ª ed., Analytics Press, 2012. Sumário conferido: cap. 8 é "General design for communication"; o desenho de tabela é o cap. 9. | Cap. 3, "Differing roles of tables and graphs", decide tabela versus gráfico. Cap. 4, "Fundamental variations of tables", cobre variações estruturais. Cap. 9, "Table design", dá a precisão consistente, a linha de total, a legenda, o alinhamento e os limites de linhas e colunas. Cap. 16, "Telling compelling stories with numbers", sustenta a regra de que o texto cita o achado e a tabela prova. |
| Bringhurst 3.2 | Robert Bringhurst, "The Elements of Typographic Style", 4ª ed., Hartley and Marks, 2012, seção 3.2 "Numerals, Capitals & Small Caps" (cap. 3 "Harmony and Counterpoint"; sumário conferido). | Algarismos tabulares para colunas de números e alinhamento do header ao conteúdo. |
| Butterick | Matthew Butterick, "Practical Typography", 2ª ed., online, seções "Tables", "Hyphens and dashes", "Alternate figures". | `tabular-nums`, hífen-menos para negativos, padding e tamanho de fonte legível. Atenção: Butterick recomenda en-dash em faixas numéricas; a proibição de en-dash nesta skill (D4, T7) é convenção deste projeto, não regra dele. |
| Wilke cap. 22 | Claus Wilke, "Fundamentals of Data Visualization", O'Reilly, 2019, cap. 22 "Titles, captions, and tables". | Legenda numerada antes, fonte depois, tabela como figura com título próprio. |
| Tufte Envisioning cap. 3 | Edward Tufte, "Envisioning Information", Graphics Press, 1990, cap. 3 "Layering and Separation". | Camadas: dado à frente, estrutura atrás; grade e regras verticais como ruído (o "1 + 1 = 3"); agrupar por espaço, não por linhas. |
| Datawrapper | Datawrapper Academy, "How to create better tables" e "Number formats", blog e docs, 2019 em diante. | Célula vazia explícita (`n/d`), locale de número, nota de fonte, quando dividir tabelas longas. |
| Token Profile | Perfil JSON externo opcional (`$XDG_CONFIG_HOME/vizctl/tokens.json` ou `~/.config/vizctl/tokens.json`) ou `default_tokens.json` neutro embutido no `vizctl`. | Cores de header, borda, texto, estados e superfície escura (`table_dark`). |
