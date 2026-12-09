# Calendar (Upcoming events)

The next events of a calendar you publish as a private iCal (`.ics`) address, as Google Calendar, iCloud, Nextcloud, Outlook and Fastmail offer. Add its card in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Upcoming events

![The Upcoming events card: a dentist visit today, a birthday tomorrow, a stand-up, a meeting, a school trip and a dinner, each with its place and when](../../images/cards/calendar.events.png)

`calendar.events`: The events of the next days, soonest first. Each row shows the event's title, its place if it has one, and when it starts: the weekday, day, month and hour in your own time zone and language, with "Today" and "Tomorrow" in words. All-day events show only the day, the same day for everyone, and come first on their day. An event that is going on now is listed until it ends. Cancelled events are left out. The compact style shows how many events start today. ([in the gallery](../cards.md#calendarevents))

Only single events are read in this version: an event that repeats (every week, every month…) is shown once, at its first date, and so it does not appear once that date is past. Descriptions, links, attachments, guests and alarms in the calendar are never read or shown.

## Connect

Add a "Calendar (iCal address)" connection in **Connections**, give it a name (it tells your calendars apart) and paste the private address of the calendar:

- **Google Calendar:** the calendar's settings, under "Integrate calendar", have a "Secret address in iCal format".
- **iCloud:** share the calendar as a public calendar and copy its link (a `webcal://` address is fine).
- **Nextcloud:** the calendar's share link, in the format that ends in `.ics` or `?export`.
- **Outlook.com:** publish the calendar in its settings and copy the ICS link.

Each service words this its own way and changes it now and then: look for a private or secret address in iCal or ICS format.

The address is a secret, like a key: anyone who has it can read the calendar. It is typed once, kept in `secrets.json` in the data directory, never shown again, never in `config.json` or an export, and never sent to your browser, only fetched by NaviDock's server. After saving, the connection shows **Saved · Replace · Remove**. **Test** reads the address and says whether it is a calendar. `webcal://` addresses are read as `https://`. An address that starts with `http://` is fetched unencrypted, and the form warns about it. NaviDock follows up to 3 redirects, never goes from https to http, and does not send any other header than its own user agent.

Addresses that need a user name and a password are not supported, only the private address.

If the calendar shows the wrong hours, see **Time zone** below.

## Key permissions

None: the private address already carries the permission to read the calendar. If someone else got it, create a new secret address in your calendar's settings (that stops the old one working) and use **Replace**.

## Options

### `calendar.events`

| Option | Meaning | Default |
|---|---|---|
| `calendar` | Your Calendar connection | required |
| `days` | How many days ahead to look, 1 to 30 | 7 |
| `limit` | How many events to show, 1 to 30 | 8 |
| `timeZone` | A time zone name such as `Europe/Madrid`; empty uses the server's time zone | the server's |

### Time zone

The calendar says when each event starts, and almost always in which time zone. NaviDock knows the standard time zone names (`Europe/Madrid`, `America/New_York`…) and shows every event at the right moment for whoever looks at the board. What the file cannot say is **when an all-day event starts**, what a time written without a zone means, and **where "today" ends** for the compact style: these use the card's `timeZone`. The server's own time zone is used when it is empty, and a container usually runs in UTC unless you set its `TZ`, so set `timeZone` on the card (or `TZ` on the container) to your own. An event whose time zone is a name NaviDock does not know (some Outlook calendars use Windows names) is read in the card's time zone too.

## Refresh

| Card | Refreshed |
|---|---|
| `calendar.events` | every 15 minutes |

## What guests see

Guests must sign in to see this card: calendar events are only shown to signed-in users (everyone while login is off). Guests never see the events, the calendar's address or the connection; the card shows "Sign in to see this card".
