# Plugins

A plugin adds card types for a service NaviDock does not support out of the box. Plugins are **declarative**: a plugin is a small JSON package that says which web addresses to ask and how to show the answer with NaviDock's own card views. **No plugin code runs** in NaviDock or in your browser, and a plugin cannot add its own markup, scripts, styles or images.

Plugins come from third parties. Install only plugins whose authors you trust, and read the preview before installing.

## Installing a plugin
Plugins are published as releases of a GitHub repository. Installing, updating or removing a plugin needs a signed-in user, so turn [login](login.md) on first (or let your trusted proxy name the user).

1. **Settings** → **Plugins** → **Add plugin**.
2. Paste the repository address, e.g. `https://github.com/<owner>/<repo>`, and choose **Review**.
3. Read the preview (below), then **Install**.

Plugins are installed, updated and removed at once, without the settings' **Save** button.

The new card types appear in **+ Add card** right away, without a restart. NaviDock offers only stable releases that carry a `navidock-plugin.json` file, and holds at most 20 plugins. The steps behind the dialog are drawn in [How it works](../about/how-it-works.md#installing-a-plugin).

NaviDock needs outbound HTTPS to `api.github.com`, `github.com` and `*.githubusercontent.com` to preview, install or update a plugin; a dashboard that already has its plugins never contacts GitHub. GitHub allows about 60 anonymous requests per hour; when the limit is reached, the dialog says when to try again.

## Reading the preview
Before anything is installed, the preview shows:

- the plugin's name, description, repository, version and release date, and the card types it adds;
- **every host it will contact**. Hosts in your own network (`localhost`, private addresses, names under `.lan`, `.local`, `.internal`, `home.arpa`) and wide wildcards such as `*.com` are marked; unmarked hosts are not checked and may still point into your network;
- for each card, where its request goes and which of the card's fields are sent there, with a warning when they travel over plain `http`;
- for a plugin with a connection, where its requests go and where its secret is sent (see [Plugin connections and secrets](#plugin-connections-and-secrets));
- the **SHA-256** of the package (shortened; the full value while the field has focus).

![The preview of a plugin before installing it: name, version, card types, hosts and what each card sends](../images/plugin-preview.png)

**Install** installs exactly the package you previewed: if the release changed since the preview, NaviDock says so and asks you to review again.

**Do not type API keys or passwords into plugin card fields.** Text typed into a plugin card is stored in plain text in `config.json` and in exports. A plugin that needs a key asks for it through a connection, whose secret is kept apart like those of the built-in integrations (see [Connections and secrets](integrations.md#connections-and-secrets)).

## Plugin connections and secrets
Some plugins talk to a service on your network, such as a document or download manager. Like the built-in integrations, they use a **connection**: in **Settings** → **Connections** you type the service's address once and, if the plugin asks for one, a secret (an API key or token); each card of the plugin then picks the connection.

- **Where the secret is sent.** NaviDock adds the secret itself, only to requests to the address you typed (same scheme, host and port) and only under its path: type the service's path too, such as `http://nas.lan:8000/paperless`, if it has one; an address without a path lets the plugin reach every path of that server. A redirect to another address does not carry the secret. The plugin itself never sees the secret, and a card value that contains it is refused (`invalid_value`).
- **What the preview says.** That the connection's requests go to the address you type in its address field, and only under its path; then where the secret goes: "The secret “API key” is sent only to that address, in the `X-Api-Key` header (or as the `key` query parameter); the plugin never sees it. With it, the plugin can read anything that secret allows under that address, through GET requests repeated every few minutes." Give a plugin a key with as few rights as the service allows (read-only where possible).
- **No Test button.** Plugin connections cannot be tested from the form; a wrong address or key shows on the cards (unreachable, unauthorized, missing secret).
- **Bound to the plugin and its repository.** A saved secret is sent only for the plugin id and GitHub repository it was typed for, and only to that address. Updates and rollbacks keep it.
- **When the plugin is removed**, its connections and their secrets are kept, so installing it again from the same repository works with the same key. If the preview of an install or update would send a saved secret in another way than when you typed it (another header, or as a query parameter), it warns: "Your saved secret was typed to be sent in the `x-api-key` header; this version sends it as the `apikey` query parameter. Continue only if you trust this change." (or "You have a saved secret for this plugin; this version sends it …" when NaviDock does not know where it was typed for).
- **When it is replaced** by a plugin with the same id from **another repository**, the saved secret is not sent: its cards show "missing secret" until you type the key again in **Connections**, which you should do only if you trust the new plugin. To get rid of a key, delete the connection.

A GitHub repository can change hands. If a plugin's repository is transferred or recreated by someone else, NaviDock cannot tell; the warning above is what flags a change in where your key is sent.

## Updates and rollback
In **Settings** → **Plugins**, **Check for updates** lists newer versions of a plugin (nothing is checked automatically). Choosing one shows the same preview, with hosts that are new compared with the installed version highlighted; **Update** installs it. NaviDock keeps the previous version: **Roll back to &lt;version&gt;** switches back to it (update again to undo).

## Removing a plugin
**Remove** asks first, then deletes the plugin. Its cards stay on the dashboard and show "plugin not installed"; they work again if you install the plugin again, or you can delete them.

## Cards of missing plugins
A dashboard can hold cards of plugins that are not installed, for example after importing an export on another server. Those cards show "plugin not installed" instead of breaking the dashboard, and they are kept when you save, export and import.

## When a plugin causes trouble
Installed plugins live in `plugins/` inside the data directory (never in `config.json`). Each one is re-checked at start-up; one that fails is left out and its cards show an error. If a plugin gets in the way, start with `-no-plugins` (or `NAVIDOCK_NO_PLUGINS=1`): only the built-in integrations load and nothing in `plugins/` changes at start-up (you can still remove the plugin; changes load at the next start without the flag).

## Writing a plugin
See the [plugin author guide](../plugins/README.md), the [reference](../plugins/reference.md) of every key, limit and problem code, and the tested [example packages](../plugins/examples/README.md). `navidock -check-plugin navidock-plugin.json` checks a package offline (see [Configuration](configuration.md#plugins)).
