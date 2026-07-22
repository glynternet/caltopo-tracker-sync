// Package caltopo reports positions to a CalTopo map's live tracking endpoint.
package caltopo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

const updateURLFormat = `https://caltopo.com/api/v1/position/report/%s?id=%s&lat=%f&lng=%f`

// Client reports positions for a single CalTopo device (call sign
// "{group}-{deviceID}").
type Client struct {
	client   *http.Client
	group    string
	deviceID string
}

// New returns a Client for the given CalTopo group and device id.
func New(client *http.Client, group, deviceID string) *Client {
	return &Client{client: client, group: group, deviceID: deviceID}
}

// Report sends a single position report to CalTopo.
func (c *Client) Report(ctx context.Context, lat, lng float64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf(updateURLFormat, c.group, c.deviceID, lat, lng), nil)
	if err != nil {
		return fmt.Errorf("creating caltopo request: %w", err)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("updating caltopo position: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // response fully consumed; close error not actionable
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	var confirmation struct {
		Status    string `json:"status"`
		Result    any    `json:"result"`
		Timestamp int64  `json:"timestamp"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&confirmation); err != nil {
		return fmt.Errorf("decoding response body: %w", err)
	}
	if confirmation.Status != "ok" {
		return fmt.Errorf("confirmation status not ok: %+v", confirmation)
	}
	return nil
}
