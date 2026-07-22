// Package sync ties a feed provider to a downstream reporter, pushing the
// latest position while skipping reports when the tracker has not moved.
package sync

import (
	"context"
	"fmt"
	"time"

	"github.com/glynternet/caltopo-tracker-sync/internal/feed"
)

// Reporter publishes a position to a downstream tracking service (e.g. CalTopo).
type Reporter interface {
	Report(ctx context.Context, lat, lng float64) error
}

// Meta describes the outcome of a single Sync.
type Meta struct {
	// Reason explains why the position was (or was not) reported.
	Reason string
	// Updated is true when the position was reported to the Reporter.
	Updated bool
}

// Syncer fetches the latest position from a feed provider and reports it,
// skipping reports when the tracker has not moved since the last successful
// report — subject to a periodic forced resync.
type Syncer struct {
	provider feed.Provider
	reporter Reporter
	resync   time.Duration

	prevUpdate time.Time
	prevPos    feed.Position
}

// New returns a Syncer. resync forces a report at least that often even without
// movement.
func New(provider feed.Provider, reporter Reporter, resync time.Duration) *Syncer {
	return &Syncer{provider: provider, reporter: reporter, resync: resync}
}

// Sync performs a single fetch-and-report cycle.
func (s *Syncer) Sync(ctx context.Context) (feed.Position, Meta, error) {
	pos, err := s.provider.LatestPosition(ctx)
	if err != nil {
		return feed.Position{}, Meta{}, fmt.Errorf("getting latest %s position: %w", s.provider.Name(), err)
	}
	var reason string
	switch {
	case s.prevUpdate.IsZero():
		reason = "initial sync"
	case time.Since(s.prevUpdate) > s.resync:
		reason = "resync period elapsed"
	case !pos.Moved(s.prevPos):
		return pos, Meta{Reason: "no movement", Updated: false}, nil
	default:
		reason = "tracker moved"
	}
	if err := s.reporter.Report(ctx, pos.Latitude, pos.Longitude); err != nil {
		return feed.Position{}, Meta{}, fmt.Errorf("reporting position (%s): %w", reason, err)
	}
	// Only advance state once we know the report reached the reporter.
	s.prevUpdate = time.Now()
	s.prevPos = pos
	return pos, Meta{Reason: reason, Updated: true}, nil
}
