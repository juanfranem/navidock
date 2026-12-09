# Frigate

**Category:** [Smart home and cameras](../integrations.md#smart-home-and-cameras)

The latest detections, camera snapshots and camera and detector stats of your Frigate NVR. Needs Frigate 0.14 or newer. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Frigate events

![The Frigate events card: the latest detections, each with a small picture, what was seen, the camera and when](../../images/cards/frigate.events.png)

`frigate.events`: The latest detections of your Frigate NVR in the last 24 hours: what was seen (person, car… in your language), on which camera and in which zones, and when, with a small thumbnail of each event; the compact style shows how many events there were in the last 24 hours. Optionally limit the card to some cameras and objects (e.g. `front_door`, `person`). ([in the gallery](../cards.md#frigateevents))

### Frigate camera

![The Frigate camera card: the latest picture of one camera, a front yard with a house](../../images/cards/frigate.camera.png)

`frigate.camera`: The latest snapshot of one Frigate camera (its name as in Frigate's config, e.g. `front_door`). Click the snapshot for a **live view**: a dialog with the snapshot refreshed every 2 seconds while it is open and the page is visible, with Pause/Resume. However many people watch, NaviDock fetches at most one snapshot per camera every 2 seconds. Images are fetched by NaviDock and served from its own address, so your browser never needs to reach Frigate; only JPEG, PNG and WebP images up to 2 MiB are shown. ([in the gallery](../cards.md#frigatecamera))

### Frigate stats

![The Frigate stats card: each camera's frame rate in fps, one camera marked unavailable, and each detector's inference speed in ms](../../images/cards/frigate.stats.png)

`frigate.stats`: How your Frigate is doing right now: one row per camera with its frame rate in frames per second (`fps`), then one row per detector with its inference speed in milliseconds (`ms`; lower is faster). A camera that delivers no frames (0 fps, or no figure) is marked unavailable, which usually means its stream is down. The compact style shows how many cameras are delivering frames out of all of them, such as `2/3`. At most 40 cameras and 10 detectors are listed, each sorted by name. Only signed-in users see it, like every Frigate card. A token of a Frigate user with a custom role only sees the cameras that role may view, because Frigate itself answers with those cameras only. ([in the gallery](../cards.md#frigatestats))

## Connect

Add a "Frigate" connection in **Connections** with its address: **port 5000 (e.g. `http://frigate.local:5000`) needs no login but gives full access to Frigate, so keep it inside your home network**; for port 8971 or a proxy that checks a token, also paste a bearer token (see [Connections and secrets](../integrations.md#connections-and-secrets)). See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

For port 8971 or a proxy that checks a token, use the token of a Frigate user with the viewer role. Frigate login tokens expire after `auth.session_length`, 24 hours by default, so replace the token in the connection when it does. Port 5000 needs no login (no token), but gives full access to Frigate.

## Options

### `frigate.events`

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Frigate | required |
| `cameras` | Camera names as in Frigate's config, one per line, up to 10; empty means all cameras | all cameras |
| `labels` | Objects to show, such as `person` or `car`, up to 10; empty means all objects | all objects |
| `limit` | How many events to show | 10 |

### `frigate.camera`

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Frigate | required |
| `camera` | The camera name as in Frigate's config, for example `front_door` | required |

### `frigate.stats`

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Frigate | required |

## Refresh

| Card | Refreshed |
|---|---|
| `frigate.events` | every minute |
| `frigate.stats` | every 30 seconds |
| `frigate.camera` | every 10 minutes for the card's data; the snapshot itself is reloaded every 10 seconds while the page is open, and every 2 seconds in the live view |

## What guests see

Guests must sign in to see these cards: Frigate cards are only shown to signed-in users (everyone while login is off). Guests never see the cards, their cameras or their thumbnails; they show "Sign in to see this card".
