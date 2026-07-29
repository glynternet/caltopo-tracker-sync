# caltopo-tracker-sync

Syncs a single GPS tracker feed (SPOT or Garmin inReach) to a CalTopo map's
live tracking positioner. See `README.md` for usage and provider details.

## Maintenance notes

- When the feature set changes (e.g. adding, removing or renaming a feed
  provider, or changing what the tool does), update the outward-facing
  descriptions to match — they drift silently otherwise:
  - the GitHub repo **description** and **topics**
    (`gh repo edit glynternet/caltopo-tracker-sync --description ... --add-topic ...`),
  - `README.md`,
  - the package/command doc comments.
- Adding a new feed provider means implementing `feed.Provider`
  (`internal/feed/feed.go`) under `internal/feed/<name>/` and wiring it into the
  `-provider` switch in `cmd/caltopo-tracker-sync/main.go`.
