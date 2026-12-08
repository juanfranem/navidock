# Home Assistant entities

The state of your Home Assistant entities, with a few controls. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Home Assistant entities

![The Home Assistant entities card: five rows, each with an icon, a name and its state, one with an on and off switch](../../images/cards/homeassistant.entities.png)

`homeassistant.entities`: Up to 20 entities of your Home Assistant with their icon, name and state (words such as "Closed" or "Detected" in your language, numbers in your locale with their unit). Type the entity ids on the card (e.g. `sensor.living_room_temperature`, listed in Settings → Entities). The compact style shows the first numeric entity, or the first row. ([in the gallery](../cards.md#homeassistantentities))

**Controls.** Lights, switches, input booleans and fans get an on/off switch, scenes an **Activate**, scripts a **Run** and buttons (and input buttons) a **Press** button; locks, alarms, covers, climate and valves stay read-only, and NaviDock never sends anything but switching one of the card's own entities. This allow-list is fixed: every other domain and service is refused by the server.

- While login is off anyone who can reach NaviDock can use these controls, so **never expose NaviDock to the internet without turning login on** (see [Login](../login.md)); with login on only signed-in users can, never guests.
- Each action is written to the log with who did it, and a card accepts at most one action per second.

## Connect

Add a "Home Assistant" connection in **Connections** with its address (e.g. `http://homeassistant.local:8123`; a sub-path behind a reverse proxy works) and a long-lived access token from your Home Assistant profile → Security. To type the token, see [Connections and secrets](../integrations.md#connections-and-secrets).

## Key permissions

**Use a dedicated Home Assistant user that is not an administrator**: the token can do anything that user can, though NaviDock only uses it to read the card's entities and switch the ones listed under Controls.

## Options

### `homeassistant.entities`

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Home Assistant | required |
| `entities` | Entity ids, one per line, for example `sensor.living_room_temperature`, up to 20 | required |

## Refresh

| Card | Refreshed |
|---|---|
| `homeassistant.entities` | every 15 seconds while the board is open |

## What guests see

Guests see the states, without controls. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
