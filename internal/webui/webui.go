package webui

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

//go:embed assets/panel.css assets/panel.html assets/app.js assets/index.html
var assets embed.FS

type bundle struct {
	script  []byte
	gzipped []byte
	etag    string
	page    []byte
	pageTag string
}

var (
	once  sync.Once
	built bundle
	err   error
)

func build() (bundle, error) {
	once.Do(func() {
		css, e := assets.ReadFile("assets/panel.css")
		if e != nil {
			err = e
			return
		}
		html, e := assets.ReadFile("assets/panel.html")
		if e != nil {
			err = e
			return
		}
		app, e := assets.ReadFile("assets/app.js")
		if e != nil {
			err = e
			return
		}
		page, e := assets.ReadFile("assets/index.html")
		if e != nil {
			err = e
			return
		}
		for name, text := range map[string]string{"panel.css": string(css), "panel.html": string(html)} {
			if strings.Contains(text, "`") {
				err = fmt.Errorf("%s содержит обратную кавычку", name)
				return
			}
			if strings.Contains(text, "${") {
				err = fmt.Errorf("%s содержит начало подстановки ${", name)
				return
			}
		}
		script := "(function(){\n'use strict';\nconst CSS = String.raw`" + string(css) + "`;\nconst HTML = String.raw`" + string(html) + "`;\n" + string(app) + `
class WarpTransportPanel extends HTMLElement {
  connectedCallback() {
    if (this.shadowRoot) return;
    const root = this.attachShadow({ mode: 'open' });
    const style = document.createElement('style');
    style.textContent = CSS;
    root.appendChild(style);
    const frag = document.createElement('div');
    frag.innerHTML = HTML;
    while (frag.firstChild) root.appendChild(frag.firstChild);
    boot(root, this);
  }
}
if (!customElements.get('warp-transport-panel')) {
  customElements.define('warp-transport-panel', WarpTransportPanel);
}
})();
`
		built = bundle{script: []byte(script), gzipped: gzipBytes([]byte(script)), etag: etagOf([]byte(script)), page: page, pageTag: etagOf(page)}
	})
	return built, err
}

func gzipBytes(body []byte) []byte {
	var buf bytes.Buffer
	w, e := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if e != nil {
		return nil
	}
	if _, e := w.Write(body); e != nil {
		return nil
	}
	if e := w.Close(); e != nil {
		return nil
	}
	return buf.Bytes()
}

func etagOf(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

func serve(w http.ResponseWriter, r *http.Request, mime, tag string, body, gz []byte) {
	h := w.Header()
	h.Set("Content-Type", mime)
	h.Set("ETag", tag)
	h.Set("Cache-Control", "no-cache")
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if gz != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		h.Add("Vary", "Accept-Encoding")
		body = gz
	}
	_, _ = w.Write(body)
}

func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /warp-panel.js", func(w http.ResponseWriter, r *http.Request) {
		b, e := build()
		if e != nil {
			http.Error(w, e.Error(), http.StatusInternalServerError)
			return
		}
		serve(w, r, "application/javascript; charset=utf-8", b.etag, b.script, b.gzipped)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		b, e := build()
		if e != nil {
			http.Error(w, e.Error(), http.StatusInternalServerError)
			return
		}
		serve(w, r, "text/html; charset=utf-8", b.pageTag, b.page, nil)
	})
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}
