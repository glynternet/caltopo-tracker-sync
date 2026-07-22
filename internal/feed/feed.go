// Package feed defines the abstraction over tracker location feeds and the
// common position model shared by all providers.
package feed

import (
	"context"
	"time"
)

// Position is a single location report from a tracker feed.
type Position struct {
	Latitude  float64
	Longitude float64
	// Time is the time of the report if the provider supplies it; the zero
	// value otherwise.
	Time time.Time
}

// Moved reports whether p is at a different latitude/longitude than other.
// Movement detection ignores Time because some feeds (e.g. Garmin inReach)
// report fresh timestamps even while the tracker is stationary.
func (p Position) Moved(other Position) bool {
	return p.Latitude != other.Latitude || p.Longitude != other.Longitude
}

// Provider fetches the latest position from a single tracker feed.
type Provider interface {
	// LatestPosition returns the most recent position for the configured feed.
	LatestPosition(ctx context.Context) (Position, error)
	// Name identifies the provider, e.g. for logging.
	Name() string
}
