# Bibliography

Works that back the rules and what each one contributed to this skill. Short
citations in `regras.md` and `forma.md` point here.

| Short citation | Work | Contribution |
|---|---|---|
| [Tufte VDQI] | Edward Tufte, *The Visual Display of Quantitative Information*, 2nd ed., 2001 | Graphical integrity and lie factor (ch. 2); data-ink and redesign (ch. 4); chartjunk (ch. 5); data density and small multiples (ch. 8) |
| [Wilkinson] | Leland Wilkinson, *The Grammar of Graphics*, 2nd ed., 2005 | Chart as data + mark + scale + guide (ch. 2); foundation of the Vega-Lite model and rule R25 |
| [Munzner] | Tamara Munzner, *Visualization Analysis and Design*, 2014 | Task "what and why" (ch. 2 and 3); channel effectiveness ranking (ch. 5); table arrangement (ch. 7); color and non-spatial channels (ch. 10) |
| [Wilke] | Claus Wilke, *Fundamentals of Data Visualization*, 2019 | Color scales and their three uses (ch. 4); sorting quantities (ch. 6); pie vs bars (ch. 10); time (ch. 13); proportional ink and truncated axes (ch. 17); color pitfalls (ch. 19); redundant coding and direct labeling (ch. 20); multi-panel figures and shared scales (ch. 21); titles, captions, and sources (ch. 22); data and context, gridlines, and frames (ch. 23); axis labels (ch. 24); 3D (ch. 26); telling a story (ch. 29). Table of contents verified at clauswilke.com/dataviz |
| [Tufte Envisioning] | Edward Tufte, *Envisioning Information*, 1990 | Small multiples (ch. 4); layering and separation (ch. 3) |
| [Few] | Stephen Few, *Show Me the Numbers*, 2nd ed., 2012 | Table vs graph (ch. 3); fundamental graph variations (ch. 6); table design and number formatting (ch. 9); general graph design (ch. 11); components: axes, scales, gridlines, labels (ch. 12); graphs to avoid, pie and 3D (ch. 14). 2nd ed. table of contents verified |
| [Knaflic] | Cole Nussbaumer Knaflic, *Storytelling with Data*, 2015 | Core idea in one sentence (ch. 1); eliminating clutter (ch. 3); preattentive attributes and focus (ch. 4); narrative and title as message (ch. 7) |
| [Bertin] | Jacques Bertin, *Sémiologie graphique*, 1967 (trans. *Semiology of Graphics*, 2011) | Visual variables and their perceptual ordering; foundation of the channel ranking |
| [FT Visual Vocabulary] | Financial Times, *Visual Vocabulary*, 2016 (ft.com/vocabulary) | Task-to-form matrix (deviation, correlation, ranking, distribution, change over time, magnitude, part-to-whole, spatial, flow) |
| [Machado 2009] | Machado, Oliveira, and Fernandes, "A Physiologically-based Model for Simulation of Color Vision Deficiency", IEEE TVCG 2009 | Protan, deutan, and tritan simulation matrices used by `vizctl validate-palette` |
| [OKLab] | Björn Ottosson, "A perceptual color space for image processing", 2020 | Validator color space: L, chroma, and dE |
| [WCAG 2.1] | W3C, *Web Content Accessibility Guidelines 2.1*, criterion 1.4.11 | Minimum 3:1 contrast for graphical components against the surface |

The validation method and form-selection heuristics are implemented in
`vizctl validate-palette` (fixed hue order, six palette checks, and
`--pairs all` mode for non-adjacent pairs), with thresholds documented in
`paleta.md` and the active profile tokens.
