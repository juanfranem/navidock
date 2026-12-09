package unraid

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/juanfranem/navidock/internal/integration"
)

// The constant read queries of the notifications card (M13b2, ADR 0041): one
// per `show` value, no variables and no text from the card's options. The list
// is asked for with the card's largest limit and cut locally.
const (
	notificationsQuery = `query { notifications { overview { unread { info warning alert total } } ` +
		`list(filter: { type: UNREAD, offset: 0, limit: 20 }) { id title subject description importance timestamp } } }`
	warningsQuery = `query { notifications { overview { unread { warning alert } } ` +
		`warningsAndAlerts { id title subject description importance timestamp } } }`
)

const (
	showAll, showWarnings = "all", "warnings"
	defaultLimit          = 10
	maxLimit              = 20

	maxNotificationTitle   = 300
	maxNotificationSource  = 100
	maxNotificationSummary = 500
)

type notificationOptions struct {
	Show  string `json:"show"`
	Limit *int   `json:"limit"`
}

// notification is one entry of the answer (schema: Notification).
type notification struct {
	Title       string `json:"title"`
	Subject     string `json:"subject"`
	Description string `json:"description"`
	Importance  string `json:"importance"`
	Timestamp   string `json:"timestamp"`
}

// notificationsData is the part of the answer this file reads (schema:
// Notifications, NotificationOverview, NotificationCounts).
type notificationsData struct {
	Notifications *struct {
		Overview          *notificationOverview `json:"overview"`
		List              *[]notification       `json:"list"`
		WarningsAndAlerts *[]notification       `json:"warningsAndAlerts"`
	} `json:"notifications"`
}

type notificationOverview struct {
	Unread *struct {
		Total   *int64 `json:"total"`
		Warning *int64 `json:"warning"`
		Alert   *int64 `json:"alert"`
	} `json:"unread"`
}

// notificationLevels maps NotificationImportance onto the list levels.
var notificationLevels = map[string]string{"INFO": "info", "WARNING": "warning", "ALERT": "error"}

// notificationsOptions reads and checks the card's options; anything else
// than the two documented values is not_configured, so no option can change
// what is sent.
func notificationsOptions(raw json.RawMessage) (show string, limit int, err error) {
	o := notificationOptions{Show: showAll}
	if err := json.Unmarshal(raw, &o); err != nil {
		return "", 0, err
	}
	if o.Show == "" {
		o.Show = showAll
	}
	limit = defaultLimit
	if o.Limit != nil {
		limit = *o.Limit
	}
	if o.Show != showAll && o.Show != showWarnings || limit < 1 || limit > maxLimit {
		return "", 0, errors.New("bad notifications options")
	}
	return o.Show, limit, nil
}

// fetchNotifications is the `unraid.notifications` card: the unread
// notifications, newest first, with their importance as the level; the stat
// is the unread count. It is a private card type (ADR 0065): the host never
// calls it for a guest.
func fetchNotifications(ctx context.Context, env integration.Env, base *url.URL, card integration.Card) (integration.Value, error) {
	show, limit, err := notificationsOptions(card.Options)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	q := notificationsQuery
	if show == showWarnings {
		q = warningsQuery
	}
	var data notificationsData
	usable := func() bool {
		n := data.Notifications
		if n == nil {
			return false
		}
		if show == showWarnings {
			return n.WarningsAndAlerts != nil
		}
		return n.List != nil
	}
	if err := query(ctx, env, base, q, &data, permNotifications, usable); err != nil {
		return integration.Value{}, err
	}
	n := data.Notifications
	list := n.List
	if show == showWarnings {
		list = n.WarningsAndAlerts
	}
	out, err := json.Marshal(struct {
		Items []map[string]string `json:"items"`
	}{notificationItems(*list, limit)})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: out, Stat: unreadStat(n.Overview, show)}, nil
}

// unreadStat is the unread count: the total, or warnings plus alerts; nil when
// the answer lacks the counts.
func unreadStat(o *notificationOverview, show string) *integration.Stat {
	if o == nil || o.Unread == nil {
		return nil
	}
	u := o.Unread
	count := u.Total
	if show == showWarnings {
		if u.Warning == nil || u.Alert == nil || *u.Warning < 0 || *u.Alert < 0 {
			return nil
		}
		sum := *u.Warning + *u.Alert
		count = &sum
	}
	if count == nil || *count < 0 {
		return nil
	}
	return &integration.Stat{Value: strconv.FormatInt(*count, 10)}
}

type datedItem struct {
	at   time.Time
	item map[string]string
}

// notificationItems maps the notifications onto `list` items, newest first
// (undated last, upstream order among equals), cut to limit. Every upstream
// text is cleaned and capped here; it is shown as text only.
func notificationItems(in []notification, limit int) []map[string]string {
	items := make([]datedItem, 0, len(in))
	for _, n := range in {
		title := plain(n.Title, maxNotificationTitle)
		item := map[string]string{"title": plain(n.Subject, maxNotificationTitle)}
		if item["title"] == "" {
			item["title"] = title
		} else if title != "" && title != item["title"] {
			if s := plain(n.Title, maxNotificationSource); s != "" {
				item["source"] = s
			}
		}
		if item["title"] == "" {
			continue
		}
		if s := plain(n.Description, maxNotificationSummary); s != "" {
			item["summary"] = s
		}
		var at time.Time
		if t, err := time.Parse(time.RFC3339, n.Timestamp); err == nil {
			at = t
			item["time"] = t.UTC().Format(time.RFC3339)
		}
		if l := notificationLevels[n.Importance]; l != "" {
			item["level"] = l
		}
		items = append(items, datedItem{at, item})
	}
	slices.SortStableFunc(items, func(a, b datedItem) int {
		switch {
		case a.at.IsZero() && b.at.IsZero():
			return 0
		case a.at.IsZero():
			return 1
		case b.at.IsZero():
			return -1
		}
		return b.at.Compare(a.at)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	out := make([]map[string]string, len(items))
	for i, it := range items {
		out[i] = it.item
	}
	return out
}

// plain is s as plain text: control characters other than newlines and the
// direction overrides removed, trimmed and cut to maxRunes characters. The
// host cleans every value again (integration.CheckValue).
func plain(s string, maxRunes int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > maxRunes {
		s = strings.TrimSpace(string(r[:maxRunes]))
	}
	return s
}
