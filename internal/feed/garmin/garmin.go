// Package garmin implements a feed.Provider for Garmin inReach MapShare KML
// feeds. See https://support.garmin.com/en-US/?faq=tdlDCyo1fJ5UxjUbA9rMY8
package garmin

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/glynternet/caltopo-tracker-sync/internal/feed"
)

// userAgent identifies this client to Garmin. MapShare feeds sit behind
// Cloudflare, which 403s the exact User-Agent "Go-http-client/2.0" — the
// default Go sends over HTTP/2, which is what net/http negotiates for these
// feeds. ("Go-http-client/1.1", the HTTP/1.1 default, is not blocked, so the
// failure only appears once HTTP/2 is in play.) Sending any explicit
// User-Agent avoids it.
const userAgent = "caltopo-tracker-sync (+https://github.com/glynternet/caltopo-tracker-sync)"

// Provider fetches the latest position from a Garmin inReach MapShare KML feed.
type Provider struct {
	client   *http.Client
	feedURL  string
	username string
	password string
}

// New returns a Provider for the given MapShare KML feed URL (e.g.
// https://inreach.garmin.com/feed/share/{id}). username and password are the
// optional MapShare feed credentials; pass "" for unprotected feeds. Garmin
// documents that a feed may carry a username, a password, or both.
func New(client *http.Client, feedURL, username, password string) *Provider {
	return &Provider{client: client, feedURL: feedURL, username: username, password: password}
}

// Name identifies the provider.
func (p *Provider) Name() string { return "garmin" }

// LatestPosition returns the most recent position in the inReach feed.
func (p *Provider) LatestPosition(ctx context.Context) (feed.Position, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.feedURL, nil)
	if err != nil {
		return feed.Position{}, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	if p.username != "" || p.password != "" {
		// Garmin: "If the MapShare settings indicate a username or password,
		// those must be provided using Basic HTTP Authentication." A feed
		// protected by password only is sent with an empty username.
		req.SetBasicAuth(p.username, p.password)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return feed.Position{}, fmt.Errorf("requesting inreach feed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // response fully consumed; close error not actionable
	if resp.StatusCode != http.StatusOK {
		// Include a snippet of the body: failures here are usually an HTML
		// error page from Garmin's CDN rather than anything KML-shaped, and
		// the status code alone makes those undiagnosable.
		return feed.Position{}, fmt.Errorf("unexpected status code: %d (server=%q): %s",
			resp.StatusCode, resp.Header.Get("Server"), bodySnippet(resp.Body))
	}
	placemarks, err := parsePlacemarks(resp.Body)
	if err != nil {
		return feed.Position{}, fmt.Errorf("parsing kml feed: %w", err)
	}
	best, ok := latest(placemarks)
	if !ok {
		return feed.Position{}, fmt.Errorf("no position points found in inreach feed (is tracking enabled?)")
	}
	return best, nil
}

// maxBodySnippet is how much of an unexpected response body is reported. Enough
// to identify an error page, short enough to keep log lines readable. Sized
// past the doctype and IE conditional comments that HTML error pages open with:
// on a Cloudflare block page the identifying <title> does not start until
// roughly character 320.
const maxBodySnippet = 400

// bodySnippet returns up to maxBodySnippet characters of r with runs of
// whitespace collapsed, so a multi-line HTML error page stays on one log line.
func bodySnippet(r io.Reader) string {
	b, err := io.ReadAll(io.LimitReader(r, maxBodySnippet))
	if err != nil {
		return fmt.Sprintf("<body unreadable: %v>", err)
	}
	snippet := strings.Join(strings.Fields(string(b)), " ")
	if snippet == "" {
		return "<empty body>"
	}
	return snippet
}

// placemark is the subset of a KML <Placemark> we care about.
type placemark struct {
	Name        string `xml:"name"`
	When        string `xml:"TimeStamp>when"`
	Coordinates string `xml:"Point>coordinates"`
}

// parsePlacemarks collects every <Placemark> in the document regardless of how
// deeply it is nested (feeds vary between top-level placemarks and ones grouped
// under one or more <Folder> elements).
func parsePlacemarks(r io.Reader) ([]placemark, error) {
	dec := xml.NewDecoder(r)
	var placemarks []placemark
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Placemark" {
			continue
		}
		var pm placemark
		if err := dec.DecodeElement(&pm, &se); err != nil {
			return nil, err
		}
		placemarks = append(placemarks, pm)
	}
	return placemarks, nil
}

// latest returns the position of the most recent placemark that has valid
// coordinates. Placemarks with a parseable timestamp are preferred, newest
// first; among those without one, the last in document order wins (Garmin lists
// points oldest to newest).
func latest(placemarks []placemark) (feed.Position, bool) {
	var (
		best    feed.Position
		bestSet bool
	)
	for _, pm := range placemarks {
		pos, ok := pm.position()
		if !ok {
			continue
		}
		if !bestSet || !pos.Time.Before(best.Time) {
			best = pos
			bestSet = true
		}
	}
	return best, bestSet
}

// position parses a placemark's coordinates and timestamp into a feed.Position.
// It reports false when the placemark has no valid Point coordinates.
func (pm placemark) position() (feed.Position, bool) {
	coords := strings.TrimSpace(pm.Coordinates)
	if coords == "" {
		return feed.Position{}, false
	}
	// KML coordinates are "longitude,latitude[,altitude]".
	parts := strings.Split(coords, ",")
	if len(parts) < 2 {
		return feed.Position{}, false
	}
	lon, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil {
		return feed.Position{}, false
	}
	lat, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil {
		return feed.Position{}, false
	}
	var t time.Time
	if when := strings.TrimSpace(pm.When); when != "" {
		// Best effort: an unparseable timestamp leaves the zero time so
		// document order is used for ordering instead.
		if parsed, err := time.Parse(time.RFC3339, when); err == nil {
			t = parsed.UTC()
		}
	}
	return feed.Position{Latitude: lat, Longitude: lon, Time: t}, true
}
