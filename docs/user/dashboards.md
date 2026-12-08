# Dashboards

A dashboard is a set of **boards** (tabs, each at its own address `/b/<slug>`). A board holds **sections**, and a section holds **cards**: link cards to your services and integration cards with live data (see [Integrations](integrations.md)).

## Boards and sections
- Boards are listed in the header in their order; the first one opens at `/`.
- A section has a title and a width of 1–4 columns. The board uses 1 column on phones and up to 4 on wide screens, so a wide section takes the whole width on a small screen.
- Inside a section, each card has a width and a height of 1–4 cells.

## Link cards
A link card opens one of your services. In its dialog you set:
- **Label** and **URL** (`http://` or `https://`; anything else is refused).
- **Icon**: an emoji or short text, an image address (`https://…/icon.png`, see [Icons and privacy](#icons-and-privacy)), or nothing (the first letter of the label).
- **Open in a new tab**, **Width** and **Height**.
- **Show if the service is online**: a status dot (see [Status checks](#status-checks)).

## Status checks
A link card can show whether its service is online. The NaviDock server (not your browser) checks the card's saved URL with a `HEAD` request, at most every 30 s per card, and only while a dashboard showing that card is open. It never follows redirects, never reads the response body, verifies TLS certificates (each card can opt out for self-signed certificates), and refuses link-local and cloud-metadata addresses such as `169.254.169.254` (also through NAT64). Upgrading from a config written before this feature keeps a copy of the old file as `config.v1.bak`.

An answer below 500 (redirects included) counts as online; a 5xx answer, a connection error or no answer within 5 s counts as offline. **Skip TLS certificate verification** is only for your own services with a self-signed certificate: the check then trusts any certificate, including a fake one.

## Edit mode
Choose **Edit** to change the dashboard. Every change goes to a draft: **Save** stores all of it at once, **Cancel** throws it away (closing the tab with unsaved changes asks first). With login on, editing needs a signed-in user (see [Login](login.md)).

- **Add board**, **Add section**, **Add card**, and each one's settings button to rename, resize or delete it. Board slugs are checked before saving.
- **Moving cards and sections** with a mouse or touch: drag the handle. A card moves within its section or to another one (also an empty one); the page scrolls when you drag near its edge. A short tap opens the card's editor instead.
- **With the keyboard**: focus a handle, press `Space` to pick it up, the arrow keys to move it (at the end of a section it crosses to the next one), `Space` to drop it, `Escape` to cancel. Each step is announced to screen readers.
- If someone saved the dashboard from another tab or device while you were editing, NaviDock asks whether to **Reload and discard my changes** or **Overwrite** theirs.

![Edit mode: the toolbar on top, each section and card with its handle and settings button](../images/edit-mode.png)

**Add card** first asks what kind of card: a link or one of the integration cards (see [Integrations](integrations.md)).

![The "What kind of card?" dialog listing Link and the integration card types](../images/add-card.png)

## Card styles and list sections
- Each card has a **Style**: **Compact** (icon beside the label, the default), **Tile** (icon above the label), or, for integration cards that summarise a number, **Glance** (one big value, e.g. new news items in the last 24 hours).
- A section's **Layout** can be **Grid** (cards in cells) or **List** (one dense row per card, full width). Switching a list back to a grid restores each card's size.

## Themes
**Edit** → **Theme** sets the colour scheme (**Automatic** follows your device, or always **Light** or **Dark**) and the colours of each scheme (background, text, cards, accent…), with a live preview behind the dialog. **Default** resets one colour. The theme is saved in the dashboard and travels with export and import.

![The Theme dialog: import from a web address, colour scheme, and the light and dark colours](../images/theme-editor.png)

### Themes from a web address
In the same dialog, **Import from a web address** downloads a theme file someone published, previews it, and keeps it only when you apply and save. Importing needs a signed-in user when login is on. A theme file looks like this:

```json
{ "navidockTheme": 1, "mode": "dark", "light": { "accent": "#2f6fed" }, "dark": { "bg": "#0b0d10" } }
```

Only colours in `#rrggbb` form and the known names are accepted; a theme never carries CSS. The NaviDock server downloads it once (at most 64 KiB, up to 3 redirects); link-local and cloud-metadata addresses are refused, and so is a public address that redirects into your own network.

## Custom CSS
**Edit** → **Custom CSS** takes your own stylesheet (up to 64 KiB) to restyle the dashboard beyond the theme colours. It applies after you save. It cannot run scripts or load anything the page's Content-Security-Policy forbids.

If your CSS breaks the page, open it with `?safe` at the end of the address (`http://navidock.home.lan:8080/?safe`): the custom CSS is turned off while a notice is shown, and edit mode still works so you can fix it.

## Icons and privacy
A card icon given as a web address (`https://…`) is downloaded by each visitor's browser straight from that site, so that site sees the visitor's IP address. To avoid this, turn off **Edit → Dashboard settings → Load icons from other sites**: those cards then show the first letter of their label instead, and no request is made. Every page is also served with a strict Content-Security-Policy (only NaviDock's own scripts run; images may come from any `http`/`https` site so icons keep working).

The same setting covers YouTube thumbnails (downloaded by the browser from `i.ytimg.com`): with it off, YouTube cards show no thumbnails and the browser never contacts YouTube. Camera snapshots and Frigate thumbnails are different: NaviDock fetches them and serves them from its own address.

## Import and export
In the dashboard menu of the header:
- **Export config** downloads `navidock-config-<date>.json`: boards, sections, cards with their options, connections (name, address and options), theme, custom CSS and dashboard settings.
- **Import config** replaces the whole dashboard with such a file, after asking. The previous version is kept as `config.json.bak` on the server. Files from older NaviDock versions are upgraded; a file from a newer version is refused.

An export **never contains** users, password hashes, sessions, the login settings, or the keys and tokens of your connections (those live in other files of the data directory, see [Backup](troubleshooting.md#backup)). After importing on another server, enter each connection's key again in **Connections**. Installed plugins are not exported either: their cards come along and show "plugin not installed" until you install the plugin there.

Text typed into the cards of a **plugin** is stored in plain text in `config.json` and in exports, so do not type API keys into plugin cards (see [Plugins](plugins.md)).

Guests (with login on) see the dashboard read-only and cannot export it.
