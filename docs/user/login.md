# Login

- [Login](#login-and-users) · [Guests](#guests) · [Sign-in through your reverse proxy](#sign-in-through-your-reverse-proxy) · [Single sign-on (OIDC)](#single-sign-on-oidc) · [Host names](#host-names)

## Login and users
**Login is off by default: anyone who can reach NaviDock can view and change the dashboard**, and use the controls of Home Assistant cards. Never expose NaviDock to the internet without turning login on.

Turn it on in **Settings → Users and login**, which creates the first admin; you can also let guests view the dashboard without signing in (editing always needs a sign-in). Change your password from the menu with your name. Any signed-in user can add and remove users and set a new password for someone who forgot theirs, on the same page (there are no roles: every user can do everything). Changes on this page are saved at once; the **Save** button of the settings does not apply to them. Users, password hashes (Argon2id) and sessions live in `auth.json` and `sessions.json` in the data directory, never in `config.json`, so exporting the dashboard never includes them. After 5 failed logins in 15 minutes an IP address must wait 15 minutes.

- **User names** are 1 to 32 lower-case letters, digits, `.`, `_` or `-`; **passwords** are 8 to 256 characters. The last user cannot be deleted.
- **Sessions** last 30 days, or 7 days without use. Changing your password signs out your other sessions; turning login off signs everyone out.

![The Users and login page: Require sign-in ticked, the guest view option and the list of users](../images/users-login.png)

![The sign-in page](../images/login.png)

- **Locked out?** Stop NaviDock and run `navidock -reset-auth` (Docker: `docker run --rm -v <data>:/data <image> -reset-auth`). It turns login off, keeps the users and signs everyone out; turning login on again then asks for the name and password of one of those users. To also forget every user and password, delete `auth.json` from the data directory instead; turning login on then creates a new first admin.
- **Behind an HTTPS reverse proxy**, set `NAVIDOCK_SECURE_COOKIES=true` (or `-secure-cookies`) so the session cookie is only sent over HTTPS. Direct HTTPS connections get it automatically.

## Guests
With login on and **Guests can view the dashboard** ticked, visitors who are not signed in get a read-only dashboard:

- They see the boards, titles and links, and the data of most integration cards.
- They do not see the addresses and settings of your connections, nor the options of private cards such as Frigate's cameras. Frigate cards themselves show "Sign in to see this card".
- They get no controls: no Home Assistant switches, no Unraid **Start** / **Stop**, no camera live view.
- They cannot edit, import, export, manage connections, users or plugins.

With login on and guest view off, every visitor must sign in first. With login off everyone has full access, as above.

## Sign-in through your reverse proxy
If your reverse proxy already signs people in (Authelia, Authentik, oauth2-proxy…) and passes the user name in a header, NaviDock can trust it:

```sh
NAVIDOCK_TRUSTED_PROXIES=172.18.0.2        # your proxy's IP or CIDR, comma-separated (or -trusted-proxies)
NAVIDOCK_AUTH_HEADER=Remote-User           # the header with the signed-in user (or -auth-header)
```

- The header is believed **only** from the listed proxy addresses. **NaviDock's port must not be reachable except through the proxy**; otherwise anyone could send the header themselves. With Docker, do not publish NaviDock's port, and list the proxy container's own IP, not the Docker network: connections to a published port can appear to come from the network's gateway. `0.0.0.0/0` and `::/0` are refused.
- **The proxy must set or remove the header on every route to NaviDock**, including routes it lets through without signing in (for example Authelia `bypass` rules). A proxy that only adds the header would pass on a value the visitor sent. With nginx, `proxy_set_header Remote-User $user;` replaces whatever the visitor sent. NaviDock ignores the header when it arrives more than once.
- With login on, a user named by the header can view and edit without a NaviDock account or password, including the login settings and the users list. Every user your proxy lets through therefore has full access to NaviDock, and can add NaviDock users whose passwords also work without the proxy. Adding, removing and resetting users is written to the log with who did it. Requests through the proxy without the header still need a NaviDock sign-in.
- With login off, the header changes nothing for the dashboard: everyone can view and edit. It only matters for [plugins](plugins.md#installing-a-plugin), which always need a named user.
- `NAVIDOCK_TRUSTED_PROXIES` alone (without the header) only makes NaviDock use `X-Forwarded-For` and `X-Forwarded-Proto` from the proxy, so failed-login limits apply to the real visitor and the session cookie is marked secure behind HTTPS. Without it, every visitor behind the proxy shares the proxy's address for those limits.
- Plugins can never set the header you name here on their own requests.
- These settings are deliberately not editable from the web panel.

## Single sign-on (OIDC)
NaviDock can sign people in through an OpenID Connect provider (Authentik, Keycloak, Authelia, Google…). Create a **confidential** client (with a client secret) at the provider, register this redirect URL exactly, and set:

```sh
NAVIDOCK_OIDC_ISSUER=https://auth.example.lan/application/o/navidock/   # the provider's issuer URL (or -oidc-issuer)
NAVIDOCK_OIDC_CLIENT_ID=navidock                                        # (or -oidc-client-id)
NAVIDOCK_OIDC_CLIENT_SECRET_FILE=/run/secrets/navidock_oidc             # file with the secret (or -oidc-client-secret-file)
# NAVIDOCK_OIDC_CLIENT_SECRET=...                                       # or the secret itself, if you cannot use a file
NAVIDOCK_OIDC_REDIRECT_URL=https://dash.example.lan/api/auth/oidc/callback  # register this at the provider (or -oidc-redirect-url)
NAVIDOCK_OIDC_NAME=Authentik                                            # button label, "Sign in with Authentik" (default "SSO")
```

- Set all four of issuer, client id, secret and redirect URL, or none (single sign-on off). A partial set, an `http://` issuer or redirect URL (only `localhost` and loopback addresses may use http), or a redirect URL not ending in `/api/auth/oidc/callback` stops NaviDock at start-up with a message naming the setting. The secret file is read once at start-up; a trailing newline is ignored. The secret is never logged, stored in the data directory or sent to the browser.
- **Authentik:** create an OAuth2/OpenID provider (confidential client, redirect URI as above) and an application for it; the issuer is `https://<authentik>/application/o/<application slug>/`.
- **Keycloak:** create an OpenID Connect client with *Client authentication* on and the redirect URI as above; the issuer is `https://<keycloak>/realms/<realm>`.
- **Linking an account:** single sign-on needs login on. Each user signs in once with their password, opens the menu with their name and chooses **Link single sign-on**; after signing in at the provider, their NaviDock account is linked to that provider account. From then on **Sign in with …** on the sign-in page signs them in. A provider account that is not linked is refused: nobody gets in without a NaviDock account. **Unlink single sign-on** in the same menu removes the link and signs that user out everywhere else. In **Settings → Users and login** everyone can see which users are linked, and any signed-in user can unlink another user (which signs that user out everywhere), as with password resets; a password reset by another user and deleting the user also remove the link. Each address may start about 10 single sign-on attempts per minute. The steps of a sign-in are drawn in [How it works](../about/how-it-works.md#single-sign-on).
- Signing in through the provider gives an ordinary NaviDock session (signing out ends only the NaviDock session). Disabling someone at the provider takes effect at their next sign-in. To lock them out at once, unlink them in **Users & login** (this ends all their sessions), reset their password, or delete them.
- **Recovery:** password sign-in always keeps working, so a provider outage never locks you out, and `-reset-auth` works as above. NaviDock contacts the provider only when someone uses single sign-on, not at start-up. Keep NaviDock's and the provider's clocks in sync: ID tokens are checked against their expiry time.
- The provider is reached with the same rules as integrations (private LAN addresses allowed; link-local and cloud metadata addresses refused). These settings are deliberately not editable from the web panel.

## Host names
NaviDock only answers requests addressed to `localhost`, an IP address, or a host name you allow. This blocks DNS-rebinding attacks from other websites. If you open NaviDock by name (for example `navidock.home.lan` or your reverse-proxy domain), list it once:

```sh
NAVIDOCK_ALLOWED_HOSTS=navidock.home.lan,dash.example.com   # or -allowed-hosts
```

Behind a reverse proxy, NaviDock sees the `Host` the proxy sends: with nginx, use `proxy_set_header Host $host;` (or allow the upstream name). Refused names are logged.
