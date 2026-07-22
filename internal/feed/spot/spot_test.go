package spot

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestProviderLatestPosition(t *testing.T) {
	const body = `{
		"response": {
			"feedMessageResponse": {
				"messages": {
					"message": {
						"latitude": 36.47375,
						"longitude": -118.85302,
						"unixTime": 1689501600
					}
				}
			}
		}
	}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body)) // test server write error is not actionable
	}))
	defer srv.Close()

	p := &Provider{client: srv.Client(), feedURL: srv.URL}
	pos, err := p.LatestPosition(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pos.Latitude != 36.47375 || pos.Longitude != -118.85302 {
		t.Errorf("unexpected coordinates: %+v", pos)
	}
	if want := time.Unix(1689501600, 0).UTC(); !pos.Time.Equal(want) {
		t.Errorf("unexpected time: got %s want %s", pos.Time, want)
	}
}

func TestProviderLatestPositionAPIError(t *testing.T) {
	const body = `{"response":{"errors":{"error":{"description":"Feed Not Found"}}}}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body)) // test server write error is not actionable
	}))
	defer srv.Close()

	p := &Provider{client: srv.Client(), feedURL: srv.URL}
	if _, err := p.LatestPosition(context.Background()); err == nil {
		t.Fatal("expected error from spot API, got nil")
	}
}
