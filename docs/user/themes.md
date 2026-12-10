# Themes

NaviDock's look has two layers:

1. **The theme**: the colour scheme (light, dark or automatic), the colours of each scheme and the style (the shape of cards, buttons and corners, the spacing, the font and the background). You change it in a dialog, and you can share it as a small JSON file that anyone imports from a web address.
2. **Custom CSS**: your own stylesheet for everything the theme does not cover (sizes, spacing, fonts, backgrounds).

Both are saved in the dashboard, so they travel with [export and import](dashboards.md#import-and-export).

## Changing the theme
**Settings** → **Appearance** (the **Settings** link in the header) shows the theme editor; the page repaints as you change a colour:

- **Colour scheme**: **Automatic (follow the system)** uses the light or dark colours to match each visitor's device; **Light** or **Dark** always uses one of them.
- **Style**: one list per [style option](#style): corners, cards, buttons, spacing, font and background.
- **Light colours** and **Dark colours**: one colour picker per [colour](#colours). **Default** puts one colour back to NaviDock's own.
- **Import from a web address** loads a published theme file (see [Importing a theme](#importing-a-theme)).

**Save** keeps the changes; **Cancel** throws them away.

![The Appearance page: import from a web address, colour scheme, the six style options, and the light and dark colours](../images/theme-editor.png)

## Ready-made themes
NaviDock's repository has ten themes ready to import, in its [`themes/`](https://github.com/juanfranem/navidock/tree/main/themes) folder. To use one, follow [Importing a theme](#importing-a-theme) with this address, putting the theme's file name at the end:

```text
https://raw.githubusercontent.com/juanfranem/navidock/main/themes/amethyst.json
```

Each theme has its own [style](#style) and always uses one scheme, light or dark, whatever the visitor's device prefers, with every [colour](#colours) of it set. In all of them the text, secondary text, accent and error colours keep the WCAG AA contrast level on the page and on cards. They are also a good starting point for [your own theme](#creating-a-theme).

| Theme | Scheme | File | Colours | Style |
|---|---|---|---|---|
| [Amethyst](#amethyst) | dark | `themes/amethyst.json` | deep purple with a lilac accent | very round raised cards on a gradient |
| [Arctic](#arctic) | dark | `themes/arctic.json` | cool blue-grey with an ice-blue accent | outlined cards, soft buttons, roomy spacing |
| [Deep Sea](#deep-sea) | dark | `themes/deep-sea.json` | navy with a turquoise accent | very round flat cards, outlined buttons, gradient |
| [Ember](#ember) | dark | `themes/ember.json` | warm brown with an orange accent | raised cards and a serif font |
| [Forest](#forest) | dark | `themes/forest.json` | dark green with a leaf-green accent | very round outlined cards, soft buttons |
| [Mint](#mint) | light | `themes/mint.json` | fresh green on white cards | very round raised cards, soft buttons, roomy spacing |
| [Paper](#paper) | light | `themes/paper.json` | sepia, like an old book | square outlined cards and buttons, serif font |
| [Rose](#rose) | light | `themes/rose.json` | soft pink with a raspberry accent | very round raised cards on a gradient |
| [Synthwave](#synthwave) | dark | `themes/synthwave.json` | violet with a neon pink accent | square outlined cards and buttons on a gradient |
| [Terminal](#terminal) | dark | `themes/terminal.json` | black with phosphor green | square outlined cards and buttons, monospace font, compact spacing |

### Amethyst
![The demo board in the Amethyst theme: deep purple gradient background, very round cards with a shadow, lilac buttons and bars](../images/theme-amethyst.png)

### Arctic
![The demo board in the Arctic theme: blue-grey background, widely spaced cards with a thin border, ice-blue bars](../images/theme-arctic.png)

### Deep Sea
![The demo board in the Deep Sea theme: navy gradient background, very round cards, turquoise outlined buttons and bars](../images/theme-deep-sea.png)

### Ember
![The demo board in the Ember theme: warm dark brown background, cards with a shadow, serif text, orange buttons and bars](../images/theme-ember.png)

### Forest
![The demo board in the Forest theme: dark green background, very round cards with a thin border, leaf-green bars](../images/theme-forest.png)

### Mint
![The demo board in the Mint theme: pale green background, widely spaced very round white cards with a shadow, green bars](../images/theme-mint.png)

### Paper
![The demo board in the Paper theme: sepia background, square cream cards with a thin border, serif text, brown outlined buttons](../images/theme-paper.png)

### Rose
![The demo board in the Rose theme: pale pink gradient background, very round white cards with a shadow, raspberry buttons and bars](../images/theme-rose.png)

### Synthwave
![The demo board in the Synthwave theme: dark violet gradient background, square cards with a thin border, neon pink outlined buttons](../images/theme-synthwave.png)

### Terminal
![The demo board in the Terminal theme: black background, square cards with a thin green border, monospace text, bright green outlined buttons](../images/theme-terminal.png)

## Colours
A theme sets any of these eleven colours, separately for the light and the dark scheme. A colour it leaves out keeps NaviDock's default.

| Key | Name in the dialog | Used for | Light default | Dark default |
|---|---|---|---|---|
| `bg` | Background | the page | `#f6f7f9` | `#121418` |
| `fg` | Text | titles and labels | `#1b1f24` | `#e6e8eb` |
| `muted` | Secondary text | descriptions, hints, times | `#6b7280` | `#9aa1ab` |
| `border` | Borders | card and field borders, separators | `#d6d9de` | `#2c3138` |
| `cardBg` | Card | card and dialog background | `#ffffff` | `#1c2026` |
| `cardBgHover` | Card (hover) | a card under the pointer | `#eef1f5` | `#262b33` |
| `iconBg` | Icon background | behind card icons and letters | `#e6eaf0` | `#2a3038` |
| `accent` | Accent | buttons, links, focus rings | `#0d6bff` | `#00c2ff` |
| `accentFg` | Text on accent | text on accent buttons | `#ffffff` | `#121418` |
| `danger` | Error | errors, "offline" | `#c62828` | `#ff7b72` |
| `ok` | Online | "online" status dots | `#2e7d32` | `#2e7d32` |

Keep enough contrast between `fg` and `bg`/`cardBg`, and between `accentFg` and `accent`: aim for at least 4.5:1, the [WCAG AA](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html) level for text.

## Style
The style is the shape of the interface. It is the same in the light and the dark scheme. Each option takes one of a few fixed words; the first one is NaviDock's default.

| Key | Name in the dialog | Values | Changes |
|---|---|---|---|
| `corners` | Corners | `rounded`, `square`, `round` | how round the corners of cards, dialogs, buttons and fields are |
| `cards` | Cards | `flat`, `outline`, `raised`, `glass` | a soft resting shadow (`flat`, the default), a thin border, a deeper shadow, or translucent cards that blur the page behind them |
| `buttons` | Buttons | `solid`, `outline`, `soft` | accent buttons and the current board: filled, only a border, or a light tint |
| `density` | Spacing | `normal`, `compact`, `roomy` | the space between cards and sections; `roomy` also makes rows taller |
| `font` | Font | `sans`, `serif`, `mono` | the font family, taken from each visitor's device |
| `background` | Background | `plain`, `gradient`, `aurora`, `dots` | the page behind the cards: the background colour, a gradient from it towards the accent colour, two soft blurs of the accent colour, or a faint grid of dots |

`glass` and `aurora` look best together. `glass` uses `backdrop-filter`, which is slow on weak devices such as an old tablet or a Raspberry Pi driving a screen; it is off unless a theme chooses it. A background picture is still a [Custom CSS](#custom-css) recipe, and `glass` cards work over it too. Text on glass is easiest to read over a calm picture; with a busy or very bright one, make the cards more solid by setting `--card-surface` (for example `--card-surface: color-mix(in srgb, var(--card-bg) 92%, transparent)`) in Custom CSS.

### Background picture
**Settings** → **Appearance** → **Background picture** takes a PNG, JPEG or WebP picture (up to 5 MB and 8K, 7680 × 4320) and shows it behind every board, for everyone who can see the dashboard, guests included when guest access is on. **Replace** swaps it and **Remove** goes back to the Background choice above. It is stored in NaviDock's data directory and served by NaviDock itself; nothing is loaded from another site.

![The Appearance page with a background picture set and glass cards](../images/background-picture.png)

- The picture is saved **at once**, not by **Save**, and **Cancel** does not undo it.
- While a picture is set it replaces the Background choice (`plain`, `gradient`, `aurora`, `dots`); the choice stays saved and comes back when you remove the picture.
- The type is checked from the file's bytes, not its name. Phone formats such as AVIF and HEIC are refused: export the photo as JPEG first.
- It is not part of the [export](dashboards.md#import-and-export) or of theme files; it is in the data directory, so a [backup](troubleshooting.md#backup) has it.
- `?safe` leaves the picture out, like Custom CSS. On iOS Safari the picture scrolls with the page.
- A busy photo can make text hard to read. Use `glass` cards, or darken or move the picture with [Custom CSS](#custom-css), which can override `--page-bg`, for example `:root { --page-bg: linear-gradient(rgb(0 0 0 / 55%), rgb(0 0 0 / 55%)), var(--page-picture) center / cover no-repeat fixed, var(--bg) fixed; }`.

## Creating a theme
A theme file is a small JSON document:

```json
{
  "navidockTheme": 3,
  "mode": "dark",
  "style": {
    "corners": "round",
    "cards": "raised",
    "font": "serif"
  },
  "light": {
    "accent": "#7c3aed"
  },
  "dark": {
    "bg": "#0f0b1a",
    "fg": "#ece8f5",
    "muted": "#a49cb8",
    "border": "#2d2640",
    "cardBg": "#1a1429",
    "cardBgHover": "#241c38",
    "iconBg": "#2a2240",
    "accent": "#a78bfa",
    "accentFg": "#0f0b1a"
  }
}
```

The rules, all checked on import:

- `navidockTheme` is required: the version of the format. Use `3` if the theme uses `glass`, `aurora` or `dots`, `2` if it uses other style options, and `1` if it has no `style`. Versions `1` and `2` still import, but they may not use the three newer words; an older NaviDock refuses a newer file by its version.
- `mode` is optional: `"light"` or `"dark"` forces that scheme; leave it out to follow each visitor's device.
- `style` is optional and holds any of the [style options](#style), each with one of its listed words.
- `light` and `dark` are optional; each holds any of the [colour keys](#colours).
- Every colour is written `#rrggbb` (six hex digits). Names (`red`), short forms (`#fff`), `rgb()`, transparency and anything else are refused.
- **No other keys** are allowed, not even a name or an author: put those in the repository or page that hosts the file.
- At most 64 KiB.

A theme carries colours and style words only, never CSS. To pass on CSS as well, publish it next to the theme and ask people to paste it into [Custom CSS](#custom-css).

The easiest way to build one: start from a [ready-made theme](#ready-made-themes), or pick the style and the colours in the theme dialog with the live preview, then copy each value into the file (your browser's colour picker shows the `#rrggbb` code, in some browsers after switching it to HEX). Leave out the colours and style options you did not change.

### Publishing a theme
Put the file anywhere NaviDock can download it with a plain `GET` that answers `200` with the JSON:

- a file in a public GitHub repository, using its **raw** address: `https://raw.githubusercontent.com/<owner>/<repo>/main/my-theme.json`;
- a public GitHub Gist (the **Raw** button gives the address);
- any web server, including one in your own network (`http://192.168.1.10/themes/my-theme.json`).

A page that shows the file (like GitHub's normal file view) is not the file itself: use the raw address. Tell people which NaviDock version you tested it with and add a screenshot.

## Importing a theme
1. **Settings** → **Appearance** → **Import from a web address**.
2. Paste the theme's address and choose **Import**. The colours appear in the preview; nothing is stored yet.
3. Adjust any colour if you like, then **Save**.

Importing replaces the whole theme (mode, style and both palettes) with the file's. When login is on, only a signed-in user can import.

How the download works, for the curious or the cautious: the NaviDock server downloads the file once, with a 10-second limit and at most 3 redirects. Link-local and cloud-metadata addresses are refused, and so is a public address that redirects into your own network. The dashboard never loads anything from the theme's address afterwards: the colours are copied into your dashboard.

If the import fails, the dialog says why: the address is not a web address, NaviDock could not download it (it is down, not `200`, or NaviDock cannot reach it), the file is too large, or it is not a valid theme (see the [rules](#creating-a-theme)).

## Custom CSS
**Settings** → **CSS** takes your own stylesheet, up to 64 KiB, to restyle the dashboard beyond the theme colours. It applies after you save.

The CSS is served by NaviDock itself under the page's Content-Security-Policy, so:

- it cannot run scripts;
- `@import` of other stylesheets and fonts from other sites are blocked: use fonts installed on the visitor's device;
- background images from other sites load only while **Load icons from other sites** is on (see [Icons and privacy](dashboards.md#icons-and-privacy)).

The safest thing to change is the colour variables, which the theme sets too: `--bg`, `--fg`, `--muted`, `--border`, `--card-bg`, `--card-bg-hover`, `--icon-bg`, `--accent`, `--accent-fg`, `--danger` and `--ok`. The [style options](#style) set variables too: `--radius-lg`, `--radius-md`, `--radius-sm` and `--radius-xs` (corners), `--card-shadow` (set from `--shadow-1`, a resting shadow, or `--shadow-2`, a raised one; `--card-shadow: none` gives the flat look of earlier versions), `--card-surface` and `--card-backdrop` (what a card face paints and its blur), `--text-xs`, `--text-sm`, `--text-md`, `--text-lg`, `--text-xl` and `--text-2xl` (the type scale), `--weight-title`, `--btn-bg`, `--btn-fg` and `--btn-border` (accent buttons), `--gap` and `--gap-lg` (space between cards and between sections), `--row-h`, `--font` and `--page-bg`. Some examples:

```css
/* A system font for the whole page */
:root {
  --font: "Inter", system-ui, sans-serif;
}

/* A background picture, darkened so text stays readable */
:root {
  --page-bg:
    linear-gradient(rgb(0 0 0 / 0.55), rgb(0 0 0 / 0.55)),
    url("https://example.com/wallpaper.jpg") center / cover fixed;
}

/* Lower rows of cards (the height of one grid row) */
:root {
  --row-h: 4rem;
}
```

### Motion
Cards fade in one after another, link cards lift under the pointer, bars and numbers change smoothly and dialogs fade in. Visitors whose system asks for reduced motion get none of it. The durations are variables too: `--motion-fast` (hover), `--motion-base` (dialogs, bars, moving cards), `--motion-slow` (card entrance, numbers) and `--motion-stagger` (the delay between one card and the next). To turn motion off for everyone, or slow it down, set them:

```css
/* No motion at all */
:root {
  --motion-fast: 0s;
  --motion-base: 0s;
  --motion-slow: 0s;
  --motion-stagger: 0s;
}
```

Class names and the page structure are not a stable interface: a NaviDock upgrade may change them, so CSS that targets them can need fixing after an upgrade. The browser's developer tools (right click → **Inspect**) show the current names.

### Broken custom CSS
If your CSS breaks the page, open it with `?safe` at the end of the address (`http://navidock.home.lan:8080/?safe`): the custom CSS is turned off while a notice is shown, and edit mode still works so you can fix it.
