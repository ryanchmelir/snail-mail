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

//go:embed assets/stamps-public-launch-demo.gif
var stampsPublicLaunchDemoGIF []byte

//go:embed assets/stamps-public-launch-demo.mp4
var stampsPublicLaunchDemoMP4 []byte

//go:embed assets/stamps-public-launch-demo.webm
var stampsPublicLaunchDemoWebM []byte

//go:embed assets/stamps-public-launch-demo.tape
var stampsPublicLaunchDemoTape []byte

//go:embed assets/stamps-public-launch-demo-light.gif
var stampsPublicLaunchDemoLightGIF []byte

//go:embed assets/stamps-public-launch-demo-light.mp4
var stampsPublicLaunchDemoLightMP4 []byte

//go:embed assets/stamps-public-launch-demo-light.webm
var stampsPublicLaunchDemoLightWebM []byte

//go:embed assets/stamps-public-launch-demo-light.tape
var stampsPublicLaunchDemoLightTape []byte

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
	mux.HandleFunc("GET /brand/stamps-public-launch-demo.gif", h.asset("image/gif", stampsPublicLaunchDemoGIF))
	mux.HandleFunc("GET /brand/stamps-public-launch-demo.mp4", h.asset("video/mp4", stampsPublicLaunchDemoMP4))
	mux.HandleFunc("GET /brand/stamps-public-launch-demo.webm", h.asset("video/webm", stampsPublicLaunchDemoWebM))
	mux.HandleFunc("GET /brand/stamps-public-launch-demo.tape", h.asset("text/plain; charset=utf-8", stampsPublicLaunchDemoTape))
	mux.HandleFunc("GET /brand/stamps-public-launch-demo-light.gif", h.asset("image/gif", stampsPublicLaunchDemoLightGIF))
	mux.HandleFunc("GET /brand/stamps-public-launch-demo-light.mp4", h.asset("video/mp4", stampsPublicLaunchDemoLightMP4))
	mux.HandleFunc("GET /brand/stamps-public-launch-demo-light.webm", h.asset("video/webm", stampsPublicLaunchDemoLightWebM))
	mux.HandleFunc("GET /brand/stamps-public-launch-demo-light.tape", h.asset("text/plain; charset=utf-8", stampsPublicLaunchDemoLightTape))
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
