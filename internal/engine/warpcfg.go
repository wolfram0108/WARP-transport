package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"warp-transport/internal/store"
)

type WarpSession struct {
	PrivateKey    string   `json:"private_key"`
	PeerPublicKey string   `json:"peer_public_key"`
	Address       []string `json:"address"`
	IssuedAt      string   `json:"issued_at,omitempty"`
	ExpiresAt     string   `json:"expires_at,omitempty"`
}

type WarpFile struct {
	MTU       int                        `json:"mtu"`
	Amnezia   map[string]json.RawMessage `json:"amnezia"`
	Sessions  map[string]WarpSession     `json:"sessions"`
	IssuedAt  string                     `json:"issued_at,omitempty"`
	ExpiresAt string                     `json:"expires_at,omitempty"`
}

func LoadWarpFile() (*WarpFile, error) {
	b, err := os.ReadFile(filepath.Join(store.Dir, "warp.json"))
	if err != nil {
		return nil, err
	}
	var w WarpFile
	if err := json.Unmarshal(b, &w); err != nil {
		return nil, err
	}
	if w.MTU <= 0 {
		w.MTU = store.DefaultSettings().MTU
	}
	return &w, nil
}

func rawValue(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	if strings.HasPrefix(s, `"`) {
		var v string
		if json.Unmarshal(raw, &v) == nil {
			return v
		}
	}
	return s
}

func awgConf(w *WarpFile, slot, endpoint string) (string, error) {
	sess, ok := w.Sessions[slot]
	if !ok {
		return "", fmt.Errorf("в warp.json нет профиля %s", slot)
	}
	if len(sess.Address) < 1 {
		return "", fmt.Errorf("в профиле %s нет адреса", slot)
	}
	var b strings.Builder
	b.WriteString("[Interface]\n")
	fmt.Fprintf(&b, "PrivateKey = %s\n", sess.PrivateKey)
	for _, k := range []string{"jc", "jmin", "jmax", "h1", "h2", "h3", "h4"} {
		if v := rawValue(w.Amnezia[k]); v != "" {
			fmt.Fprintf(&b, "%s = %s\n", map[string]string{"jc": "Jc", "jmin": "Jmin", "jmax": "Jmax", "h1": "H1", "h2": "H2", "h3": "H3", "h4": "H4"}[k], v)
		}
	}
	if v := rawValue(w.Amnezia["i1"]); v != "" {
		fmt.Fprintf(&b, "I1 = %s\n", v)
	}
	b.WriteString("\n[Peer]\n")
	fmt.Fprintf(&b, "PublicKey = %s\n", sess.PeerPublicKey)
	fmt.Fprintf(&b, "Endpoint = %s\n", endpoint)
	b.WriteString("AllowedIPs = 0.0.0.0/0\n")
	b.WriteString("PersistentKeepalive = 25\n")
	return b.String(), nil
}

func awgConfWithoutI1(conf string) (string, bool) {
	lines := strings.Split(conf, "\n")
	out := make([]string, 0, len(lines))
	removed := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "I1 ") || strings.HasPrefix(trimmed, "I1=") {
			removed = true
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n"), removed
}
