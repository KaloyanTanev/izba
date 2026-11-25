package main

import (
	"context"
	"encoding/json"

	"github.com/KaloyanTanev/izba/internal/scan"
)

// fakeModel is the --fake-scan model: it ignores the photos and always
// answers with the same Bulgarian white wine.
type fakeModel struct{}

func (fakeModel) Extract(context.Context, []scan.Image) (json.RawMessage, error) {
	return json.RawMessage(`{
		"name": "Test Misket",
		"country": "BG",
		"type": "white",
		"vintage": 2021,
		"grapes": ["Misket"],
		"producer": "Test Winery",
		"pdo": "Vratsa"
	}`), nil
}
