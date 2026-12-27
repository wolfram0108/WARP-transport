package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"warp-transport/internal/model"
	"warp-transport/internal/store"
)

func vlessOutbound(tag string, v *VLESS, mark int) map[string]any {
	return map[string]any{
		"type": "vless", "tag": tag,
		"server": v.Host, "server_port": v.Port, "uuid": v.UUID, "flow": v.Flow,
		"tls": map[string]any{
			"enabled": true, "server_name": v.SNI,
			"utls":    map[string]any{"enabled": true, "fingerprint": v.FP},
			"reality": map[string]any{"enabled": true, "public_key": v.PBK, "short_id": v.SID},
		},
		"routing_mark":    mark,
		"connect_timeout": "3s",
	}
}

func renderConfig(st *model.State, s store.Settings) ([]byte, error) {
	outbounds := []any{
		map[string]any{"type": "direct", "tag": "direct"},
		map[string]any{"type": "block", "tag": "block"},
		map[string]any{"type": "direct", "tag": "dns-warp-a", "routing_mark": s.RouteMarkA, "domain_resolver": "slot-dns-a"},
		map[string]any{"type": "direct", "tag": "dns-warp-b", "routing_mark": s.RouteMarkB, "domain_resolver": "slot-dns-b"},
	}
	var tags []string
	for _, entry := range st.Vless {
		v, err := ParseVLESS(entry.URL)
		if err != nil {
			return nil, fmt.Errorf("ссылка %s: %w", entry.ID, err)
		}
		for _, slot := range []string{"a", "b"} {
			tag := fmt.Sprintf("vless-%s-%s", entry.ID, slot)
			mark := s.RouteMarkA
			if slot == "b" {
				mark = s.RouteMarkB
			}
			outbounds = append(outbounds, vlessOutbound(tag, v, mark))
			tags = append(tags, tag)
		}
	}
	selectorOutbounds := append(append([]string(nil), tags...), "block")
	outbounds = append(outbounds, map[string]any{
		"type": "selector", "tag": "auto", "outbounds": selectorOutbounds,
		"default": "block", "interrupt_exist_connections": false,
	})
	primary := st.Primary
	if primary != "b" {
		primary = "a"
	}
	cfg := map[string]any{
		"log": map[string]any{"level": "warn"},
		"inbounds": []any{
			map[string]any{"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": s.ProxyPort},
			// DNS enters locally and is resolved through the primary WARP slot.
			map[string]any{
				"type": "direct", "tag": "dns-in",
				"listen": s.DNSListen, "listen_port": s.DNSListenPort,
				"network": "udp", "override_address": s.DNSUpstream, "override_port": s.DNSUpstreamPort,
			},
		},
		"outbounds": outbounds,
		"dns": map[string]any{
			"servers": []any{
				map[string]any{
					"tag": "remote", "type": "udp",
					"server": s.DNSUpstream, "server_port": s.DNSUpstreamPort,
					"detour": "dns-warp-" + primary,
				},
				map[string]any{
					"tag": "slot-dns-a", "type": "udp",
					"server": s.DNSUpstream, "server_port": s.DNSUpstreamPort,
					"detour": "dns-warp-a",
				},
				map[string]any{
					"tag": "slot-dns-b", "type": "udp",
					"server": s.DNSUpstream, "server_port": s.DNSUpstreamPort,
					"detour": "dns-warp-b",
				},
			},
			"final":          "remote",
			"cache_capacity": 4096,
		},
		"route": map[string]any{
			"rules":                   []any{map[string]any{"inbound": []string{"dns-in"}, "action": "hijack-dns"}},
			"final":                   "auto",
			"default_domain_resolver": "remote",
		},
		"experimental": map[string]any{"clash_api": map[string]any{"external_controller": s.ClashAPIController}},
	}
	return json.MarshalIndent(cfg, "", "  ")
}

func renderLiveConfig(v *VLESS, slot string, s store.Settings) ([]byte, error) {
	mark := s.RouteMarkA
	if slot == "b" {
		mark = s.RouteMarkB
	} else if slot != "a" {
		return nil, fmt.Errorf("неизвестный слот WARP: %s", slot)
	}
	cfg := map[string]any{
		"log": map[string]any{"level": "error"},
		"inbounds": []any{
			map[string]any{"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": s.MeasurePort},
		},
		"outbounds": []any{
			map[string]any{"type": "direct", "tag": "direct"},
			vlessOutbound("vless-probe", v, mark),
		},
		"dns": map[string]any{
			"servers": []any{map[string]any{
				"tag": "remote", "type": "udp",
				"server": s.DNSUpstream, "server_port": s.DNSUpstreamPort,
				"detour": "vless-probe",
			}},
			"final": "remote",
		},
		"route": map[string]any{"final": "vless-probe", "default_domain_resolver": "remote"},
	}
	return json.MarshalIndent(cfg, "", "  ")
}

func renderRankConfig(w *WarpFile, endpoint string, v *VLESS, s store.Settings) ([]byte, error) {
	host, portStr, ok := strings.Cut(endpoint, ":")
	if !ok || host == "" || portStr == "" || strings.Contains(portStr, ":") {
		return nil, fmt.Errorf("некорректный WARP-эндпоинт: %s", endpoint)
	}
	var port int
	if _, err := fmt.Sscanf(portStr, "%d", &port); err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("некорректный порт WARP-эндпоинта: %s", endpoint)
	}
	sess, ok := w.Sessions["probe"]
	if !ok {
		return nil, errors.New("в warp.json нет профиля probe")
	}
	cfg := map[string]any{
		"log": map[string]any{"level": "error"},
		"endpoints": []any{
			map[string]any{
				"type": "wireguard", "tag": "warp-probe", "mtu": w.MTU,
				"address": sess.Address, "private_key": sess.PrivateKey,
				"peers": []any{map[string]any{
					"address": host, "port": port, "public_key": sess.PeerPublicKey,
					"allowed_ips": []string{"0.0.0.0/0", "::/0"}, "persistent_keepalive_interval": 25,
				}},
				"amnezia": w.Amnezia,
			},
		},
		"inbounds": []any{map[string]any{"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": s.MeasurePort}},
		"outbounds": []any{
			map[string]any{"type": "direct", "tag": "direct"},
			map[string]any{
				"type": "vless", "tag": "vless-probe",
				"server": v.Host, "server_port": v.Port, "uuid": v.UUID, "flow": v.Flow,
				"tls": map[string]any{
					"enabled": true, "server_name": v.SNI,
					"utls":    map[string]any{"enabled": true, "fingerprint": v.FP},
					"reality": map[string]any{"enabled": true, "public_key": v.PBK, "short_id": v.SID},
				},
				"detour": "warp-probe", "connect_timeout": "3s",
			},
		},
		"dns": map[string]any{
			"servers": []any{map[string]any{
				"tag": "remote", "type": "udp",
				"server": s.DNSUpstream, "server_port": s.DNSUpstreamPort,
				"detour": "vless-probe",
			}},
			"final": "remote",
		},
		"route": map[string]any{"final": "vless-probe", "auto_detect_interface": true, "default_domain_resolver": "remote"},
	}
	return json.MarshalIndent(cfg, "", "  ")
}
