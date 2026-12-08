# Plugins

A plugin adds card types for a service NaviDock does not support out of the box. Plugins are **declarative**: a plugin is a small JSON package that says which web addresses to ask and how to show the answer with NaviDock's own card views. **No plugin code runs** in NaviDock or in your browser, and a plugin cannot add its own markup, scripts, styles or images.

Plugins come from third parties. Install only plugins whose authors you trust, and read the preview before installing.

## Installing a plugin
Plugins are published as releases of a GitHub repository. Installing, updating or removing a plugin needs a signed-in user (or one named by your trusted proxy, see [Login](login.md)).

1. **Edit** → **Plugins** → **Add plugin**.
2. Paste the repository address, e.g. `https://github.com/<owner>/<repo>`, and choose **Review**.
3. Read the preview (below), then **Install**.

The new card types appear in **+ Add card** right away, without a restart.

NaviDock needs outbound HTTPS to `api.github.com`, `github.com` and `*.githubusercontent.com` to preview, install or update a plugin; a dashboard that already has its plugins never contacts GitHub. GitHub allows about 60 anonymous requests per hour; when the limit is reached, the dialog says when to try again.

## Reading the preview
Before anything is installed, the preview shows:

- the plugin's name, description, repository, version and release date, and the card types it adds;
- **every host it will contact**. Hosts in your own network (`localhost`, private addresses, names under `.lan`, `.local`, `.internal`, `home.arpa`) and wide wildcards such as `*.com` are marked; unmarked hosts are not checked and may still point into your network;
- for each card, where its request goes and which of the card's fields are sent there, with a warning when they travel over plain `http`;
- the **SHA-256** of the package (shortened; the full value while the field has focus).

![The preview of a plugin before installing it: name, version, card types, hosts and what each card sends](../images/plugin-preview.png)

**Install** installs exactly the package you previewed: if the release changed since the preview, NaviDock says so and asks you to review again.

**Do not type API keys or passwords into plugin cards.** Unlike connection keys of the built-in integrations (see [Connections and secrets](integrations.md#connections-and-secrets)), text typed into a plugin card is stored in plain text in `config.json` and in exports.

## Updates and rollback
In **Edit** → **Plugins**, **Check for updates** lists newer versions of a plugin (nothing is checked automatically). Choosing one shows the same preview, with hosts that are new compared with the installed version highlighted; **Update** installs it. NaviDock keeps the previous version: **Roll back to <version>** switches back to it (update again to undo).

## Removing a plugin
**Remove** asks first, then deletes the plugin. Its cards stay on the dashboard and show "plugin not installed"; they work again if you install the plugin again, or you can delete them.

## Cards of missing plugins
A dashboard can hold cards of plugins that are not installed, for example after importing an export on another server. Those cards show "plugin not installed" instead of breaking the dashboard, and they are kept when you save, export and import.

## When a plugin causes trouble
Installed plugins live in `plugins/` inside the data directory (never in `config.json`). Each one is re-checked at start-up; one that fails is left out and its cards show an error. If a plugin gets in the way, start with `-no-plugins` (or `NAVIDOCK_NO_PLUGINS=1`): only the built-in integrations load and nothing in `plugins/` changes at start-up (you can still remove the plugin; changes load at the next start without the flag).

## Writing a plugin
The plugin author guide is not written yet; it comes with the 1.0 release. Until then, the package format is described in the architecture decisions [0021](../adr/0021-external-plugins-architecture.md) and [0022](../adr/0022-declarative-plugin-runtime.md).
