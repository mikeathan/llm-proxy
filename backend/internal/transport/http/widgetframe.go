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

// WidgetProbePath is an empty page of the UI's own, sent with the frame's connection rule, or without it when the query says so. The UI tries a request and a
// navigation from both before it gives a widget any reading (ADR-0160): only a browser that refuses the two with the rule, and makes them without it, keeps
// a value from leaving in a host name. It is a page of ours that runs no widget, so it has no sandbox and its navigation carries the sign-in.
const WidgetProbePath = "/admin/api/widgets/probe"

const probeOpenQuery = "open"

const (
	headerFetchDest = "Sec-Fetch-Dest"
	destIframe      = "iframe"

	headerConnectionAllowlist = "Connection-Allowlist"
	// noConnections is the empty list: nothing may be looked up or connected to.
	noConnections = "()"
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
// script a widget starts passes through the shell's own eval, after the shell took peer connections away. Every string a widget turns into markup passes the
// shell's one Trusted Types policy, which lets no nested page through.
func widgetPolicy(script string) string {
	sum := sha256.Sum256([]byte(script))
	return "sandbox allow-scripts; default-src 'none'; script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "' 'unsafe-eval'; " +
		"style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:; form-action 'none'; base-uri 'none'; frame-ancestors 'self'; " +
		"trusted-types default; require-trusted-types-for 'script'"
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
	h.Set(headerConnectionAllowlist, noConnections)
	h.Set("X-DNS-Prefetch-Control", "off")
	h.Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(widgetFramePage)
}

// WidgetProbeHandler serves the probe page. It holds nothing and runs nothing; the UI's script drives it.
func WidgetProbeHandler(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	if !r.URL.Query().Has(probeOpenQuery) {
		h.Set(headerConnectionAllowlist, noConnections)
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte("<!doctype html>\n<html lang=\"en\"><title>Probe</title></html>\n"))
}
