# Tour

What NaviDock looks like, screen by screen. Every image shows the real interface with invented data.

## The board
One page with your services: link cards with a dot that shows whether each service is online, and integration cards with live data. Sections group the cards; boards are separate pages for separate uses.

![A NaviDock board with media, home, server, link and news cards](../images/dashboard-light.png)

The board follows your system's light or dark setting, unless you choose one.

![The same board in the dark theme](../images/dashboard-dark.png)

More: [Dashboards](dashboards.md), [Integrations](integrations.md).

## On a phone or a tablet
The same board rearranges itself for narrow screens; nothing to set up.

| Phone | Tablet |
|---|---|
| ![The board on a phone: one column of cards](../images/mobile.png) | ![The board on a tablet in portrait: sections side by side where they fit](../images/tablet.png) |

## Editing
**Edit** turns the board into an editor: drag sections and cards by their handles (mouse, touch or keyboard), open any card to change it, add new ones. Nothing changes for other people until you choose **Save**.

![Entering edit mode, dragging a card to a new place and adding a link card](../images/demo-edit.gif)

**+ Add card** lists the link card and every integration card type, built-in or from a plugin.

![The "What kind of card?" dialog listing Link and the integration card types](../images/add-card.png)

More: [Edit mode](dashboards.md#edit-mode).

## Connecting your services
You describe each service once, as a connection with its address and key, and pick it in any card. Keys are write-only: NaviDock keeps them on the server and never shows them again.

![The Connections dialog listing one connection per service, each with its address and a saved key](../images/connections.png)

More: [Connections and secrets](integrations.md#connections-and-secrets).

## Themes
Pick light, dark or automatic, change any colour with a live preview, import a theme someone published, or add your own CSS.

![Opening the theme dialog, switching to the dark scheme and changing the accent colour](../images/demo-theme.gif)

More: [Themes](themes.md).

## Login and users
Login is off at first. Turning it on creates the first user; you can add more, let guests view without signing in, or use your reverse proxy or an OpenID Connect provider.

![The Users and login dialog: Require sign-in ticked, the guest view option and the list of users](../images/users-login.png)

More: [Login](login.md).

## Plugins
A plugin adds card types for a service NaviDock does not know. Before installing one, NaviDock shows what it will contact and what it will send.

![The preview of a plugin before installing it: name, version, card types, hosts and what each card sends](../images/plugin-preview.png)

More: [Plugins](plugins.md).
