// Package config reads application settings from the environment.
package config

import (
	"os"
	"strings"
)

type Config struct {
	DataDir           string
	CellarName        string
	ListenAddr        string
	AIAPIKey          string
	AIModel           string
	GeocoderURL       string
	GeocoderUserAgent string
	MapStyleURL       string
	// AllowedHosts are extra Host header values accepted besides the LAN and
	// localhost defaults; "*" turns the check off.
	AllowedHosts []string
}

// Load reads the environment. An unset or empty variable takes its default,
// except GEOCODER_URL: set but empty, it turns geocoding off.
func Load() Config {
	geocoder, set := os.LookupEnv("GEOCODER_URL")
	if !set {
		geocoder = "https://nominatim.openstreetmap.org"
	}
	return Config{
		DataDir:           env("DATA_DIR", "./data"),
		CellarName:        env("CELLAR_NAME", "Izba"),
		ListenAddr:        env("LISTEN_ADDR", ":8080"),
		AIAPIKey:          os.Getenv("AI_API_KEY"),
		AIModel:           env("AI_MODEL", "claude-sonnet-5-5"),
		GeocoderURL:       geocoder,
		GeocoderUserAgent: env("GEOCODER_USER_AGENT", "izba (+https://github.com/KaloyanTanev/izba)"),
		MapStyleURL:       env("MAP_STYLE_URL", "https://tiles.openfreemap.org/styles/liberty"),
		AllowedHosts:      splitList(os.Getenv("ALLOWED_HOSTS")),
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// splitList splits a comma-separated list, dropping blanks.
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
