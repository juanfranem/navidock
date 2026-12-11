# Dashboards

A dashboard is a set of **boards** (tabs, each at its own address `/b/<slug>`). A board holds **sections**, and a section holds **cards**: link cards to your services, clock, note, bookmarks and web search cards, and integration cards with live data (see [Integrations](integrations.md)).

## Boards and sections
- Boards are listed in the header in their order; the first one opens at `/`.
- A section has a title and a width of 1–4 columns. The board uses 1 column on phones and up to 4 on wide screens, so a wide section takes the whole width on a small screen.
- A section can show an **Icon** before its title, chosen from 24 built-in glyphs in the section's settings (or **None**). A section without a title shows no icon. Nothing is loaded from another site.
- Inside a section, each card has a width and a height of 1–4 cells.

## Quick search
Press **Ctrl+K** (**Cmd+K** on a Mac), or the **Search** button in the header, to find a board or a link without the mouse. Type a few letters of the name: the results list the boards, link cards and each entry of a bookmarks card, those that start with what you typed first, accents and capital letters ignored. Use the up and down arrows to move, **Enter** to choose and **Escape** to close.

![Quick search: a box with the matching boards and links below it](../images/quick-search.png)

- A board opens; a link opens as its card does (in the same tab, or in a new one when the card is set that way).
- It searches only the boards and links of the dashboard you can see; a signed-out visitor of the guest view finds only what that view shows. Data of integration cards is not searched.
- The shortcut does nothing in edit mode, on the sign-in page or while another dialog is open. Some browsers use Ctrl+K for their own search box; the header button always works.

## Link cards
A card is edited in a panel on the right edge of the window (a full-width sheet on a phone). A **Preview** of the card at the top changes while you type, before you press **Apply**; **Cancel** or Escape closes the panel and leaves the card as it was. A saved integration card shows its last received value, a new one its picture. The **Size** is picked on a 4×4 grid: click a square or use the arrow keys, and the width × height (for example "2 × 1") is read out. Sections laid out as a list have no size. For a link card you set:
- **Label** and **URL** (`http://` or `https://`; anything else is refused).
- **Icon**: an emoji or short text, an image address (`https://…/icon.png`, see [Icons and privacy](#icons-and-privacy)), or nothing (the first letter of the label).
- **Open in a new tab** and **Size**.
- **Show if the service is online**: a status dot (see [Status checks](#status-checks)).

## Clock and note cards
These cards need no service at all and make no request to the server once the page is loaded.
- **Clock and date** shows the time and date in a time zone you type (for example `Europe/Madrid`; the form suggests the names your browser knows and refuses the others). Leave it empty to show each viewer's own time zone. The format follows the interface language, with **Hour format** to force 12 or 24 hours, and **Show seconds** and **Show the date** as options. If a saved time zone is not known to a viewer's browser, the card says so instead of showing a wrong time.
- **World clocks**: in the clock's form, **Add city** (up to 6) turns the card into one row per city, each with a time zone and an optional name. The single time zone is then not used. A city whose zone the browser does not know shows an error in its own row.
- **Countdown** shows the days, hours and minutes left until a **Date and time**, refreshed every minute, and "Done" once it has passed. The date is read in the time zone you type, or in each viewer's own when it is empty, so "midnight on New Year's Day" can be each viewer's midnight or one fixed moment.
- **Note** shows a title and some text (up to 2000 characters), exactly as typed and with its line breaks. It is plain text: HTML and links in it are shown as characters, never run. A long note scrolls inside the card.

Both are listed with their options in the [Card gallery](cards.md#clock).

## Embedded pages
The **Embedded page** card shows another web page inside a card: a Grafana panel, an Uptime Kuma status page, a camera page. Type its address (`http://` or `https://`, without a user name or password) and, if you want, a title. It is listed with its options in the [Card gallery](cards.md#embed).

- Only a signed-in user can add or change one. NaviDock opens its security policy (`frame-src`) for exactly the sites of the saved embedded pages and no others, and closes it again when you remove the card. After you save a card for a new site, the page reloads once so the browser picks the new policy up.
- The page runs inside a sandbox: scripts, its own login and cookies, forms and pop-ups work; it cannot send NaviDock to another address, ask for your camera or microphone, or learn where it is embedded (no referrer). Embed only pages you trust, because they can still show misleading content.
- A site that forbids being shown inside other pages (`X-Frame-Options` or `frame-ancestors`) stays blank; that is the site's choice and NaviDock cannot override it.
- The card is private by default: with sign-in on and guests allowed to view, guests see "Sign in to see this card" and the address is not sent to them. Turn on **Visible to guests** to show it to them as well. With sign-in off, everyone who can open NaviDock sees it.
- NaviDock marks the page it serves as private (`Cache-Control: private, no-cache`, `Vary: Cookie`) because its security policy differs between visitors. Keep any proxy in front of it from overriding those headers.

## Bookmarks cards
A bookmarks card puts several links in one card: an optional **Title** and 1 to 20 links, each with a **Label**, a **URL** and an optional **Icon**, filled in as for a [link card](#link-cards). It needs no service and makes no request to the server once the page is loaded.
- In the form, **Add link** adds a row, and each row has buttons to move it up or down and to remove it. All of them work from the keyboard. A 21st link is refused.
- Links open in the same tab, and there is no status dot. A long list scrolls inside the card.
- Image icons follow the same setting as link cards (see [Icons and privacy](#icons-and-privacy)).

It is listed with its options in the [Card gallery](cards.md#bookmarks).

## Web search cards
A web search card is a search box. Type, press Enter (or the search button), and your search engine opens with the text. It needs no service and makes no request to the server once the page is loaded.
- **Search engine**: DuckDuckGo (the default), Google, Bing, Brave Search, Startpage, Kagi, Qwant, Ecosia, or **Custom address**.
- **Search address** (custom only): an `http://` or `https://` address with `%s` exactly once, in the path or the query, where the text goes, for example `https://search.example.com/?q=%s`. Anything else is refused, including `javascript:` and addresses with a user name or password.
- **Placeholder text** and **Open in a new tab** (on by default). Blank text does nothing, and the box is cleared after a search.
- The text goes straight from your browser to the search engine. NaviDock's server never sees it, and nothing is saved in your browser. The card does not suggest searches while you type, because that would send every key you press to the engine. When it opens a new tab, the engine is not told which dashboard you came from.
- In edit mode the card is a button that opens its form; it does not search.

It is listed with its options in the [Card gallery](cards.md#search).

## Status checks
A link card can show whether its service is online. The NaviDock server (not your browser) checks the card's saved URL with a `HEAD` request (a `GET` when the service does not accept `HEAD`), at most every 30 s per card, and only while a dashboard showing that card is open. It never follows redirects, never reads the response body, verifies TLS certificates (each card can opt out for self-signed certificates), and refuses link-local and cloud-metadata addresses such as `169.254.169.254` (also through NAT64). Upgrading from a config written before this feature keeps a copy of the old file as `config.v1.bak`.

An answer below 500 (redirects included) counts as online; a 5xx answer, a connection error or no answer within 5 s counts as offline. **Skip TLS certificate verification** is only for your own services with a self-signed certificate: the check then trusts any certificate, including a fake one.

## Edit mode
Choose **Edit** to change the dashboard. Every change goes to a draft: **Save** stores all of it at once, **Cancel** throws it away (closing the tab with unsaved changes asks first). With login on, editing needs a signed-in user (see [Login](login.md)).

- **Add board**, **Add section**, **Add card**, and each one's settings button to rename, resize or delete it. Board slugs are checked before saving.
- **Cards look as they will on the dashboard**, a little dimmed and inactive: a link does not open and a button does not act. Cards added in this session and embedded pages show their logo and name instead. Point at a card, or focus it with `Tab`, to show **Edit**, **Duplicate** and **Delete** on it (always visible on a touch screen). **Duplicate** puts a copy right after the card, with the same settings, and moves focus to it; a section holds at most 200 cards.
- **Moving cards and sections** with a mouse or touch: drag the handle. A card moves within its section or to another one (also an empty one); the page scrolls when you drag near its edge. A short tap opens the card's editor instead.
- **Resizing by dragging**: every card in a grid section and every section has a resize handle in its bottom corner. Drag it and a dashed outline shows the size it will snap to (a card 1 to 4 squares wide and high, a section 1 to 4 columns wide); let go to set it. `Escape` during the drag puts the old size back. With the keyboard, focus the handle (named "Resize" plus the title) and press the arrow keys to change the size one step at a time; the new size ("2 × 1", "3 columns") is read out. Cards in a list section have no size and no handle. Nothing is stored until you press **Save**.
- **With the keyboard**: focus a handle, press `Space` to pick it up, the arrow keys to move it (at the end of a section it crosses to the next one), `Space` to drop it, `Escape` to cancel. Each step is announced to screen readers.
- If someone saved the dashboard from another tab or device while you were editing, NaviDock asks whether to **Reload and discard my changes** or **Overwrite** theirs.

![Edit mode: the toolbar on top, the cards as they will look, each with its handle and its Edit, Duplicate and Delete buttons](../images/edit-mode.png)

**Add card** works in two steps:

1. **Choose the service.** The basic cards come first: a link, a [clock or a note](#clock-and-note-cards), an [embedded page](#embedded-pages), [bookmarks](#bookmarks-cards) and a [web search box](#web-search-cards). Below them each service (see [Integrations](integrations.md)) has a tile with its logo, the number of cards it offers and a **Connected** mark when you already added a connection for it. Services are grouped by category.
2. **Choose the card.** The service's cards appear with a picture of each one. Pick one to open its form. A service with a single card skips this step. **Back** returns to the list where you left it, and `Escape` closes the dialog.

To find a card quickly, type in the search box: the matching cards are listed at once, from any service.

![Step 1 of "What kind of card?": the basic cards and one tile per service](../images/add-card-services.png)

![Step 2: the cards of Jellyfin, each with a picture](../images/add-card.png)

## Card styles and list sections
- Each card has a **Style**: **Compact** (icon beside the label, the default), **Tile** (icon above the label), or, for integration cards that summarise a number, **Glance** (one big value, e.g. new news items in the last 24 hours).
- A section's **Layout** can be **Grid** (cards in cells) or **List** (one dense row per card, full width). Switching a list back to a grid restores each card's size.

## Themes and custom CSS
**Settings** → **Appearance** sets the colour scheme (automatic, light or dark) and the colours of each scheme, with a live preview; it can also import a theme someone published at a web address. **Settings** → **CSS** restyles the dashboard beyond the colours. Both are explained, with how to create and publish your own theme, in [Themes](themes.md).

## Icons and privacy
A card icon given as a web address (`https://…`) is downloaded by each visitor's browser straight from that site, so that site sees the visitor's IP address. To avoid this, turn off **Settings → General → Load icons from other sites**: those cards then show the first letter of their label instead, and no request is made. Every page is also served with a strict Content-Security-Policy (only NaviDock's own scripts run; images may come from any `http`/`https` site so icons keep working).

The same setting covers YouTube thumbnails (downloaded by the browser from `i.ytimg.com`): with it off, YouTube cards show no thumbnails and the browser never contacts YouTube. It covers the pictures of [News](integrations/news.md#pictures) cards too, which the browser downloads from whatever site each feed names (`https` only, never an IP address): with it off, News cards show text only. Camera snapshots and Frigate thumbnails are different: NaviDock fetches them and serves them from its own address.

## Import and export
In **Settings** → **General**:
- **Export config** downloads `navidock-config-<date>.json`: boards, sections, cards with their options, connections (name, address and options), theme, custom CSS and dashboard settings.
- **Import config** replaces the whole dashboard with such a file, after asking. The previous version is kept as `config.json.bak` on the server. Files from older NaviDock versions are upgraded; a file from a newer version is refused. To start from a ready-made board, see the [example dashboards](examples.md).

An export **never contains** the [background picture](themes.md#background-picture) (upload it again on the other server), users, password hashes, sessions, the login settings, or the keys and tokens of your connections (those live in other files of the data directory, see [Backup](troubleshooting.md#backup)). After importing on another server, enter each connection's key again in **Connections**. Installed plugins are not exported either: their cards come along and show "plugin not installed" until you install the plugin there.

Text typed into the cards of a **plugin** is stored in plain text in `config.json` and in exports, so do not type API keys into plugin cards (see [Plugins](plugins.md)).

Guests (with login on) see the dashboard read-only and cannot export it.
