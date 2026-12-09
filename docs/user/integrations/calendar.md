# Calendar (Upcoming events)

**Category:** [News, weather and calendars](../integrations.md#news-weather-and-calendars)

The next events of a calendar you publish as a private iCal (`.ics`) address, as Google Calendar, iCloud, Nextcloud, Outlook and Fastmail offer. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Upcoming events

![The Upcoming events card: a dentist visit today, a birthday tomorrow, a stand-up, a meeting, a school trip and a dinner, each with its place and when](../../images/cards/calendar.events.png)

`calendar.events`: The events of the next days, soonest first. Each row shows the event's title, its place if it has one, and when it starts: the weekday, day, month and hour in your own time zone and language, with "Today" and "Tomorrow" in words. All-day events show only the day, the same day for everyone, and come first on their day. An event that is going on now is listed until it ends. Cancelled events are left out. The compact style shows how many events start today. ([in the gallery](../cards.md#calendarevents))

Events that repeat are listed at each of their dates inside the days shown, at the same local time all year (a 09:00 event stays at 09:00 across clock changes). Descriptions, links, attachments, guests and alarms in the calendar are never read or shown.

#### Several calendars

A card can show up to five calendars at once: choose a Calendar connection in each of **Calendar** and **Calendar 2** to **Calendar 5**. Their events are merged and sorted by time, and the limit applies to the merged list; the same event in two calendars is shown twice. With more than one calendar, each row starts its place with the connection's name ("Family · Main St"); **Hide the calendar name** turns that off. A calendar that cannot be read (no address saved, the address no longer works, or the server does not answer) shows as one warning row at the top with its connection's name, and the other calendars are still shown; the warning rows are not counted in the limit or in today's count. Only when every calendar fails does the card show an error. A connection cannot be chosen twice in one card, and a connection used by a card cannot be removed.

#### Repeating events

These rules are supported:

- **Every day, week, month or year** (`DAILY`, `WEEKLY`, `MONTHLY`, `YEARLY`), with an interval ("every 2 weeks"), a count ("10 times") or an end date, and the week start (`WKST`).
- **Days of the week** on daily and weekly events (every Monday and Wednesday).
- **Days of the month** on monthly events: the 15th, the last day (`-1`), or several days; a day that a month does not have (the 31st) is skipped. Also the position of a weekday: the second Tuesday, the last Friday.
- **Yearly** events on the same date, or in chosen months with one day of the month or a positioned weekday (the fourth Thursday of November). A 29 February event shows only in leap years.
- **Exceptions:** days the series skips (`EXDATE`), and single occurrences that were moved, renamed or cancelled.

Anything else (hourly rules, "the last weekday of the month", a week or day of the year, extra dates, two rules on one event) is not guessed: the event shows only its first date. To keep the work small, at most 500 events are listed from one calendar and a series with an enormous count is read only as far as its first 20 000 steps.

## Connect

Add a "Calendar (iCal address)" connection in **Connections**, give it a name (it tells your calendars apart) and paste the private address of the calendar: See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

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
| `calendar2` | A second Calendar connection (a connection can be chosen once per card) | none |
| `calendar3` | A third Calendar connection | none |
| `calendar4` | A fourth Calendar connection | none |
| `calendar5` | A fifth Calendar connection | none |
| `hideName` | Leave the connection's name out of the place of each event (it is shown when more than one calendar is chosen) | off |
| `days` | How many days ahead to look, 1 to 30 | 7 |
| `limit` | How many events to show, 1 to 30 | 8 |
| `timeZone` | A time zone name such as `Europe/Madrid`; empty uses the server's time zone | the server's |

### Time zone

The calendar says when each event starts, and almost always in which time zone. NaviDock knows the standard time zone names (`Europe/Madrid`, `America/New_York`…) and shows every event at the right moment for whoever looks at the board. What the file cannot say is **when an all-day event starts**, what a time written without a zone means, and **where "today" ends** for the compact style: these use the card's `timeZone`. The server's own time zone is used when it is empty, and a container usually runs in UTC unless you set its `TZ`, so set `timeZone` on the card (or `TZ` on the container) to your own. Windows time zone names, as Outlook writes them (`Romance Standard Time`, `Pacific Standard Time`…), are understood too. An event whose time zone is a name NaviDock does not know is read in the card's time zone.

## Refresh

| Card | Refreshed |
|---|---|
| `calendar.events` | every 15 minutes |

## What guests see

Guests must sign in to see this card: calendar events are only shown to signed-in users (everyone while login is off). Guests never see the events, the calendar's address or the connection; the card shows "Sign in to see this card".
