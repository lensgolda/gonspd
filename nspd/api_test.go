package nspd

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lensgolda/gonspd/nspd/geometry"
)

func featureString(id int, category int, categoryName, cadNum string, extra map[string]any) string {
	options := map[string]any{"cad_num": cadNum}
	for key, value := range extra {
		options[key] = value
	}
	feature := map[string]any{
		"id":       id,
		"type":     "Feature",
		"geometry": map[string]any{"type": "Point", "coordinates": []float64{37.5, 55.7}},
		"properties": map[string]any{
			"category":     category,
			"categoryName": categoryName,
			"options":      options,
		},
	}
	raw, _ := json.Marshal(feature)
	return string(raw)
}

func searchBody(features ...string) string {
	return `{"data":{"type":"FeatureCollection","features":[` + strings.Join(features, ",") + `]},"meta":[]}`
}

const (
	landplotCategory = 36368
	landplotTitle    = "Земельные участки из ЕГРН"
	buildingCategory = 36369
	buildingTitle    = "Здания"
)

func TestSearchQueryParams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/geoportal/v2/search/geoportal" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("query"); got != "77:01:0001011:8" {
			t.Errorf("query = %q", got)
		}
		if got := r.URL.Query().Get("thematicSearchId"); got != "1" {
			t.Errorf("thematicSearchId = %q", got)
		}
		_, _ = w.Write([]byte(searchBody(featureString(1, landplotCategory, landplotTitle, "77:01:0001011:8", nil))))
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	features, err := c.Search(context.Background(), "77:01:0001011:8", ThemeRealEstateObjects)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(features) != 1 {
		t.Fatalf("features = %d, want 1", len(features))
	}
}

func TestSearchInLayerParams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("layersId"); got != "36048" {
			t.Errorf("layersId = %q", got)
		}
		_, _ = w.Write([]byte(searchBody(featureString(1, landplotCategory, landplotTitle, "77:01:0001011:8", nil))))
	}))
	defer srv.Close()

	def, err := ByLayerID(36048)
	if err != nil {
		t.Fatalf("ByLayerID: %v", err)
	}
	c := newTestClient(t, srv)
	layers, err := c.SearchInLayer(context.Background(), "77:01:0001011:8", def)
	if err != nil {
		t.Fatalf("SearchInLayer: %v", err)
	}
	if len(layers) != 1 {
		t.Fatalf("layers = %d, want 1", len(layers))
	}
	if _, ok := layers[0].(*Layer36048Feature); !ok {
		t.Fatalf("layer type = %T", layers[0])
	}
}

func TestSearchInLayersParams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ids := r.URL.Query()["layersId"]
		if strings.Join(ids, ",") != "36048,36049" {
			t.Errorf("layersId = %v", ids)
		}
		_, _ = w.Write([]byte(searchBody(
			featureString(1, landplotCategory, landplotTitle, "a", nil),
			featureString(2, buildingCategory, buildingTitle, "b", nil),
		)))
	}))
	defer srv.Close()

	def1, _ := ByLayerID(36048)
	def2, _ := ByLayerID(36049)
	c := newTestClient(t, srv)
	features, err := c.SearchInLayers(context.Background(), "x", def1, def2)
	if err != nil {
		t.Fatalf("SearchInLayers: %v", err)
	}
	if len(features) != 2 {
		t.Fatalf("features = %d, want 2", len(features))
	}
}

func TestFindMatchesExactFeature(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(searchBody(
			featureString(1, landplotCategory, landplotTitle, "77:01:0001011:8", nil),
		)))
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	feature, err := c.Find(context.Background(), "77:01:0001011:8", ThemeRealEstateObjects)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if feature == nil {
		t.Fatal("feature = nil")
	}
}

func TestFindAmbiguous(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(searchBody(
			featureString(1, landplotCategory, landplotTitle, "77:01:0001011:8", nil),
			featureString(2, landplotCategory, landplotTitle, "77:01:0001011:8", nil),
		)))
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	_, err := c.Find(context.Background(), "77:01:0001011:8", ThemeRealEstateObjects)
	if !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("error = %v, want ErrAmbiguous", err)
	}
}

func TestFindNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	feature, err := c.Find(context.Background(), "missing", ThemeRealEstateObjects)
	if err != nil || feature != nil {
		t.Fatalf("Find = (%v, %v), want (nil, nil)", feature, err)
	}
}

func TestSearchInContour(t *testing.T) {
	def, _ := ByLayerID(36048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/geoportal/v1/intersects" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("typeIntersect"); got != "fullObject" {
			t.Errorf("typeIntersect = %q", got)
		}
		var payload struct {
			Categories []struct{ ID int } `json:"categories"`
			Geom       struct {
				Features []struct {
					Geometry struct {
						CRS struct {
							Properties struct{ Name string } `json:"properties"`
						} `json:"crs"`
					} `json:"geometry"`
				} `json:"features"`
			} `json:"geom"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		if len(payload.Categories) != 1 || payload.Categories[0].ID != landplotCategory {
			t.Errorf("categories = %+v", payload.Categories)
		}
		if got := payload.Geom.Features[0].Geometry.CRS.Properties.Name; got != "EPSG:4326" {
			t.Errorf("crs = %q", got)
		}
		_, _ = w.Write([]byte(`{"features":[` + featureString(1, landplotCategory, landplotTitle, "a", nil) + `]}`))
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	layers, err := c.SearchInContour(context.Background(), geometry.NewBox(0, 0, 1, 1), def)
	if err != nil {
		t.Fatalf("SearchInContour: %v", err)
	}
	if len(layers) != 1 {
		t.Fatalf("layers = %d, want 1", len(layers))
	}
}

func TestSearchInContourEmpty(t *testing.T) {
	def, _ := ByLayerID(36048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"features":[]}`))
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	layers, err := c.SearchInContour(context.Background(), geometry.NewBox(0, 0, 1, 1), def)
	if err != nil || layers != nil {
		t.Fatalf("SearchInContour = (%v, %v), want (nil, nil)", layers, err)
	}
}

func TestSearchInContourTooBig(t *testing.T) {
	def, _ := ByLayerID(36048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":400104,"message":"too big"}`))
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	_, err := c.SearchInContour(context.Background(), geometry.NewBox(0, 0, 1, 1), def)
	if !errors.Is(err, ErrTooBigContour) {
		t.Fatalf("error = %v, want ErrTooBigContour", err)
	}
}

func TestSearchInContourIterSplitsAndDeduplicates(t *testing.T) {
	def, _ := ByLayerID(36048)
	feature := featureString(1, landplotCategory, landplotTitle, "a", nil)
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":400104}`))
			return
		}
		_, _ = w.Write([]byte(`{"features":[` + feature + `]}`))
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	var got []Layer
	for layer, err := range c.SearchInContourIter(context.Background(), geometry.NewBox(0, 0, 10, 10), def) {
		if err != nil {
			t.Fatalf("iterator: %v", err)
		}
		got = append(got, layer)
	}
	if len(got) != 1 {
		t.Fatalf("results = %d, want 1 (deduplicated)", len(got))
	}
	if calls != 5 {
		t.Errorf("calls = %d, want 5", calls)
	}
}

func TestSearchInContourIterOnlyIntersects(t *testing.T) {
	def, _ := ByLayerID(36048)
	feature := featureString(1, landplotCategory, landplotTitle, "a", nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"features":[` + feature + `]}`))
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	var got []Layer
	for layer, err := range c.SearchInContourIter(
		context.Background(),
		geometry.NewBox(0, 0, 1, 1),
		def,
		WithOnlyIntersects(true),
	) {
		if err != nil {
			t.Fatalf("iterator: %v", err)
		}
		got = append(got, layer)
	}
	if len(got) != 0 {
		t.Fatalf("results = %d, want 0", len(got))
	}
}

func TestSearchAtPoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/aeggis/v3/36048/wms" {
			t.Errorf("path = %q", r.URL.Path)
		}
		query := r.URL.Query()
		checks := map[string]string{
			"REQUEST":       "GetFeatureInfo",
			"SERVICE":       "WMS",
			"VERSION":       "1.3.0",
			"INFO_FORMAT":   "application/json",
			"QUERY_LAYERS":  "36048",
			"LAYERS":        "36048",
			"WIDTH":         "512",
			"HEIGHT":        "512",
			"CRS":           "EPSG:4326",
			"FEATURE_COUNT": "10",
		}
		for key, want := range checks {
			if got := query.Get(key); got != want {
				t.Errorf("%s = %q, want %q", key, got, want)
			}
		}
		if len(strings.Split(query.Get("BBOX"), ",")) != 4 {
			t.Errorf("BBOX = %q", query.Get("BBOX"))
		}
		_, _ = w.Write([]byte(`{"features":[` + featureString(1, landplotCategory, landplotTitle, "a", nil) + `]}`))
	}))
	defer srv.Close()

	def, _ := ByLayerID(36048)
	c := newTestClient(t, srv)
	layers, err := c.SearchAtPoint(context.Background(), geometry.NewPoint(37.5, 55.7), def)
	if err != nil {
		t.Fatalf("SearchAtPoint: %v", err)
	}
	if len(layers) != 1 {
		t.Fatalf("layers = %d, want 1", len(layers))
	}
}

func TestTileMath(t *testing.T) {
	x, y := tileFor(37.5, 55.7, 24)
	west, south, east, north := tileBounds(x, y, 24)
	if 37.5 < west || 37.5 > east || 55.7 < south || 55.7 > north {
		t.Fatalf("tile bounds do not contain the point: %v %v %v %v", west, south, east, north)
	}
	if got := interp(5, 0, 10, 0, 100); got != 50 {
		t.Errorf("interp = %v, want 50", got)
	}
}

func TestTabs(t *testing.T) {
	withCoords := `{"id":123,"type":"Feature","geometry":{"type":"Point","coordinates":[37.5,55.7]},` +
		`"properties":{"category":36368,"categoryName":"Земельные участки из ЕГРН","options":{"cad_num":"x"}}}`
	noCoords := `{"id":456,"type":"Feature","properties":{"category":1,"categoryName":"x",` +
		`"options":{"geocoderObject":true,"objdocId":456,"registersId":789}}}`

	var withCoordsFeature, noCoordsFeature Feature
	if err := json.Unmarshal([]byte(withCoords), &withCoordsFeature); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if err := json.Unmarshal([]byte(noCoords), &noCoordsFeature); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/geoportal/v1/tab-values-data":
			switch r.URL.Query().Get("tabClass") {
			case "landParts":
				_, _ = w.Write([]byte(`{"title":"Части ЗУ","value":["a","b"]}`))
			case "landLinks":
				_, _ = w.Write([]byte(`{"title":"Связанные ЗУ","value":[""]}`))
			case "buildParts":
				w.WriteHeader(http.StatusNotFound)
			default:
				t.Errorf("unexpected tabClass %q", r.URL.Query().Get("tabClass"))
			}
		case "/api/geoportal/v1/tab-group-data":
			_, _ = w.Write([]byte(`{"title":"Объекты","object":[` +
				`{"title":"Помещения (количество): ","value":["26"]},` +
				`{"title":"Объект недвижимости","value":null}]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	ctx := context.Background()

	values, err := c.TabLandParts(ctx, withCoordsFeature)
	if err != nil || strings.Join(values, ",") != "a,b" {
		t.Fatalf("TabLandParts = (%v, %v)", values, err)
	}
	if values, err := c.TabLandLinks(ctx, withCoordsFeature); err != nil || values != nil {
		t.Fatalf("TabLandLinks = (%v, %v), want (nil, nil)", values, err)
	}
	if values, err := c.TabBuildParts(ctx, withCoordsFeature); err != nil || values != nil {
		t.Fatalf("TabBuildParts = (%v, %v), want (nil, nil)", values, err)
	}
	groups, err := c.TabObjectsList(ctx, withCoordsFeature)
	if err != nil {
		t.Fatalf("TabObjectsList: %v", err)
	}
	if strings.Join(groups["Помещения (количество)"], ",") != "26" {
		t.Errorf("groups = %v", groups)
	}
	if groups["Объект недвижимости"] != nil {
		t.Errorf("groups = %v", groups)
	}
	if _, err := c.TabLandParts(ctx, noCoordsFeature); err != nil {
		t.Fatalf("TabLandParts(no coords): %v", err)
	}
	layer, err := withCoordsFeature.Cast()
	if err != nil {
		t.Fatalf("Cast: %v", err)
	}
	if _, err := c.TabLandParts(ctx, layer.(*Layer36048Feature)); err != nil {
		t.Fatalf("TabLandParts(typed layer): %v", err)
	}
	if _, err := c.GetTabData(ctx, withCoordsFeature, TabTitle("unknown")); err == nil {
		t.Error("expected an error for an unknown tab")
	}
}

func TestShortcuts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("layersId"); got == "36048" {
			_, _ = w.Write([]byte(searchBody(
				featureString(1, landplotCategory, landplotTitle, "77:01:0001011:8", nil),
			)))
			return
		}
		_, _ = w.Write([]byte(searchBody(
			featureString(2, buildingCategory, buildingTitle, "77:01:0001011:9", nil),
		)))
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	ctx := context.Background()

	landplot, err := c.FindLandplot(ctx, "77:01:0001011:8")
	if err != nil || landplot == nil {
		t.Fatalf("FindLandplot = (%v, %v)", landplot, err)
	}
	landplots, err := c.SearchLandplots(ctx, "77:01:0001011:8")
	if err != nil || len(landplots) != 1 {
		t.Fatalf("SearchLandplots = (%v, %v)", landplots, err)
	}
	buildings, err := c.SearchBuildings(ctx, "77:01:0001011:9")
	if err != nil || len(buildings) != 1 {
		t.Fatalf("SearchBuildings = (%v, %v)", buildings, err)
	}
}
