package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

const (
	envKeySpotFeedID = "SPOT_FEED_ID"
	spotFeedFormat   = "https://api.findmespot.com/spot-main-web/consumer/rest-api/2.0/public/feed/%s/latest.json"

	envKeyCaltopoGroup    = "CALTOPO_GROUP"
	envKeyCaltopoDeviceID = "CALTOPO_DEVICE_ID"
	caltopoUpdateURL      = `https://caltopo.com/api/v1/position/report/%s?id=%s&lat=%f&lng=%f`

	// pollInterval is the interval at which SPOT API will be polled, their docs request to not do more than once every 2.5 minutes
	pollInterval = 150 * time.Second
	// resyncInteral, currently not used for scheduling, just will force update to happen on a poll interval ticker if the resyncInterval has passed.
	resyncInterval = 30 * time.Minute
)

func main() {
	var spotFeedID, caltopoGroup, caltopoDeviceID string
	for _, env := range []struct {
		val *string
		key string
	}{{
		val: &spotFeedID,
		key: envKeySpotFeedID,
	}, {
		val: &caltopoGroup,
		key: envKeyCaltopoGroup,
	}, {
		val: &caltopoDeviceID,
		key: envKeyCaltopoDeviceID,
	}} {
		val, ok := os.LookupEnv(env.key)
		if !ok {
			log.Default().Println(env.key + " must be set")
			os.Exit(3)
		}
		if val == "" {
			log.Default().Println(env.key + " is present but empty")
			os.Exit(3)
		}
		*env.val = val
	}
	client := http.Client{
		Timeout: 10 * time.Second,
	}
	sync := syncer(client, spotFeedID, caltopoGroup, caltopoDeviceID, resyncInterval)
	log.Default().Println("Starting syncer...")
	for {
		start := time.Now()
		if pos, syncMeta, err := sync(); err != nil {
			log.Default().Printf("Error syncing most recent position: %v", err)
		} else if syncMeta.updated {
			log.Default().Printf("Position updated (%s): %+v", syncMeta.reason, pos)
		} else {
			log.Default().Printf("Sync skipped (%s): %+v", syncMeta.reason, pos)
		}
		sleepDur := pollInterval - time.Since(start)
		log.Default().Printf("Sleeping for %s", sleepDur)
		time.Sleep(sleepDur)
	}
}

func syncer(client http.Client, spotFeedID string, calTopoGroup string, calTopoDeviceID string, resyncPeriod time.Duration) func() (position, syncMeta, error) {
	var prevUpdate time.Time
	var prevPos position
	spotFeedURL := fmt.Sprintf(spotFeedFormat, spotFeedID)
	fmt.Println(spotFeedURL)

	return func() (position, syncMeta, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		pos, err := latestSpotPosition(ctx, client, spotFeedURL)
		if err != nil {
			return position{}, syncMeta{}, fmt.Errorf("getting latest spot position: %w", err)
		}
		var reason string
		switch {
		case prevUpdate.IsZero():
			reason = "initial sync"
		case time.Since(prevUpdate) > resyncPeriod:
			reason = "resync period elapsed"
		case pos == prevPos:
			return pos, syncMeta{reason: "no movement", updated: false}, nil
		default:
			reason = "tracker moved"
		}
		if err := updateCaltopo(ctx, client, calTopoGroup, calTopoDeviceID, pos); err != nil {
			return position{}, syncMeta{}, fmt.Errorf("updating caltopo position (%s): %w", reason, err)
		}
		// only update prev position if we know it got to caltopo
		prevUpdate = time.Now()
		prevPos = pos
		return pos, syncMeta{reason: reason, updated: true}, nil
	}
}

func latestSpotPosition(ctx context.Context, client http.Client, url string) (position, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return position{}, fmt.Errorf("creating request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return position{}, fmt.Errorf("requesting spot report: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return position{}, fmt.Errorf("unexpected error code: %d", resp.StatusCode)
	}
	var report struct {
		Response struct {
			Feed struct {
				Messages struct {
					Message position `json:"message"`
				} `json:"messages"`
			} `json:"feedMessageResponse"`
			Errors struct {
				Error struct {
					Description string `json:"description"`
				} `json:"error"`
			} `json:"errors"`
		} `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&report); err != nil {
		_ = resp.Body.Close()
		return position{}, fmt.Errorf("decoding response body: %w", err)
	}
	if err := resp.Body.Close(); err != nil {
		return position{}, fmt.Errorf("closing response body: %w", err)
	}
	if description := report.Response.Errors.Error.Description; description != "" {
		return position{}, fmt.Errorf("error from spot API: %s", description)
	}
	return report.Response.Feed.Messages.Message, nil
}

func updateCaltopo(ctx context.Context, client http.Client, group string, deviceID string, pos position) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf(caltopoUpdateURL, group, deviceID, pos.Latitude, pos.Longitude), nil)
	if err != nil {
		return fmt.Errorf("creating caltopo syncer request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("updating caltopo position: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	var confirmation struct {
		Status    string `json:"status"`
		Result    any    `json:"result"`
		Timestamp int64  `json:"timestamp"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&confirmation); err != nil {
		_ = resp.Body.Close()
		return fmt.Errorf("decoding response body: %w", err)
	}
	if confirmation.Status != "ok" {
		return fmt.Errorf("confirmation status not ok: %+v", confirmation)
	}
	return nil
}

type position struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type syncMeta struct {
	reason  string
	updated bool
}
