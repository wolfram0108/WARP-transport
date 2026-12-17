package model

const (
	SpeedWarmupBytes = 64 * 1024
	SpeedTestBytes   = 1024 * 1024
)

type VLESSEntry struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

type SlotState struct {
	Endpoint string `json:"endpoint,omitempty"`
}

type State struct {
	Primary string               `json:"primary,omitempty"`
	Reserve string               `json:"reserve,omitempty"`
	Slots   map[string]SlotState `json:"slots"`
	Vless   []VLESSEntry         `json:"vless"`
}

type ChannelResult struct {
	Rank       int     `json:"rank,omitempty"`
	Endpoint   string  `json:"endpoint"`
	OK         bool    `json:"ok"`
	LatencyMS  int     `json:"latency_ms"`
	SpeedBytes float64 `json:"speed_bytes_s"`
	SpeedMbps  float64 `json:"speed_mbps"`
	Error      string  `json:"error,omitempty"`
	Checked    string  `json:"checked"`
}

type ChannelsFile struct {
	Updated string          `json:"updated"`
	Test    string          `json:"test"`
	Bytes   int             `json:"bytes"`
	Results []ChannelResult `json:"results"`
}
