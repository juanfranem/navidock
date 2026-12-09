# Views gallery

A plugin card is drawn by one of NaviDock's own views: you choose a `view` in the card, and the card's `data` mapping fills it. This page shows every view a plugin can use, with a picture and the JSON value that produced the picture. The JSON is what your mapping must end up with after it has run on the service's answer ([Mapping](README.md#mapping)); the pictures are drawn from exactly these values.

NaviDock cleans every value before showing it: texts are cut to their lengths and lose control characters, addresses must be `http` or `https`, times must be RFC 3339, and anything outside a view's vocabulary is dropped or makes the whole value `invalid_value`. Every key and limit is in the [reference](reference.md#views). A plugin cannot change how a view looks: it brings data, not markup, styles or images. The `image` view and the `posters` view, and the `image` of an item, are for built-in integrations only, because they show pictures NaviDock fetches for the card itself.

Each view can also fill the compact **Glance** style when the card sets `"stat": true` ([The stat](README.md#the-stat)).

- [`list`](#list) · [`forecast`](#forecast) · [`progress`](#progress) · [`counts`](#counts) · [`gauge`](#gauge) · [`chart`](#chart)

## `list`

![The list view: four rows, each with a title, its source and how long ago it happened; two rows carry a warning and an error mark](../images/views/list.png)

Rows with a title, and optionally a link, a source, a time, a summary and a level mark. Use it for news, releases, alerts and search results.

```json
{
	"data": {
		"items": [
			{
				"title": "Version 2.4 is out",
				"url": "https://example.com/releases/2.4",
				"source": "Releases",
				"time": "2026-12-07T09:35:00Z",
				"summary": "Faster start-up and a new dark theme."
			},
			{
				"title": "Scheduled maintenance tonight",
				"source": "Status",
				"time": "2026-12-07T08:00:00Z",
				"level": "warning"
			},
			{
				"title": "Backup failed on the second try",
				"source": "Backups",
				"time": "2026-12-07T05:00:00Z",
				"level": "error"
			},
			{
				"title": "All services are running",
				"source": "Status",
				"time": "2026-12-06T22:00:00Z",
				"level": "info"
			}
		]
	}
}
```

Limits: up to 50 rows; `title` is required and up to 300 characters, `source` up to 100, `summary` up to 500. `level` is `info`, `warning` or `error`. A row without a title is skipped. A row with a `url` is a link; the time is shown as "25 minutes ago" in the reader's language.

## `forecast`

![The forecast view: four days, each with a weather icon, the highest and lowest temperature and the chance of rain](../images/views/forecast.png)

A place and a few days of weather. Use it for any weather or tide forecast.

```json
{
	"data": {
		"place": "Madrid",
		"issuedAt": "2026-12-07T09:00:00Z",
		"days": [
			{ "date": "2026-12-07", "condition": "partly-cloudy", "min": 4, "max": 13, "precipProb": 10 },
			{ "date": "2026-12-08", "condition": "clear", "min": 2, "max": 12, "precipProb": 0 },
			{ "date": "2026-12-09", "condition": "rain", "min": 5, "max": 10, "precipProb": 80 },
			{ "date": "2026-12-10", "condition": "cloudy", "min": 6, "max": 11, "precipProb": 30 }
		]
	}
}
```

Limits: up to 7 days; each needs `date` (`YYYY-MM-DD`), `condition`, and `min` and `max` in whole degrees Celsius; `precipProb` (0 to 100) is optional. `condition` must be one of NaviDock's conditions (`clear`, `partly-cloudy`, `cloudy`, `overcast`, `fog`, `drizzle`, `rain`, `showers`, `thunderstorm`, `snow`, `sleet`, `hail`, `windy`, `unknown`); map the service's codes onto them with `map`. `place` is up to 100 characters.

## `progress`

![The progress view: four jobs, each with a state icon, a subtitle and a progress bar; the first one says when it ends](../images/views/progress.png)

Rows with a progress bar and a state. Use it for downloads, backups, imports and other jobs.

```json
{
	"data": {
		"items": [
			{
				"title": "Holiday photos",
				"subtitle": "Backup to the NAS",
				"state": "active",
				"progress": 64,
				"eta": "2026-12-07T10:12:00Z"
			},
			{
				"title": "Documents",
				"subtitle": "Backup to the cloud",
				"state": "paused",
				"progress": 30
			},
			{
				"title": "Music library",
				"subtitle": "Waiting for a free slot",
				"state": "queued"
			},
			{
				"title": "Old archive",
				"subtitle": "Finished this morning",
				"state": "done",
				"progress": 100
			}
		]
	}
}
```

Limits: up to 50 rows; `title` is required and up to 300 characters, `subtitle` up to 300, `summary` up to 500. `progress` is a whole number from 0 to 100 and `eta` is the time the job should end; both are optional. `state` is `active`, `paused`, `queued`, `warning`, `error` or `done`.

## `counts`

![The counts view: four tiles, each with a big number and a label](../images/views/counts.png)

A few big numbers with a label. Use it for totals per library, per state or per type.

```json
{
	"data": {
		"items": [
			{ "value": 128, "label": "Movies" },
			{ "value": 42, "label": "Series" },
			{ "value": 560, "label": "Albums" },
			{ "value": 7, "label": "Playlists" }
		]
	}
}
```

Limits: up to 20 tiles; `value` is a whole number of 0 or more and is required. Give the text as `label`, or as `labelKey`, a key of your own `i18n` so it is translated; never both. The example uses `label` because a `labelKey` needs the plugin's texts to show.

## `gauge`

![The gauge view: four round meters, each with a ring, a text in the middle and a label; the memory and disk rings carry a warning and an error mark](../images/views/gauge.png)

Round meters. Use it for how full or how busy something is: CPU, memory, a disk, a blocked-requests rate. Available from NaviDock 1.2.0.

```json
{
	"data": {
		"items": [
			{ "label": "CPU", "percent": 37 },
			{ "label": "Memory", "percent": 82, "value": 13.1, "unit": "GB", "level": "warning" },
			{ "label": "Disk", "percent": 97, "level": "error" },
			{ "label": "Network", "percent": 12, "value": 4.2, "unit": "MB/s" }
		]
	}
}
```

Limits: up to 8 meters; `percent` is a whole number from 0 to 100 and is required, and a number outside that range makes the whole value `invalid_value`. Give the name as `label` (up to 100 characters), or as `labelKey`, a key of your own `i18n`; never both. `value` is an optional number shown in the middle instead of the percentage, with `unit` (up to 16 characters). `level` is `info`, `warning` or `error` and colours the ring; NaviDock never works it out from `percent`, so map it yourself.

## `chart`

![The chart view: one small line of room temperature over two hours, broken where a reading is missing, with the last value beside its name](../images/views/chart.png)

One small history line with its last value. Use it when the service already returns its history, as readings with times; a plugin cannot record readings itself. Available from NaviDock 1.2.0.

```json
{
	"data": {
		"series": [
			{
				"label": "Living room",
				"unit": "°C",
				"points": [
					{ "t": "2026-12-07T08:00:00Z", "v": 18.5 },
					{ "t": "2026-12-07T08:10:00Z", "v": 18.8 },
					{ "t": "2026-12-07T08:20:00Z", "v": 19.4 },
					{ "t": "2026-12-07T08:30:00Z", "v": 20.1 },
					{ "t": "2026-12-07T08:40:00Z", "v": 21.0 },
					{ "t": "2026-12-07T08:50:00Z", "v": 22.3 },
					{ "t": "2026-12-07T09:00:00Z", "v": null },
					{ "t": "2026-12-07T09:10:00Z", "v": 22.0 },
					{ "t": "2026-12-07T09:20:00Z", "v": 21.4 },
					{ "t": "2026-12-07T09:30:00Z", "v": 20.9 },
					{ "t": "2026-12-07T09:40:00Z", "v": 21.2 },
					{ "t": "2026-12-07T09:50:00Z", "v": 21.9 }
				]
			}
		]
	}
}
```

This is the value the host shows; a plugin maps one line with flat `label`, `unit`, `min`, `max` and a `points` array (each with `t` and `v`), and NaviDock wraps it as one series. Limits: up to 150 points, of a longer history the last ones are kept; a point without `t` or `v` is skipped, and a plugin cannot mark holes (the `null` above is what a built-in integration may send). `min` and `max` fix the scale when both are given and `min` is lower; without them the line uses the range of the data. The line follows time, so uneven readings are drawn as they were.
