// Package builtin lists the integrations compiled into NaviDock.
package builtin

import (
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/adguard"
	"github.com/juanfranem/navidock/internal/integration/aemet"
	"github.com/juanfranem/navidock/internal/integration/agenda"
	"github.com/juanfranem/navidock/internal/integration/arrupcoming"
	"github.com/juanfranem/navidock/internal/integration/audiobookshelf"
	"github.com/juanfranem/navidock/internal/integration/bazarr"
	"github.com/juanfranem/navidock/internal/integration/beszel"
	"github.com/juanfranem/navidock/internal/integration/calendar"
	"github.com/juanfranem/navidock/internal/integration/deluge"
	"github.com/juanfranem/navidock/internal/integration/dnssummary"
	"github.com/juanfranem/navidock/internal/integration/docker"
	"github.com/juanfranem/navidock/internal/integration/downloadqueue"
	"github.com/juanfranem/navidock/internal/integration/emby"
	"github.com/juanfranem/navidock/internal/integration/frigate"
	"github.com/juanfranem/navidock/internal/integration/gatus"
	"github.com/juanfranem/navidock/internal/integration/github"
	"github.com/juanfranem/navidock/internal/integration/glances"
	"github.com/juanfranem/navidock/internal/integration/gotify"
	"github.com/juanfranem/navidock/internal/integration/healthchecks"
	"github.com/juanfranem/navidock/internal/integration/homeassistant"
	"github.com/juanfranem/navidock/internal/integration/images"
	"github.com/juanfranem/navidock/internal/integration/immich"
	"github.com/juanfranem/navidock/internal/integration/jackett"
	"github.com/juanfranem/navidock/internal/integration/jellyfin"
	"github.com/juanfranem/navidock/internal/integration/lidarr"
	"github.com/juanfranem/navidock/internal/integration/navidrome"
	"github.com/juanfranem/navidock/internal/integration/news"
	"github.com/juanfranem/navidock/internal/integration/nextcloud"
	"github.com/juanfranem/navidock/internal/integration/nowplayingcard"
	"github.com/juanfranem/navidock/internal/integration/ntfy"
	"github.com/juanfranem/navidock/internal/integration/nzbget"
	"github.com/juanfranem/navidock/internal/integration/openmediavault"
	"github.com/juanfranem/navidock/internal/integration/openmeteo"
	"github.com/juanfranem/navidock/internal/integration/opnsense"
	"github.com/juanfranem/navidock/internal/integration/paperless"
	"github.com/juanfranem/navidock/internal/integration/peanut"
	"github.com/juanfranem/navidock/internal/integration/pihole"
	"github.com/juanfranem/navidock/internal/integration/plex"
	"github.com/juanfranem/navidock/internal/integration/portainer"
	"github.com/juanfranem/navidock/internal/integration/prowlarr"
	"github.com/juanfranem/navidock/internal/integration/proxmox"
	"github.com/juanfranem/navidock/internal/integration/qbittorrent"
	"github.com/juanfranem/navidock/internal/integration/radarr"
	"github.com/juanfranem/navidock/internal/integration/sabnzbd"
	"github.com/juanfranem/navidock/internal/integration/scrutiny"
	"github.com/juanfranem/navidock/internal/integration/seerr"
	"github.com/juanfranem/navidock/internal/integration/sonarr"
	"github.com/juanfranem/navidock/internal/integration/speedtest"
	"github.com/juanfranem/navidock/internal/integration/synology"
	"github.com/juanfranem/navidock/internal/integration/tautulli"
	"github.com/juanfranem/navidock/internal/integration/tdarr"
	"github.com/juanfranem/navidock/internal/integration/technitium"
	"github.com/juanfranem/navidock/internal/integration/traefik"
	"github.com/juanfranem/navidock/internal/integration/transmission"
	"github.com/juanfranem/navidock/internal/integration/truenas"
	"github.com/juanfranem/navidock/internal/integration/unifi"
	"github.com/juanfranem/navidock/internal/integration/unraid"
	"github.com/juanfranem/navidock/internal/integration/uptimekuma"
	"github.com/juanfranem/navidock/internal/integration/wud"
	"github.com/juanfranem/navidock/internal/integration/youtube"
)

// All returns every built-in integration. Adding one is a package under
// internal/integration plus an entry here (ADR 0014).
func All() []integration.Integration {
	return []integration.Integration{news.New(), aemet.New(), openmeteo.New(), github.New(), images.New(), jellyfin.New(), youtube.New(), unraid.New(),
		sonarr.New(), homeassistant.New(),
		radarr.New(), lidarr.New(),
		prowlarr.New(), bazarr.New(),
		frigate.New(), immich.New(), paperless.New(), nextcloud.New(), speedtest.New(), qbittorrent.New(),
		arrupcoming.New(), seerr.New(),
		tautulli.New(),
		proxmox.New(), portainer.New(),
		plex.New(), emby.New(),
		audiobookshelf.New(), navidrome.New(), jackett.New(), tdarr.New(),
		ntfy.New(), gotify.New(),
		gatus.New(), healthchecks.New(), beszel.New(), peanut.New(), truenas.New(),
		transmission.New(), sabnzbd.New(), nzbget.New(), deluge.New(), downloadqueue.New(),
		pihole.New(),
		synology.New(), openmediavault.New(),
		docker.New(),
		adguard.New(), technitium.New(), dnssummary.New(),
		uptimekuma.New(), glances.New(),
		calendar.New(), agenda.New(),
		nowplayingcard.New(),
		scrutiny.New(),
		wud.New(),
		unifi.New(),
		opnsense.New(),
		traefik.New(),
	}
}
