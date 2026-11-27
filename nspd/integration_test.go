//go:build integration

// Package nspd_test contains opt-in tests that talk to the live NSPD portal.
//
// Run them explicitly; they are excluded from the default build:
//
//	go test -tags=integration ./nspd
package nspd_test

import (
	"context"
	"testing"

	"github.com/lensgolda/gonspd/nspd"
)

func newIntegrationClient(t *testing.T) *nspd.Client {
	t.Helper()
	client, err := nspd.NewClient()
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestIntegrationFindLandplot(t *testing.T) {
	client := newIntegrationClient(t)
	feature, err := client.FindLandplot(context.Background(), "77:05:0001005:19")
	if err != nil {
		t.Fatalf("FindLandplot: %v", err)
	}
	if feature == nil {
		t.Fatal("landplot not found")
	}
	if got := feature.Properties.Options.LandRecordType; got != "Земельный участок" {
		t.Errorf("LandRecordType = %q", got)
	}
	if got := feature.Geometry.Type(); got != "Polygon" && got != "MultiPolygon" {
		t.Errorf("Geometry.Type = %q", got)
	}
}

func TestIntegrationSearchLandplotsAtCoords(t *testing.T) {
	client := newIntegrationClient(t)
	features, err := client.SearchLandplotsAtCoords(context.Background(), 55.787139958, 37.546440653)
	if err != nil {
		t.Fatalf("SearchLandplotsAtCoords: %v", err)
	}
	if len(features) != 1 {
		t.Fatalf("features = %d, want 1", len(features))
	}
	if got := features[0].Properties.Options.CadNum; got != "77:09:0005008:11446" {
		t.Errorf("CadNum = %q", got)
	}
}
