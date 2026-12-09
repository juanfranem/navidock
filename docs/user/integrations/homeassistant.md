# Home Assistant

The state of your Home Assistant entities, with a few controls, and the picture of your cameras. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Home Assistant entities

![The Home Assistant entities card: five rows, each with an icon, a name and its state, one with an on and off switch](../../images/cards/homeassistant.entities.png)

`homeassistant.entities`: Up to 20 entities of your Home Assistant with their icon, name and state (words such as "Closed" or "Detected" in your language, numbers in your locale with their unit). Type the entity ids on the card (e.g. `sensor.living_room_temperature`, listed in Settings → Entities). The compact style shows the first numeric entity, or the first row. ([in the gallery](../cards.md#homeassistantentities))

**Controls.** Lights, switches, input booleans and fans get an on/off switch, scenes an **Activate**, scripts a **Run** and buttons (and input buttons) a **Press** button; locks, alarms, covers, climate and valves stay read-only, and NaviDock never sends anything but switching one of the card's own entities. This allow-list is fixed: every other domain and service is refused by the server.

- While login is off anyone who can reach NaviDock can use these controls, so **never expose NaviDock to the internet without turning login on** (see [Login](../login.md)); with login on only signed-in users can, never guests.
- Each action is written to the log with who did it, and a card accepts at most one action per second.

### Home Assistant camera

![The Home Assistant camera card: the latest picture of one camera, a front yard with a house](../../images/cards/homeassistant.camera.png)

`homeassistant.camera`: The latest snapshot of one camera of your Home Assistant, named by its entity id (e.g. `camera.front_door`). Only signed-in users see it (everyone while login is off). The snapshot is fetched by NaviDock, scaled by Home Assistant to 854 × 480 when it is a JPEG, and served from NaviDock's own address, so your browser never needs to reach Home Assistant and never sees the token; only JPEG, PNG and WebP images up to 2 MiB are shown. It is a still picture, not a video stream, and it is reloaded every 10 seconds while the page is visible. Click it for a larger view that asks for a new picture every 2 seconds; NaviDock gets one from Home Assistant at most every 5 seconds, however many people watch. A camera that is off or too slow to answer shows "Image not available". ([in the gallery](../cards.md#homeassistantcamera))

## Connect

Add a "Home Assistant" connection in **Connections** with its address (e.g. `http://homeassistant.local:8123`; a sub-path behind a reverse proxy works) and a long-lived access token from your Home Assistant profile → Security. To type the token, see [Connections and secrets](../integrations.md#connections-and-secrets).

## Key permissions

**Use a dedicated Home Assistant user that is not an administrator**: the token can do anything that user can, though NaviDock only uses it to read the card's entities, switch the ones listed under Controls and fetch the snapshot of the camera on a camera card. Camera snapshots need the Home Assistant user to be allowed to see that camera.

## Options

### `homeassistant.entities`

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Home Assistant | required |
| `entities` | Entity ids, one per line, for example `sensor.living_room_temperature`, up to 20 | required |

### `homeassistant.camera`

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Home Assistant | required |
| `entity` | The camera's entity id, for example `camera.front_door`; it must start with `camera.` | required |

## Refresh

| Card | Refreshed |
|---|---|
| `homeassistant.entities` | every 15 seconds while the board is open |
| `homeassistant.camera` | every 10 minutes for the card's data; the snapshot itself is reloaded every 10 seconds while the page is visible |

## What guests see

Guests see the states of the entities card, without controls. The camera card is for signed-in users only: it shows "Sign in to see this card" to guests, who never get the camera's name, its entity id or its picture. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
