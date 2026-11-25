package main

import (
	"context"
	"testing"

	"github.com/KaloyanTanev/izba/internal/scan"
)

func TestFakeModelValidatesToTheCannedWine(t *testing.T) {
	raw, err := fakeModel{}.Extract(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	f := scan.Validate(raw)
	if f.Name != "Test Misket" || f.Country != "BG" || f.WineType != "WH" || f.Producer != "Test Winery" || f.PDO != "Vratsa" {
		t.Fatalf("fields = %+v", f)
	}
	if f.Year == nil || *f.Year != 2021 || len(f.Grapes) != 1 || f.Grapes[0] != "Misket" {
		t.Fatalf("year/grapes = %v %v", f.Year, f.Grapes)
	}
}
