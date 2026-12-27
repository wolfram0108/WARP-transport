// Package vless parses VLESS Reality links. Values are secrets and must
// never be logged or included in diagnostics; only PublicInfo is safe to show.
package vless

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F-]{8,64}$`)

// Link is a parsed VLESS Reality link. Contains credentials.
type Link struct {
	Host     string
	Port     int
	UUID     string
	Flow     string
	SNI      string
	FP       string
	PBK      string
	SID      string
	Security string
	Insecure bool
}

// PublicInfo is the non-secret part of a link shown to the UI.
type PublicInfo struct {
	Host     string
	Port     int
	Flow     string
	Security string
	Insecure bool
}

// Public returns only non-secret fields.
func (l Link) Public() PublicInfo {
	return PublicInfo{Host: l.Host, Port: l.Port, Flow: l.Flow, Security: l.Security, Insecure: l.Insecure}
}

// Parse validates the link shape required by the WARP transport: Reality or
// plain TLS over TCP/raw, optionally VLESS Vision flow.
func Parse(raw string) (Link, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Link{}, errors.New("пустая VLESS-ссылка")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "vless" {
		return Link{}, errors.New("это не VLESS-ссылка: нужен формат vless://…")
	}
	if u.User == nil || u.User.Username() == "" || !uuidRE.MatchString(u.User.Username()) {
		return Link{}, errors.New("в VLESS-ссылке нет корректного UUID")
	}
	host := u.Hostname()
	if host == "" {
		return Link{}, errors.New("в VLESS-ссылке не указан сервер")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return Link{}, errors.New("в VLESS-ссылке не указан корректный порт")
	}
	q := u.Query()
	security := q.Get("security")
	if security != "reality" && security != "tls" {
		return Link{}, errors.New("нужна VLESS-ссылка с security=reality или security=tls")
	}
	if flow := q.Get("flow"); flow != "" && flow != "xtls-rprx-vision" {
		return Link{}, errors.New("поддерживается только flow=xtls-rprx-vision или пустой flow")
	}
	typ := q.Get("type")
	if typ != "" && typ != "tcp" && typ != "raw" {
		return Link{}, errors.New("поддерживается только транспорт tcp/raw")
	}
	sni := q.Get("sni")
	pbk := q.Get("pbk")
	if sni == "" {
		return Link{}, errors.New("в VLESS-ссылке нет sni")
	}
	if security == "reality" && pbk == "" {
		return Link{}, errors.New("в VLESS-ссылке нет pbk для Reality")
	}
	fp := q.Get("fp")
	if fp == "" {
		fp = "chrome"
	}
	return Link{
		Host: host, Port: port, UUID: u.User.Username(), Flow: q.Get("flow"),
		SNI: sni, FP: fp, PBK: pbk, SID: q.Get("sid"), Security: security,
		Insecure: q.Get("allowInsecure") == "1" || q.Get("insecure") == "1",
	}, nil
}
