// Package spot implements a feed.Provider for SPOT tracker public feeds served
// by the findmespot.com JSON API.
package spot

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/glynternet/caltopo-tracker-sync/internal/feed"
)

// feedFormat is the findmespot public feed endpoint. SPOT refer to the feed as
// "XML" but a JSON representation is served at this URL.
const feedFormat = "https://api.findmespot.com/spot-main-web/consumer/rest-api/2.0/public/feed/%s/latest.json"

// Provider fetches the latest position from a SPOT public feed.
type Provider struct {
	client  *http.Client
	feedURL string
}

// New returns a Provider for the given SPOT public feed id.
func New(client *http.Client, feedID string) *Provider {
	return &Provider{
		client:  client,
		feedURL: fmt.Sprintf(feedFormat, feedID),
	}
}

// Name identifies the provider.
func (p *Provider) Name() string { return "spot" }

// LatestPosition returns the most recent position reported to the SPOT feed.
func (p *Provider) LatestPosition(ctx context.Context) (feed.Position, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.feedURL, nil)
	if err != nil {
		return feed.Position{}, fmt.Errorf("creating request: %w", err)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return feed.Position{}, fmt.Errorf("requesting spot report: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // response fully consumed; close error not actionable
	if resp.StatusCode != http.StatusOK {
		return feed.Position{}, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	var report struct {
		Response struct {
			Feed struct {
				Messages struct {
					Message message `json:"message"`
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
		return feed.Position{}, fmt.Errorf("decoding response body: %w", err)
	}
	if description := report.Response.Errors.Error.Description; description != "" {
		return feed.Position{}, fmt.Errorf("error from spot API: %s", description)
	}
	return report.Response.Feed.Messages.Message.position(), nil
}

// message is the SPOT feed message payload.
type message struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	UnixTime  int64   `json:"unixTime"`
}

func (m message) position() feed.Position {
	var t time.Time
	if m.UnixTime != 0 {
		t = time.Unix(m.UnixTime, 0).UTC()
	}
	return feed.Position{
		Latitude:  m.Latitude,
		Longitude: m.Longitude,
		Time:      t,
	}
}
