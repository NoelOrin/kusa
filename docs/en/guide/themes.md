# Themes & Appearance

The default theme is **Kusa**: a pure white background, warm ink text, wakakusa green (`#4a7436`) as the primary color,
a grass-seal wordmark, wakakusa green dot-matrix paper texture, rounded white cards and primary/ink blocks,
with no gradients. Headings and body text use embedded Noto Sans SC (a subsetted variable font, SIL OFL 1.1), and the main window background is always white.

## Built-in palettes

Settings → Launcher → Personalization lets you switch between 9 Japanese-inspired palettes:
Kusa (default), Shu, Ai, Matcha, Yamabuki, Fuji, Sakura, Sumi and Tokiwa; each is a complete set of 40 tokens with primary colors drawn from traditional Japanese colors.

The persistent light/dark toggle in the lower-left corner switches between light and dark and remembers your choice.
Dark mode is not a separate theme: its tokens are derived on the fly from the current theme (the background takes the hue of the primary color, while text and primary colors are brightened for readability on dark surfaces).

<div class="shot-grid">
  <img src="/screenshots/appearance.png" alt="Personalization settings">
  <img src="/screenshots/launch-dark.png" alt="Launch page (dark)">
</div>

## Custom themes

Themes are data: placing `themes/*.json` in the data directory enables a custom theme, supporting a brand color (which derives the entire Primary family),
overriding any color token by name, light/dark mode, a background image, opacity and frosted-glass materials.
The custom theme editor under Settings → Launcher → Personalization adjusts these fields directly: saving writes
`themes/<name>.json` and the configuration and applies the theme immediately. You can also restore the default theme or delete custom themes;
the 9 built-in palettes and the neutral theme cannot be overwritten or deleted.

For the full field reference, see the [theme file documentation](https://github.com/NoelOrin/kusa/blob/main/examples/themes/README.md).
