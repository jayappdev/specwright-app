# Typefaces bundled into presentations

The `presentation` tool writes these typefaces into every deck whose style
names them (`deckFaces` in ../deckstyle.go), so a deck looks the same on a
computer that has neither the fonts nor a network.

Files (variable weight, Latin, woff2), both under the SIL Open Font
License 1.1, taken from the Fontsource packages on npm:

- `inter-latin-wght-normal.woff2`: Inter, from `@fontsource-variable/inter`
  5.3.2; licence in `inter-LICENSE.txt`
- `space-grotesk-latin-wght-normal.woff2`: Space Grotesk, from
  `@fontsource-variable/space-grotesk` 5.3.1; licence in
  `space-grotesk-LICENSE.txt`

Latin only: text in other scripts falls back to the computer's own fonts.
A file that is missing is simply not bundled: the deck falls back to the
computer's own fonts (or Google Fonts with `web_fonts`).
