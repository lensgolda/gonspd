package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func ptr[T any](value T) *T { return &value }

func testCards() map[int]cardResponse {
	return map[int]cardResponse{
		10: {
			Title: []cardTitle{{KeyValue: ptr("properties.options.cad_num")}},
			Card: []cardField{
				{KeyName: "Кадастровый номер", KeyValue: "properties.options.cad_num", KeyType: "text"},
				{KeyName: "Площадь", KeyValue: "properties.options.land_area", KeyType: "text"},
				{KeyName: "Дата", KeyValue: "properties.options.reg_date", KeyType: "date"},
				{KeyName: "Площадь 2", KeyValue: "properties.options.area", KeyType: "number", Postfix: ptr("кв. м")},
				{KeyName: "Пропуск", KeyValue: "properties.options.-", KeyType: "text"},
				{KeyName: "Пусто", KeyValue: "properties.options.", KeyType: "text"},
				{KeyName: "Кириллица", KeyValue: "properties.options.имя", KeyType: "text"},
				{KeyName: "Пробел", KeyValue: "properties.options.two words", KeyType: "text"},
				{KeyName: "Другой префикс", KeyValue: "other.prefix", KeyType: "text"},
			},
		},
		20: {
			Title: []cardTitle{{KeyValue: ptr("other.title")}},
			Card:  nil,
		},
	}
}

func testRawLayers() []rawLayer {
	return []rawLayer{
		{
			Title:                 ptr("Б"),
			LayerTreeID:           ptr(2),
			LayerID:               ptr(200),
			LayerType:             ptr("wms"),
			GeometryType:          ptr("POINT"),
			LayerName:             ptr("b"),
			LayerVisibleByDefault: ptr(true),
			CategoryID:            ptr(20),
		},
		{
			Title:                 ptr("А"),
			LayerTreeID:           ptr(1),
			LayerID:               ptr(100),
			LayerType:             ptr("wms"),
			GeometryType:          nil,
			LayerName:             ptr("a"),
			LayerVisibleByDefault: ptr(false),
			CategoryID:            ptr(10),
		},
	}
}

func TestBuildSnapshotFrom(t *testing.T) {
	data, warnings, err := buildSnapshotFrom(testRawLayers(), testCards(), map[int]string{100: "LINESTRING"})
	if err != nil {
		t.Fatalf("buildSnapshotFrom: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "cached LINESTRING") {
		t.Fatalf("warnings = %v", warnings)
	}
	if len(data.Layers) != 2 {
		t.Fatalf("layers = %d, want 2", len(data.Layers))
	}
	if data.Layers[0].LayerID != 100 || data.Layers[0].GeometryType != "LINESTRING" {
		t.Errorf("first layer = %+v", data.Layers[0])
	}
	if data.Layers[1].LayerID != 200 || data.Layers[1].GeometryType != "POINT" {
		t.Errorf("second layer = %+v", data.Layers[1])
	}

	options10 := data.Options["10"]
	if options10.TitleKey == nil || *options10.TitleKey != "cad_num" {
		t.Errorf("titleKey = %v", options10.TitleKey)
	}
	got := make([]string, len(options10.Fields))
	types := make([]string, len(options10.Fields))
	for i, f := range options10.Fields {
		got[i] = f.Name
		types[i] = f.Type
	}
	wantNames := []string{"cad_num", "land_area", "reg_date", "area"}
	if !reflect.DeepEqual(got, wantNames) {
		t.Errorf("fields = %v, want %v", got, wantNames)
	}
	wantTypes := []string{"str", "str|float", "datetime", "float"}
	if !reflect.DeepEqual(types, wantTypes) {
		t.Errorf("types = %v, want %v", types, wantTypes)
	}
	if options10.Fields[3].Title != "Площадь 2 (кв. м)" {
		t.Errorf("area title = %q", options10.Fields[3].Title)
	}

	options20 := data.Options["20"]
	if options20.TitleKey != nil || len(options20.Fields) != 0 {
		t.Errorf("options 20 = %+v", options20)
	}
}

func TestBuildSnapshotFromMissingCard(t *testing.T) {
	cards := testCards()
	delete(cards, 10)
	if _, _, err := buildSnapshotFrom(testRawLayers(), cards, nil); err == nil {
		t.Fatal("expected an error for a missing card")
	}
}

func TestBuildSnapshotFromDuplicateLayer(t *testing.T) {
	layers := testRawLayers()
	layers = append(layers, layers[0])
	if _, _, err := buildSnapshotFrom(layers, testCards(), nil); err == nil {
		t.Fatal("expected an error for a duplicate layer id")
	}
}

func TestParseCardRejectsUnknownType(t *testing.T) {
	card := cardResponse{
		Title: []cardTitle{{KeyValue: ptr("properties.options.x")}},
		Card:  []cardField{{KeyName: "x", KeyValue: "properties.options.x", KeyType: "unknown"}},
	}
	if _, err := parseCard(card); err == nil {
		t.Fatal("expected an error for an unknown keyType")
	}
}

func TestParseCardRejectsTitleCount(t *testing.T) {
	if _, err := parseCard(cardResponse{}); err == nil {
		t.Fatal("expected an error for a missing title")
	}
	if _, err := parseCard(cardResponse{Title: []cardTitle{{}, {}}}); err == nil {
		t.Fatal("expected an error for multiple titles")
	}
}

func TestParseCardTitleKey(t *testing.T) {
	card := cardResponse{Title: []cardTitle{{KeyValue: ptr("properties.options.cad_num")}}}
	parsed, err := parseCard(card)
	if err != nil {
		t.Fatalf("parseCard: %v", err)
	}
	if parsed.TitleKey == nil || *parsed.TitleKey != "cad_num" {
		t.Errorf("titleKey = %v", parsed.TitleKey)
	}

	card = cardResponse{Title: []cardTitle{{KeyValue: ptr("other.cad_num")}}}
	parsed, err = parseCard(card)
	if err != nil {
		t.Fatalf("parseCard: %v", err)
	}
	if parsed.TitleKey != nil {
		t.Errorf("titleKey = %v, want nil", *parsed.TitleKey)
	}
}

func TestParseLayerRequiresFields(t *testing.T) {
	layerID := 1
	if _, err := parseLayer(rawLayer{LayerID: &layerID}, nil, new([]string)); err == nil {
		t.Fatal("expected an error for a layer without a title")
	}
}

func TestSnapshotDeterministic(t *testing.T) {
	cards := testCards()
	cached := map[int]string{100: "LINESTRING"}
	first, _, err := buildSnapshotFrom(testRawLayers(), cards, cached)
	if err != nil {
		t.Fatalf("buildSnapshotFrom: %v", err)
	}
	layers := testRawLayers()
	layers[0], layers[1] = layers[1], layers[0]
	second, _, err := buildSnapshotFrom(layers, cards, cached)
	if err != nil {
		t.Fatalf("buildSnapshotFrom: %v", err)
	}
	firstRaw, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("marshal first: %v", err)
	}
	secondRaw, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("marshal second: %v", err)
	}
	if !bytes.Equal(firstRaw, secondRaw) {
		t.Fatalf("snapshots differ:\n%s\n%s", firstRaw, secondRaw)
	}
}

func TestWriteSnapshotRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "snapshot.json")
	data := snapshot{
		Layers: []layer{{
			Title:                 "А",
			LayerTreeID:           1,
			LayerID:               100,
			LayerType:             "wms",
			GeometryType:          "LINESTRING",
			LayerName:             "a",
			LayerVisibleByDefault: false,
			CategoryID:            10,
		}},
		Options: map[string]options{
			"10": {TitleKey: ptr("cad_num"), Fields: []field{{Name: "cad_num", Type: "str", Title: "Кадастровый номер"}}},
		},
	}
	if err := writeSnapshot(path, data); err != nil {
		t.Fatalf("writeSnapshot: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if !bytes.HasSuffix(raw, []byte("\n")) {
		t.Error("snapshot must end with a newline")
	}
	var loaded snapshot
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if !reflect.DeepEqual(loaded, data) {
		t.Fatalf("loaded = %+v, want %+v", loaded, data)
	}

	cached := loadCachedGeometry(path)
	if cached[100] != "LINESTRING" {
		t.Errorf("cached = %v", cached)
	}
}
