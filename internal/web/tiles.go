package web

import (
	"errors"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
)

// tileTypes are the only content types the tile proxy passes on: styles and
// TileJSON, vector tiles, glyphs and sprite images. Anything else (an HTML
// error page, say) would run on the app's origin, so it is refused.
var tileTypes = map[string]bool{
	"application/json":                   true,
	"application/vnd.mapbox-vector-tile": true,
	"application/x-protobuf":             true,
	"application/octet-stream":           true,
	"image/png":                          true,
	"image/webp":                         true,
	"image/jpeg":                         true,
}

var errTileType = errors.New("tile proxy: content type not allowed")

// tileProxy serves /tiles/{path...} from the origin of the map style URL, so
// the browser fetches the style, tiles, sprites and glyphs from the app's own
// origin. Blocker extensions that match the tile host then leave the map
// alone. basemap.ts rewrites the upstream URLs to /tiles. Nil when there is
// no usable style URL.
func tileProxy(styleURL string) http.Handler {
	u, err := url.Parse(styleURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil
	}
	upstream := &url.URL{Scheme: u.Scheme, Host: u.Host}
	return http.StripPrefix("/tiles", &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(upstream)
			// Nothing of ours goes upstream.
			r.Out.Header.Del("Cookie")
			r.Out.Header.Del("Authorization")
			r.Out.Header.Del("Referer")
			r.Out.Header.Del("Origin")
		},
		// The answer is data, never a page: only tile types, no cookies, and
		// a sandbox in case a browser renders it anyway.
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("Set-Cookie")
			ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
			if resp.StatusCode != http.StatusNotModified && !tileTypes[ct] {
				return errTileType
			}
			resp.Header.Set("Content-Security-Policy", "sandbox; default-src 'none'")
			resp.Header.Set("X-Content-Type-Options", "nosniff")
			return nil
		},
	})
}
