package web

import (
	"net/http"
	"strconv"
)

import _ "embed"

//go:embed assets/favicon.ico
var faviconICO []byte

//go:embed assets/favicon.svg
var faviconSVG []byte

//go:embed assets/apple-touch-icon.png
var appleTouchIcon []byte

//go:embed assets/icon-192.png
var icon192 []byte

//go:embed assets/icon-512.png
var icon512 []byte

//go:embed assets/stripe-icon.png
var stripeIcon []byte

//go:embed assets/terminal-trove-preview.png
var terminalTrovePreviewPNG []byte

//go:embed assets/terminal-trove-preview.gif
var terminalTrovePreviewGIF []byte

//go:embed assets/site.webmanifest
var siteManifest []byte

func (h PublicHandler) registerAssets(mux *http.ServeMux) {
	mux.HandleFunc("GET /favicon.ico", h.asset("image/x-icon", faviconICO))
	mux.HandleFunc("GET /favicon.svg", h.asset("image/svg+xml; charset=utf-8", faviconSVG))
	mux.HandleFunc("GET /apple-touch-icon.png", h.asset("image/png", appleTouchIcon))
	mux.HandleFunc("GET /icon-192.png", h.asset("image/png", icon192))
	mux.HandleFunc("GET /icon-512.png", h.asset("image/png", icon512))
	mux.HandleFunc("GET /brand/stamps-stripe-icon.png", h.asset("image/png", stripeIcon))
	mux.HandleFunc("GET /brand/terminal-trove-preview.png", h.asset("image/png", terminalTrovePreviewPNG))
	mux.HandleFunc("GET /brand/terminal-trove-preview.gif", h.asset("image/gif", terminalTrovePreviewGIF))
	mux.HandleFunc("GET /site.webmanifest", h.asset("application/manifest+json; charset=utf-8", siteManifest))
}

func (h PublicHandler) asset(contentType string, body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", PublicCacheControl)
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write(body)
	}
}
