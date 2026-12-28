package meow

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"warp-transport/internal/domain"
)

// Client speaks the mihomo-compatible REST API of meow.
type Client struct {
	Base string
	HTTP *http.Client
}

// NewClient creates a REST client for 127.0.0.1:port style controller address.
func NewClient(controller string) *Client {
	if !strings.HasPrefix(controller, "http://") && !strings.HasPrefix(controller, "https://") {
		controller = "http://" + controller
	}
	return &Client{Base: strings.TrimRight(controller, "/"), HTTP: &http.Client{Timeout: 3 * time.Second}}
}

// Ready probes /version for API readiness. It returns true only on HTTP 200.
func (c *Client) Ready(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/version", nil)
	if err != nil {
		return false
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// Select switches the auto selector to name (vless-a, vless-b or REJECT).
func (c *Client) Select(ctx context.Context, name string) error {
	body, _ := json.Marshal(map[string]string{"name": name})
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.Base+"/proxies/"+url.PathEscape(SelectorName), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("meow selector: HTTP %d", resp.StatusCode)
	}
	return nil
}

// Delay calls /proxies/{tag}/delay and measures wall-clock time. Any valid
// HTTP answer proves reachability; negative/timeout results are a V failure.
func (c *Client) Delay(ctx context.Context, tag, targetURL string, timeoutMS int) (delayMS int, ok bool, reason string, wall time.Duration) {
	if timeoutMS <= 0 {
		timeoutMS = 5000
	}
	start := time.Now()
	u := c.Base + "/proxies/" + url.PathEscape(tag) + "/delay?timeout=" + fmt.Sprintf("%d", timeoutMS) + "&url=" + url.QueryEscape(targetURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, false, "vless_unreachable", time.Since(start)
	}
	client := &http.Client{Timeout: time.Duration(timeoutMS)*time.Millisecond + 2*time.Second}
	resp, err := client.Do(req)
	wall = time.Since(start)
	if err != nil {
		return 0, false, "vless_unreachable", wall
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	delayMS = int(wall.Milliseconds())
	if resp.StatusCode != http.StatusOK {
		return 0, false, "vless_unreachable", wall
	}
	var out struct {
		Delay int `json:"delay"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Delay <= 0 {
		return 0, false, "vless_unreachable", wall
	}
	return out.Delay, true, "ok", wall
}

// ProbeCandidate requires a complete run on one link. A fast sample from
// another link cannot hide a failure in the middle of the run.
func (c *Client) ProbeCandidate(ctx context.Context, links int, target string, timeoutMS, checks, limitMS int) int {
	for i := 0; i < links; i++ {
		maxDelay := 0
		for n := 0; n < checks; n++ {
			if ctx.Err() != nil {
				return 0
			}
			delay, ok, _, _ := c.Delay(ctx, ProbeTag(i), target, timeoutMS)
			if !ok || delay > limitMS {
				maxDelay = 0
				break
			}
			maxDelay = max(maxDelay, delay)
		}
		if maxDelay > 0 {
			return maxDelay
		}
	}
	return 0
}

// Connection is one active connection entry from GET /connections.
type Connection struct {
	ID     string   `json:"id"`
	Chains []string `json:"chains"`
}

type connectionsEnvelope struct {
	Connections []Connection `json:"connections"`
}

// Connections lists active engine connections.
func (c *Client) Connections(ctx context.Context) ([]Connection, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/connections", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("meow connections: HTTP %d", resp.StatusCode)
	}
	return parseConnections(raw)
}

func parseConnections(raw []byte) ([]Connection, error) {
	var env connectionsEnvelope
	if err := json.Unmarshal(raw, &env); err == nil && env.Connections != nil {
		return env.Connections, nil
	}
	var list []Connection
	if err := json.Unmarshal(raw, &list); err == nil {
		return list, nil
	}
	// An empty object means no active connections.
	var probe map[string]any
	if json.Unmarshal(raw, &probe) == nil {
		if _, has := probe["connections"]; !has {
			return nil, nil
		}
	}
	return nil, fmt.Errorf("meow connections: unrecognized response")
}

// CloseConnection sends DELETE /connections/{id}.
func (c *Client) CloseConnection(ctx context.Context, id string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.Base+"/connections/"+url.PathEscape(id), nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("meow close connection: HTTP %d", resp.StatusCode)
	}
	return nil
}

// ConnectionsForSlot filters connections whose chains contain any VLESS tag
// of the slot, whichever link the connection used (never by position and
// never by rule name).
func ConnectionsForSlot(list []Connection, slot domain.SlotID) []Connection {
	var out []Connection
	for _, c := range list {
		for _, ch := range c.Chains {
			if IsVlessTagForSlot(ch, slot) {
				out = append(out, c)
				break
			}
		}
	}
	return out
}
