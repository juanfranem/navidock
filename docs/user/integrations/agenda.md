# Agenda (calendar, Sonarr, Radarr, Lidarr, Home Assistant)

**Category:** [News, weather and calendars](../integrations.md#news-weather-and-calendars)

One list of what is coming up, from a calendar you publish as an iCal address, your Sonarr, Radarr and Lidarr releases, and Home Assistant calendars, all together. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Agenda (calendar, Sonarr, Radarr, Lidarr, Home Assistant)

![The Agenda card: a dentist visit, a new episode, a film release and a bin day from four sources in one list, each row saying where it comes from](../../images/cards/agenda.events.png)

`agenda.events`: The events of the next days from every source you choose, soonest first, cut to 1–50 items (default 10). Each row starts its second line with where it comes from: the name of your Calendar connection and the event's place ("Family · Clinic"), "Sonarr · S02E06 · Show", "Radarr", "Lidarr · Artist", or "Home Assistant" and the place. All-day events show only the day, the same day for everyone. The number counts the events in the days shown. ([in the gallery](../cards.md#agendaevents))

If a source does not answer (the server is down, the key, token or address was rejected or is missing), the card still shows the others and puts one row at the top for it, such as "Sonarr did not answer" or "Home Assistant: check the access token", and it is tried again at the next refresh. Only when every source you chose fails does the card show an error. Those rows are not counted in the item limit.

The sources are read exactly as their own cards read them: see [Calendar](calendar.md) for repeating events and time zones, [Sonarr](sonarr.md), [Radarr](radarr.md) and [Lidarr](lidarr.md) for the releases they list, and [Home Assistant](homeassistant.md) for the connection. A card takes one iCal address; to show several, use the Calendar card, or add a second Agenda card.

## Connect

No connection needed of its own: the card uses the connections you already saved for [Calendar](calendar.md), [Sonarr](sonarr.md), [Radarr](radarr.md), [Lidarr](lidarr.md) and [Home Assistant](homeassistant.md). Its form has one choice per source, each listing the connections of that kind (**Manage connections** opens the dialog); leave a source on **Not used** to skip it, and choose at least one. When you choose Home Assistant, also type the calendar entity ids to read, such as `calendar.family` (Settings → Entities in Home Assistant). Removing a connection that an Agenda card uses is refused until you change the card.

## Key permissions

NaviDock only sends read requests and does not check what the credentials allow. Each source is asked with its own address and its own key, token or secret address: a credential is only ever sent to the address it was saved for, and never to another source. For Home Assistant the token needs to read the calendar entities you list (`GET /api/calendars/<entity>`).

## Options

### `agenda.events`

| Option | Meaning | Default |
|---|---|---|
| `calendar` | Your Calendar (iCal address) connection, or "Not used" | not used |
| `sonarr` | The Sonarr server to read, or "Not used" | not used |
| `radarr` | The Radarr server to read, or "Not used" | not used |
| `lidarr` | The Lidarr server to read, or "Not used" | not used |
| `homeassistant` | The Home Assistant to read, or "Not used" | not used |
| `haCalendars` | The Home Assistant calendar entity ids, up to 10 (needed with `homeassistant`) | none |
| `days` | How many days ahead to look, 1 to 30 | 7 |
| `limit` | How many items to show, 1 to 50 | 10 |
| `timeZone` | A time zone name such as `Europe/Madrid`; empty uses the server's time zone | the server's |

At least one of `calendar`, `sonarr`, `radarr`, `lidarr` and `homeassistant` must be chosen.

## Refresh

| Card | Refreshed |
|---|---|
| `agenda.events` | every 10 minutes |

## What guests see

Guests must sign in to see this card: it shows your calendar events, so it is hidden from guests (see [Connections and secrets](../integrations.md#connections-and-secrets)).
