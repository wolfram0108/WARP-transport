package engine

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F-]{8,64}$`)

type VLESS struct {
	Host string
	Port int
	UUID string
	Flow string
	SNI  string
	FP   string
	PBK  string
	SID  string
}

func ParseVLESS(raw string) (*VLESS, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("пустая VLESS-ссылка")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "vless" {
		return nil, errors.New("это не VLESS-ссылка: нужен формат vless://…")
	}
	if u.User == nil || u.User.Username() == "" || !uuidRE.MatchString(u.User.Username()) {
		return nil, errors.New("в VLESS-ссылке нет корректного UUID")
	}
	host := u.Hostname()
	if host == "" {
		return nil, errors.New("в VLESS-ссылке не указан сервер")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return nil, errors.New("в VLESS-ссылке не указан корректный порт")
	}
	q := u.Query()
	if q.Get("security") != "reality" {
		return nil, errors.New("нужна VLESS-ссылка с security=reality")
	}
	if q.Get("flow") != "xtls-rprx-vision" {
		return nil, errors.New("нужна VLESS-ссылка с flow=xtls-rprx-vision")
	}
	typ := q.Get("type")
	if typ != "" && typ != "tcp" && typ != "raw" {
		return nil, errors.New("поддерживается только транспорт tcp/raw")
	}
	sni := q.Get("sni")
	pbk := q.Get("pbk")
	if sni == "" || pbk == "" {
		return nil, errors.New("в VLESS-ссылке нет sni или pbk для Reality")
	}
	fp := q.Get("fp")
	if fp == "" {
		fp = "chrome"
	}
	return &VLESS{Host: host, Port: port, UUID: u.User.Username(), Flow: q.Get("flow"), SNI: sni, FP: fp, PBK: pbk, SID: q.Get("sid")}, nil
}
