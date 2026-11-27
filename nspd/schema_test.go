package nspd

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func loadFeature(t *testing.T) Feature {
	t.Helper()
	raw, err := os.ReadFile("testdata/search_mashino.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var payload struct {
		Data struct {
			Features []Feature `json:"features"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	if len(payload.Data.Features) != 1 {
		t.Fatalf("features = %d, want 1", len(payload.Data.Features))
	}
	return payload.Data.Features[0]
}

func TestParseFeature(t *testing.T) {
	f := loadFeature(t)

	if f.ID != "259542136" {
		t.Errorf("ID = %q", f.ID)
	}
	if f.Type != "Feature" {
		t.Errorf("Type = %q", f.Type)
	}
	if f.Geometry.Type() != "Point" {
		t.Errorf("Geometry.Type = %q", f.Geometry.Type())
	}
	if b := f.Geometry.Bounds(); b.MinX < 37 || b.MinX > 38 {
		t.Errorf("geometry was not reprojected: %+v", b)
	}
	if f.Properties.Category != 37159 {
		t.Errorf("Category = %d", f.Properties.Category)
	}
	if f.Properties.CategoryName != "Машино-места" {
		t.Errorf("CategoryName = %q", f.Properties.CategoryName)
	}
	if !f.Properties.Options.NoCoords {
		t.Error("NoCoords = false, want true")
	}
	if f.Properties.Options.ObjdocID == nil || *f.Properties.Options.ObjdocID != 259542136 {
		t.Errorf("ObjdocID = %v", f.Properties.Options.ObjdocID)
	}
	if got := f.Properties.Options.Extra["cad_number"]; got != "77:02:0021001:5304" {
		t.Errorf("Extra[cad_number] = %v", got)
	}
	if got := f.Properties.Options.Extra["area"]; got != 15.2 {
		t.Errorf("Extra[area] = %v", got)
	}
}

func TestFeatureRoundTrip(t *testing.T) {
	f := loadFeature(t)
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`"id":259542136`,
		`"categoryName":"Машино-места"`,
		`"geocoderObject":true`,
		`"cad_number":"77:02:0021001:5304"`,
		`"type":"Point"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("marshalled feature does not contain %s: %s", want, text)
		}
	}
}

func TestOptionsExtrasRoundTrip(t *testing.T) {
	var options Options
	if err := json.Unmarshal([]byte(`{"cad_number":"x","geocoderObject":true,"objdocId":5}`), &options); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !options.NoCoords {
		t.Error("NoCoords = false")
	}
	if options.ObjdocID == nil || *options.ObjdocID != 5 {
		t.Errorf("ObjdocID = %v", options.ObjdocID)
	}
	if options.Extra["cad_number"] != "x" {
		t.Errorf("Extra = %v", options.Extra)
	}
	raw, err := json.Marshal(options)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	text := string(raw)
	for _, want := range []string{`"cad_number":"x"`, `"geocoderObject":true`, `"objdocId":5`} {
		if !strings.Contains(text, want) {
			t.Errorf("marshalled options do not contain %s: %s", want, text)
		}
	}
}

func TestDateParsing(t *testing.T) {
	var d Date
	if err := json.Unmarshal([]byte(`"03.11.2022"`), &d); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if d.Format("2006-01-02") != "2022-11-03" {
		t.Errorf("date = %v", d.Time)
	}
	if err := json.Unmarshal([]byte(`""`), &d); err != nil {
		t.Fatalf("Unmarshal empty: %v", err)
	}
	if !d.IsZero() {
		t.Error("empty date must be zero")
	}
	raw, err := json.Marshal(d)
	if err != nil || string(raw) != "null" {
		t.Fatalf("Marshal zero date = %s, %v", raw, err)
	}
}

func TestFlexFloat(t *testing.T) {
	cases := []string{`15.2`, `"15.2"`}
	for _, input := range cases {
		var f FlexFloat
		if err := json.Unmarshal([]byte(input), &f); err != nil {
			t.Fatalf("Unmarshal(%s): %v", input, err)
		}
		if float64(f) != 15.2 {
			t.Errorf("FlexFloat(%s) = %v", input, f)
		}
	}
}

type testOptions struct {
	BaseOptions
	CadNumber string         `json:"cad_number,omitempty"`
	Area      float64        `json:"area,omitempty"`
	Extra     map[string]any `json:"-"`
}

func (o *testOptions) UnmarshalJSON(data []byte) error {
	type alias testOptions
	var value alias
	extras, err := decodeOptions(data, &value)
	if err != nil {
		return err
	}
	*o = testOptions(value)
	o.Extra = extras
	return nil
}

func (o testOptions) MarshalJSON() ([]byte, error) {
	type alias testOptions
	return marshalOptions(alias(o), o.Extra)
}

func (o testOptions) GetBaseOptions() BaseOptions { return o.BaseOptions }

type testLayer struct {
	FeatureOf[testOptions]
}

var testLayerMeta = LayerMeta{
	Title:                 "__test__",
	LayerTreeID:           1,
	LayerID:               990001,
	LayerType:             "wms",
	GeometryType:          GeomPoint,
	LayerName:             "test",
	LayerVisibleByDefault: true,
	CategoryID:            990001,
}

func (testLayer) LayerMeta() LayerMeta { return testLayerMeta }

func init() {
	RegisterLayer(NewLayerDef(testLayerMeta, func(f Feature) (Layer, error) {
		raw, err := json.Marshal(f)
		if err != nil {
			return nil, err
		}
		var typed testLayer
		if err := json.Unmarshal(raw, &typed); err != nil {
			return nil, err
		}
		return &typed, nil
	}))
}

func TestCastToRegisteredLayer(t *testing.T) {
	const input = `{"id":"a","type":"Feature","geometry":{"type":"Point","coordinates":[1,2]},` +
		`"properties":{"category":990001,"categoryName":"__test__",` +
		`"options":{"cad_number":"77:01","area":10.5,"other":true}}}`
	var f Feature
	if err := json.Unmarshal([]byte(input), &f); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	layer, err := f.Cast()
	if err != nil {
		t.Fatalf("Cast: %v", err)
	}
	typed, ok := layer.(*testLayer)
	if !ok {
		t.Fatalf("Cast returned %T", layer)
	}
	if typed.Properties.Options.CadNumber != "77:01" {
		t.Errorf("CadNumber = %q", typed.Properties.Options.CadNumber)
	}
	if typed.Properties.Options.Area != 10.5 {
		t.Errorf("Area = %v", typed.Properties.Options.Area)
	}
	if typed.Properties.Options.Extra["other"] != true {
		t.Errorf("Extra = %v", typed.Properties.Options.Extra)
	}
	if typed.LayerMeta().Title != "__test__" {
		t.Errorf("LayerMeta = %+v", typed.LayerMeta())
	}
}

func TestCastUnknownLayer(t *testing.T) {
	f := loadFeature(t)
	_, err := f.Cast()
	if !errors.Is(err, ErrUnknownLayer) {
		t.Fatalf("error = %v, want ErrUnknownLayer", err)
	}
}

func TestLayerLookups(t *testing.T) {
	if _, err := ByTitle("__test__"); err != nil {
		t.Errorf("ByTitle: %v", err)
	}
	if _, err := ByCategoryID(990001); err != nil {
		t.Errorf("ByCategoryID: %v", err)
	}
	if _, err := ByTitle("missing"); !errors.Is(err, ErrUnknownLayer) {
		t.Errorf("ByTitle(missing) error = %v", err)
	}
	if _, err := ByCategoryID(123456); !errors.Is(err, ErrUnknownLayer) {
		t.Errorf("ByCategoryID(123456) error = %v", err)
	}
}

func TestLayerMetaGeometryType(t *testing.T) {
	var meta LayerMeta
	if err := json.Unmarshal([]byte(`{"geometryType":"MULTITYPE"}`), &meta); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if meta.GeometryType != GeomGeometryCollection {
		t.Errorf("GeometryType = %q", meta.GeometryType)
	}
	raw, err := json.Marshal(meta)
	if err != nil || !strings.Contains(string(raw), `"geometryType":"MULTITYPE"`) {
		t.Fatalf("Marshal = %s, %v", raw, err)
	}
	if err := json.Unmarshal([]byte(`{"geometryType":"UNKNOWN"}`), &meta); err == nil {
		t.Fatal("expected an error for an unknown geometry type")
	}
}

func TestSystemInfo(t *testing.T) {
	var info SystemInfo
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	info.Inserted = &ts
	raw, err := json.Marshal(info)
	if err != nil || !strings.Contains(string(raw), `"inserted":"2024-01-02T03:04:05Z"`) {
		t.Fatalf("Marshal = %s, %v", raw, err)
	}
}
