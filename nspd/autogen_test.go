package nspd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGeneratedRegistry(t *testing.T) {
	if len(LayerTitles) != 63 {
		t.Fatalf("LayerTitles = %d, want 63", len(LayerTitles))
	}
	def, err := ByTitle("Земельные участки из ЕГРН")
	if err != nil {
		t.Fatalf("ByTitle: %v", err)
	}
	if def.Meta.LayerID != 36048 || def.Meta.CategoryID != 36368 {
		t.Errorf("meta = %+v", def.Meta)
	}
	byCategory, err := ByCategoryID(36368)
	if err != nil {
		t.Fatalf("ByCategoryID: %v", err)
	}
	if byCategory.Meta.LayerID != 36048 {
		t.Errorf("first category layer = %d, want 36048", byCategory.Meta.LayerID)
	}
	lineDef, err := ByTitle("Государственная граница Российской Федерации")
	if err != nil || lineDef.Meta.GeometryType != GeomLineString {
		t.Errorf("line layer = %+v, %v", lineDef.Meta, err)
	}
	pointDef, err := ByTitle("Единые недвижимые комплексы")
	if err != nil || pointDef.Meta.GeometryType != GeomPoint {
		t.Errorf("point layer = %+v, %v", pointDef.Meta, err)
	}
}

func TestGeneratedCast(t *testing.T) {
	const input = `{"id":"a","type":"Feature","geometry":{"type":"Point","coordinates":[37.5,55.7]},` +
		`"properties":{"category":36368,"categoryName":"Земельные участки из ЕГРН",` +
		`"options":{"cad_num":"77:01:0001011:8","land_record_type":"Земельный участок",` +
		`"area":1234.5,"custom_key":"x"}}}`
	var f Feature
	if err := json.Unmarshal([]byte(input), &f); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	layer, err := f.Cast()
	if err != nil {
		t.Fatalf("Cast: %v", err)
	}
	typed, ok := layer.(*Layer36048Feature)
	if !ok {
		t.Fatalf("Cast returned %T", layer)
	}
	options := typed.Properties.Options
	if options.CadNum != "77:01:0001011:8" {
		t.Errorf("CadNum = %q", options.CadNum)
	}
	if options.LandRecordType != "Земельный участок" {
		t.Errorf("LandRecordType = %q", options.LandRecordType)
	}
	if options.Area != 1234.5 {
		t.Errorf("Area = %v", options.Area)
	}
	if options.Extra["custom_key"] != "x" {
		t.Errorf("Extra = %v", options.Extra)
	}
	if typed.LayerMeta().LayerID != 36048 {
		t.Errorf("LayerMeta = %+v", typed.LayerMeta())
	}

	raw, err := json.Marshal(typed)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	for _, want := range []string{`"cad_num":"77:01:0001011:8"`, `"custom_key":"x"`, `"type":"Point"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("marshalled typed feature does not contain %s: %s", want, raw)
		}
	}
}

func TestGeneratedCastByCategory(t *testing.T) {
	const input = `{"id":"a","type":"Feature","geometry":{"type":"Point","coordinates":[37.5,55.7]},` +
		`"properties":{"category":36368,"categoryName":"Скрытый слой",` +
		`"options":{"cad_num":"77:01:0001011:8"}}}`
	var f Feature
	if err := json.Unmarshal([]byte(input), &f); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	layer, err := f.Cast()
	if err != nil {
		t.Fatalf("Cast: %v", err)
	}
	if _, ok := layer.(*Layer36048Feature); !ok {
		t.Fatalf("Cast returned %T, want *Layer36048Feature", layer)
	}
}
