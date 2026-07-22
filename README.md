# caltopo-tracker-sync

Sync a GPS tracker's location to a [CalTopo](https://caltopo.com/) map's live
tracking positioner.

Supported tracker feeds:

* [SPOT](https://www.findmespot.com/) public feeds (findmespot JSON API).
* [Garmin inReach](https://support.garmin.com/en-US/?faq=tdlDCyo1fJ5UxjUbA9rMY8)
  MapShare KML feeds.

One process syncs one feed to one CalTopo device. The tool polls the tracker
feed, and pushes the position to CalTopo whenever the tracker moves (and at
least once per resync interval regardless).

## CalTopo setup

Add a trackable device in CalTopo (see
[team tracking](https://training.caltopo.com/all_users/team-accounts/team-tracking)):

* **Call Sign**: formatted as `{GROUP}-{DEVICE_ID}` (e.g. `SARTRUCKS-14`).
  Choosing a unique `GROUP` helps ensure your reports are not confused with
  another user's.
* The tool reports to `https://caltopo.com/api/v1/position/report/{GROUP}?id={DEVICE_ID}&lat=..&lng=..`.
* Set a label and device colour — this is how the beacon appears on the map.

## Config

Every option can be set with a CLI flag or its environment variable equivalent
(the flag takes precedence). Run with `-help` to list them.

| Flag | Env | Required | Purpose |
|------|-----|----------|---------|
| `-provider` | `PROVIDER` | yes | `spot` or `garmin` |
| `-spot-feed-id` | `SPOT_FEED_ID` | provider=spot | SPOT public feed id |
| `-garmin-feed-url` | `GARMIN_FEED_URL` | provider=garmin | inReach MapShare KML feed URL |
| `-garmin-username` | `GARMIN_FEED_USERNAME` | no | inReach MapShare feed username, if set |
| `-garmin-password` | `GARMIN_FEED_PASSWORD` | no | inReach MapShare feed password, if set |
| `-caltopo-group` | `CALTOPO_GROUP` | yes | CalTopo group |
| `-caltopo-device-id` | `CALTOPO_DEVICE_ID` | yes | CalTopo device id |
| `-poll-interval` | `POLL_INTERVAL` | no | poll interval (default `150s`; SPOT allows ≤1 request per 2.5 min) |
| `-resync-interval` | `RESYNC_INTERVAL` | no | forced update interval (default `30m`) |

### SPOT

`SPOT_FEED_ID` is the id of a public SPOT feed (SPOT refer to the feed as
"XML"; the JSON representation is used).

Example:

```
caltopo-tracker-sync -provider spot \
  -spot-feed-id <FEED_ID> \
  -caltopo-group <GROUP> -caltopo-device-id <DEVICE_ID>
```

### Garmin inReach

`GARMIN_FEED_URL` is the MapShare **KML feed** URL, which is not the same as the
MapShare page URL you share with people. Insert `/Feed/Share/` before the
MapShare name:

```
MapShare page: https://share.garmin.com/<NAME>
KML feed:      https://share.garmin.com/Feed/Share/<NAME>
```

Garmin documents the canonical form as
`https://inreach.garmin.com/feed/share/<ID>`; regional hosts such as
`share.garmin.com` / `eur.explore.garmin.com` also serve it. Use the "Raw KML
Feed" link under **MapShare → Feeds** on the Garmin Explore website (desktop
browser only — the Feeds link is hidden on mobile).

If the feed is protected, set `GARMIN_FEED_USERNAME` and/or
`GARMIN_FEED_PASSWORD`; Garmin states that a feed may carry a username, a
password, or both, sent via basic HTTP authentication over HTTPS.

By default the feed returns only the most recent point, so no date range is
requested; the most recent placemark with a valid position is reported to
CalTopo regardless.

### Garmin gotchas

* **Rate limit.** Garmin documents a maximum of **2000 requests per hour from a
  single IP**, and that exceeding it blocks further polling for an hour. The
  default 150s poll interval is ~24 requests/hour, comfortably inside it, but
  note the limit is per *IP*, so it is shared across every feed polled from one
  host.
* **SOS.** Garmin omits messages sent while a device is in SOS mode from KML
  feeds, so a tracker in an active emergency may stop producing new points.
* **User-Agent.** Garmin serves these feeds behind Cloudflare, which returns
  `403` for the User-Agent `Go-http-client/2.0` — the default Go sends over
  HTTP/2, which is what `net/http` negotiates here. The client therefore sends
  an explicit `User-Agent`. This is not documented by Garmin or Cloudflare; on
  an unexpected status the client logs a truncated response body to make such
  blocks diagnosable.

Example:

```
caltopo-tracker-sync -provider garmin \
  -garmin-feed-url https://share.garmin.com/Feed/Share/<NAME> \
  -garmin-password <PASSWORD> \
  -caltopo-group <GROUP> -caltopo-device-id <DEVICE_ID>
```

## Build & run

```
go build -o /tmp/caltopo-tracker-sync ./cmd/caltopo-tracker-sync
```

A `Dockerfile` is provided for a self-contained `scratch` image.

## Deployment

An example `fly.toml` is provided for deploying to [fly.io](https://fly.io/)'s
free tier (env-var configuration).

## Unsupported (_Contributions welcome..._)

* Private SPOT feeds.
* Syncing multiple feeds from a single process.
