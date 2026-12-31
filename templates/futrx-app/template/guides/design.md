# App design

## Choosing a direction

- With no visual preferences, use the starter as it ships. The defaults below describe that look.
- If the user specifies a color, use it for the palette and keep the rest of the design. Pass `--color` when creating an app, or change `color` in `app.json` and run `./app brand`. For an exact brand palette, adjust the source in `tools/colors.mjs` and the shared style tokens.
- If the user asks for a different style, design around their brief. For example, a flat monochrome app can use solid surfaces, simple glyphs, square corners and a different typeface. Adapt the shared components, layout and launcher artwork as needed. Carry the chosen direction through settings, forms, empty states and both themes.
- When adding screens to an existing app, match that app. Keep phone Settings at the top right of main screens and out of the bottom navigation unless the user asks to change its placement.

## Starter defaults

- Use the bundled Figtree variable font. Start with 17 px body type and 1.4 line height, bold 34 px main titles and large, legible figures with quieter units. Use rem so text scales.
- Let soft cyan, blue and coral light fall across a pale blue background (`#e6eefb`) or midnight navy (`#070d20`). Give glass panels a fine inner rim, a soft shadow and a 26 px radius. Keep type readable over the brightest and darkest parts.
- Give each subject a recognizable Lucide symbol and one consistent jewel tone. Use `Badge` or pass `icon` and `tone` to `Card`, `Row` and `Tile`. White strokes, a gentle reflection and a lower shadow give these rounded squares depth. Use 32 px for tiles, 36 px for headings and 40 px for rows. Keep navigation glyphs simple.
- The default primary color is `#2453ea`. Keep pill buttons glossy, give them a subtle pressed state and reserve destructive styling for destructive actions. A signature control can borrow its shape from the task, such as a lens for a camera.
- Use the shared tokens in `frontend/src/core/styles/`. Prefer highlights and shadows for depth. Reserve backdrop blur for the floating dock. Respect reduced motion, reduced transparency and increased contrast.

## Starter layout and interaction

- Give the screen one clear purpose. Make the most useful answer prominent, date older values and put the primary action within thumb reach. Use concrete button labels like “Save recipe”. Give empty screens a first action with `Empty`.
- On phones start with 16 px gutters and vertical gaps, a 12 px gap between tiles, 46 px controls and 80 px icon rows. Use two columns for compact metrics and let a featured result span both. Keep important details visible when text wraps.
- `Screen` places Settings at the top right of main screens on phones. Use the floating dock for three to five primary destinations when useful. Give the active tab a glossy navy pill. Use `./app new-module notes --no-menu` for secondary modules reached from Home. Use `backTo` for detail screens.
- At 44rem and up use the sidebar, with Settings at the bottom. Use `columns` and `tiles` for wide layouts and `<Screen width="text">` for reading. Keep every action accessible without hover.
- Prefill likely values such as today’s date and the last choice. Use `Sheet` for short tasks and a separate screen for longer editing. When something fails, explain the next step.

Check phone and desktop screenshots in both themes. Look for clipped labels, low contrast, awkward gaps, competing primary actions and controls obscured by the dock or safe areas.

## Mobile navigation

- Order the primary screens in `frontend/src/screens/registry.ts` with `nav: true`. The same order drives taps and swipes. Settings stays outside the swipe sequence. A single main screen needs no dock.
- Use `Link`, `LinkButton`, `Row` with `to`, or `go()` for internal navigation. Each tab keeps its scroll position and current view. Tapping the active tab scrolls to the top. Switching tabs shares one browser history entry.
- Give each detail screen a `backTo` path for direct links. A detail slides in from the right. Back or a right swipe starting just inside the left edge returns to the actual previous screen. Leave the outer edge free for system gestures.
- Use the screen’s `path` and `params` to decide what to show. The router can display two screens during a drag. Use `useActiveScreen()` to pause work such as camera capture when a screen is inactive.
- Leave vertical scrolling, pull to refresh, forms, sheets, sliders, canvas and horizontal scrolling to their controls. Add `data-no-swipe` to custom drag targets such as maps or interactive charts. Respect reduced motion.

## Navigation checks

1. Swipe left and right on the page and the dock. The next page follows the finger, the bar stays still and the highlight lands on the correct tab. Stop at the first and last tabs. A short slow drag cancels and a quick flick advances one tab.
2. Scroll, switch tabs and return. Check the original position and any draft. Tap the active tab to return to the top. Try several quick switches.
3. Open a detail from a list and return by swiping right near the left edge. Try the Back button, browser Back and a direct link. Tab changes should never fill the Back history.
4. Check that controls keep their own gestures, vertical scrolling stays vertical and reduced motion skips sliding. Confirm that wide screens retain the sidebar.
