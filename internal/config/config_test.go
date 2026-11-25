package config

import "testing"

func TestEmptyTakesDefaultButGeocoderOff(t *testing.T) {
	t.Setenv("AI_MODEL", "")
	t.Setenv("GEOCODER_URL", "")
	c := Load()
	if c.AIModel != "claude-sonnet-5-5" {
		t.Errorf("AIModel = %q", c.AIModel)
	}
	if c.GeocoderURL != "" {
		t.Errorf("GeocoderURL = %q, want off", c.GeocoderURL)
	}
}
