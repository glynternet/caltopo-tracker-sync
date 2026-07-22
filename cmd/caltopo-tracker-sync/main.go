// Command caltopo-tracker-sync syncs a GPS tracker feed (SPOT or Garmin
// inReach) to a CalTopo map's live tracking positioner.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/glynternet/caltopo-tracker-sync/internal/caltopo"
	"github.com/glynternet/caltopo-tracker-sync/internal/feed"
	"github.com/glynternet/caltopo-tracker-sync/internal/feed/garmin"
	"github.com/glynternet/caltopo-tracker-sync/internal/feed/spot"
	syncpkg "github.com/glynternet/caltopo-tracker-sync/internal/sync"
)

func main() {
	if err := run(); err != nil {
		log.Default().Println(err)
		os.Exit(1)
	}
}

func run() error {
	var (
		providerName = flag.String("provider", os.Getenv("PROVIDER"),
			"feed provider: spot or garmin (required)")
		spotFeedID = flag.String("spot-feed-id", os.Getenv("SPOT_FEED_ID"),
			"SPOT public feed id (required when -provider=spot)")
		garminFeedURL = flag.String("garmin-feed-url", os.Getenv("GARMIN_FEED_URL"),
			"Garmin inReach MapShare KML feed URL (required when -provider=garmin)")
		garminUsername = flag.String("garmin-username", os.Getenv("GARMIN_FEED_USERNAME"),
			"Garmin inReach MapShare feed username (optional)")
		garminPassword = flag.String("garmin-password", os.Getenv("GARMIN_FEED_PASSWORD"),
			"Garmin inReach MapShare feed password (optional)")
		caltopoGroup = flag.String("caltopo-group", os.Getenv("CALTOPO_GROUP"),
			"CalTopo group, part of the call sign {GROUP}-{DEVICE_ID} (required)")
		caltopoDeviceID = flag.String("caltopo-device-id", os.Getenv("CALTOPO_DEVICE_ID"),
			"CalTopo device id (required)")
		pollInterval = flag.Duration("poll-interval", durationEnvOr("POLL_INTERVAL", 150*time.Second),
			"interval between feed polls (SPOT allows at most one request per 2.5 minutes)")
		resyncInterval = flag.Duration("resync-interval", durationEnvOr("RESYNC_INTERVAL", 30*time.Minute),
			"force a CalTopo update at least this often, even without movement")
	)
	flag.Parse()

	if *caltopoGroup == "" {
		return fmt.Errorf("caltopo group must be set (-caltopo-group / CALTOPO_GROUP)")
	}
	if *caltopoDeviceID == "" {
		return fmt.Errorf("caltopo device id must be set (-caltopo-device-id / CALTOPO_DEVICE_ID)")
	}

	client := &http.Client{Timeout: 10 * time.Second}

	var provider feed.Provider
	switch *providerName {
	case "spot":
		if *spotFeedID == "" {
			return fmt.Errorf("spot feed id must be set for provider=spot (-spot-feed-id / SPOT_FEED_ID)")
		}
		provider = spot.New(client, *spotFeedID)
	case "garmin":
		if *garminFeedURL == "" {
			return fmt.Errorf("garmin feed url must be set for provider=garmin (-garmin-feed-url / GARMIN_FEED_URL)")
		}
		provider = garmin.New(client, *garminFeedURL, *garminUsername, *garminPassword)
	case "":
		return fmt.Errorf("provider must be set (-provider / PROVIDER): spot or garmin")
	default:
		return fmt.Errorf("unknown provider %q: must be spot or garmin", *providerName)
	}

	reporter := caltopo.New(client, *caltopoGroup, *caltopoDeviceID)
	syncer := syncpkg.New(provider, reporter, *resyncInterval)

	log.Default().Printf("Starting syncer for provider %q...", provider.Name())
	for {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		pos, meta, err := syncer.Sync(ctx)
		cancel()
		switch {
		case err != nil:
			log.Default().Printf("Error syncing most recent position: %v", err)
		case meta.Updated:
			log.Default().Printf("Position updated (%s): %+v", meta.Reason, pos)
		default:
			log.Default().Printf("Sync skipped (%s): %+v", meta.Reason, pos)
		}
		sleepDur := *pollInterval - time.Since(start)
		if sleepDur > 0 {
			log.Default().Printf("Sleeping for %s", sleepDur)
			time.Sleep(sleepDur)
		}
	}
}

// durationEnvOr returns the duration parsed from the named environment variable,
// or def when the variable is unset, empty or unparseable.
func durationEnvOr(key string, def time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		log.Default().Printf("invalid %s %q, using default %s: %v", key, v, def, err)
		return def
	}
	return d
}
