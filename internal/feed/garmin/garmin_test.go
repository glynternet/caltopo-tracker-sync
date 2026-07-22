package garmin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// feedWithMixedPlacemarks contains track points nested in a Folder plus a
// top-level "current position" placemark, with timestamps out of document
// order, to exercise nesting, latest-by-time selection and lon,lat ordering.
const feedWithMixedPlacemarks = `<?xml version="1.0" encoding="UTF-8"?>
<kml xmlns="http://www.opengis.net/kml/2.2">
  <Document>
    <Folder>
      <Placemark>
        <TimeStamp><when>2023-07-16T10:00:00Z</when></TimeStamp>
        <Point><coordinates>-118.10000,36.10000,100.0</coordinates></Point>
      </Placemark>
      <Placemark>
        <TimeStamp><when>2023-07-16T12:00:00Z</when></TimeStamp>
        <Point><coordinates>-118.20000,36.20000,200.0</coordinates></Point>
      </Placemark>
    </Folder>
    <Placemark>
      <name>Device current position</name>
      <TimeStamp><when>2023-07-16T11:00:00Z</when></TimeStamp>
      <Point><coordinates>-118.15000,36.15000</coordinates></Point>
    </Placemark>
  </Document>
</kml>`

// feedWithoutPoints has a placemark but no location Point (e.g. tracking off).
const feedWithoutPoints = `<?xml version="1.0" encoding="UTF-8"?>
<kml xmlns="http://www.opengis.net/kml/2.2">
  <Document>
    <Placemark><name>no point here</name></Placemark>
  </Document>
</kml>`

func serve(t *testing.T, body string) *Provider {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body)) // test server write error is not actionable
	}))
	t.Cleanup(srv.Close)
	return &Provider{client: srv.Client(), feedURL: srv.URL}
}

func TestLatestPositionSelectsNewestPoint(t *testing.T) {
	p := serve(t, feedWithMixedPlacemarks)
	pos, err := p.LatestPosition(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Newest point is the 12:00 track point; coordinates are lon,lat so
	// latitude must come from the second field.
	if pos.Latitude != 36.20000 || pos.Longitude != -118.20000 {
		t.Errorf("unexpected coordinates: %+v", pos)
	}
}

func TestLatestPositionNoPoints(t *testing.T) {
	p := serve(t, feedWithoutPoints)
	if _, err := p.LatestPosition(context.Background()); err == nil {
		t.Fatal("expected error for feed without points, got nil")
	}
}

// TestLatestPositionRealFeedShape uses a fixture captured from a live MapShare
// feed. Notably it ends with a track-log Placemark holding a LineString rather
// than a Point, which must not be mistaken for the latest position.
func TestLatestPositionRealFeedShape(t *testing.T) {
	body, err := os.ReadFile("testdata/inreach_mapshare.kml")
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	p := serve(t, string(body))
	pos, err := p.LatestPosition(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pos.Latitude != 51.200000 || pos.Longitude != -3.200000 {
		t.Errorf("unexpected coordinates: %+v", pos)
	}
	if want := time.Date(2026, 1, 2, 11, 30, 0, 0, time.UTC); !pos.Time.Equal(want) {
		t.Errorf("unexpected time: got %s want %s", pos.Time, want)
	}
}

// TestLatestPositionErrorIncludesBodySnippet checks that an unexpected status
// reports the server and a truncated body, so opaque HTML blocks (e.g. a
// Cloudflare 403, or Garmin's hourly rate-limit block) are diagnosable.
func TestLatestPositionErrorIncludesBodySnippet(t *testing.T) {
	body := "<!DOCTYPE html>\n<html>\n  <head>\n    <title>Attention Required! | Cloudflare</title>\n" +
		strings.Repeat("<p>padding</p>\n", 200)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Server", "cloudflare")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(body)) // test server write error is not actionable
	}))
	defer srv.Close()

	p := &Provider{client: srv.Client(), feedURL: srv.URL}
	_, err := p.LatestPosition(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	msg := err.Error()
	for _, want := range []string{"403", `server="cloudflare"`, "Attention Required"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error message missing %q: %s", want, msg)
		}
	}
	if len(msg) > 2*maxBodySnippet {
		t.Errorf("error message not truncated (%d chars): %s", len(msg), msg)
	}
	if strings.Contains(msg, "\n") {
		t.Errorf("error message should be a single line: %q", msg)
	}
}

// TestLatestPositionSendsUserAgent guards against regressing to Go's default
// User-Agent. Over HTTP/2 that is "Go-http-client/2.0", which Garmin's
// Cloudflare layer rejects with a 403.
func TestLatestPositionSendsUserAgent(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(feedWithMixedPlacemarks)) // test server write error is not actionable
	}))
	defer srv.Close()

	p := &Provider{client: srv.Client(), feedURL: srv.URL}
	if _, err := p.LatestPosition(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != userAgent {
		t.Errorf("unexpected User-Agent: got %q want %q", got, userAgent)
	}
}
