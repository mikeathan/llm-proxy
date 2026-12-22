package api

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"net/http"
)

// WidgetFramePath is the page every widget runs in (ADR-0159). It is the same bytes for every widget and holds nothing of the owner's: the UI frames it with
// sandbox="allow-scripts" and hands it the widget's code in one message.
const WidgetFramePath = "/admin/api/widgets/frame"

const (
	headerFetchDest = "Sec-Fetch-Dest"
	destIframe      = "iframe"
)

var (
	//go:embed widgetframe/shell.js
	widgetShellJS string
	//go:embed widgetframe/shell.css
	widgetShellCSS string

	widgetFramePage = []byte("<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><title>Widget</title><style>" + widgetShellCSS + "</style></head><body></body><script>" + widgetShellJS + "</script></html>\n")
	widgetFrameCSP  = widgetPolicy(widgetShellJS)
)

// widgetPolicy is the frame's policy. sandbox repeats the attribute, so the page has no origin of ours even opened by itself. Nothing may be loaded or
// called (default-src 'none'): what a widget is made of came in the message. The shell's script is pinned by its hash and nothing else inline runs, so every
// script a widget starts passes through the shell's own eval, after the shell took peer connections away.
func widgetPolicy(script string) string {
	sum := sha256.Sum256([]byte(script))
	return "sandbox allow-scripts; default-src 'none'; script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "' 'unsafe-eval'; " +
		"style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"
}

// WidgetFrameHandler serves the page. It replaces the two headers of the guard that refuse framing and keeps the rest. A browser that says what it wants the
// page for gets it only for a frame.
func WidgetFrameHandler(w http.ResponseWriter, r *http.Request) {
	if dest := r.Header.Get(headerFetchDest); dest != "" && dest != destIframe {
		WriteJSONError(w, http.StatusForbidden, "this page is only shown inside a widget card")
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", widgetFrameCSP)
	h.Set("X-Frame-Options", "SAMEORIGIN")
	// The policy above refuses a request, but not the lookup and the bare connection a browser makes ahead of one (a navigation it then refuses, a
	// preconnect link), and a host name can carry a value. An empty list refuses those too, where the browser knows the header (Chromium).
	h.Set("Connection-Allowlist", "()")
	h.Set("X-DNS-Prefetch-Control", "off")
	h.Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(widgetFramePage)
}
