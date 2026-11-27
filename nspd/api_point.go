package nspd

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"github.com/lensgolda/gonspd/nspd/geometry"
)

const (
	wmsTileSize = 512
	wmsZoom     = 24
)

// SearchAtPoint searches a layer at a point and returns typed features.
func (c *Client) SearchAtPoint(ctx context.Context, pt geometry.Geometry, def LayerDef) ([]Layer, error) {
	if pt.Type() != "Point" {
		return nil, fmt.Errorf("nspd: search point must be a Point, got %q", pt.Type())
	}
	bounds := pt.Bounds()
	raw, err := c.searchAtPoint(ctx, bounds.MinX, bounds.MinY, def.Meta.LayerID)
	if err != nil {
		return nil, err
	}
	return castAll(raw, def)
}

// SearchAtCoords searches a layer at latitude and longitude.
func (c *Client) SearchAtCoords(ctx context.Context, lat, lng float64, def LayerDef) ([]Layer, error) {
	return c.SearchAtPoint(ctx, geometry.NewPoint(lng, lat), def)
}

func (c *Client) searchAtPoint(ctx context.Context, lon, lat float64, layerID int) ([]Feature, error) {
	tileX, tileY := tileFor(lon, lat, wmsZoom)
	west, south, east, north := tileBounds(tileX, tileY, wmsZoom)
	i := interp(lon, west, east, 0, wmsTileSize)
	j := interp(lat, south, north, 0, wmsTileSize)

	params := url.Values{
		"REQUEST":      {"GetFeatureInfo"},
		"SERVICE":      {"WMS"},
		"VERSION":      {"1.3.0"},
		"INFO_FORMAT":  {"application/json"},
		"FORMAT":       {"image/png"},
		"STYLES":       {""},
		"TRANSPARENT":  {"true"},
		"QUERY_LAYERS": {strconv.Itoa(layerID)},
		"LAYERS":       {strconv.Itoa(layerID)},
		"WIDTH":        {strconv.Itoa(wmsTileSize)},
		"HEIGHT":       {strconv.Itoa(wmsTileSize)},
		"I":            {strconv.Itoa(int(i))},
		// WMS counts pixels from the top.
		"J":             {strconv.Itoa(wmsTileSize - int(j))},
		"CRS":           {"EPSG:4326"},
		"BBOX":          {fmt.Sprintf("%v,%v,%v,%v", west, south, east, north)},
		"FEATURE_COUNT": {"10"},
	}
	resp, err := c.SafeRequest(ctx, http.MethodGet, fmt.Sprintf("/api/aeggis/v3/%d/wms", layerID), params, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var payload struct {
		Features []Feature `json:"features"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("nspd: decode WMS response: %w", err)
	}
	if len(payload.Features) == 0 {
		return nil, nil
	}
	return payload.Features, nil
}

// tileFor returns the XYZ tile containing the point.
func tileFor(lon, lat float64, zoom int) (int, int) {
	n := math.Exp2(float64(zoom))
	x := int(math.Floor((lon + 180) / 360 * n))
	latRad := lat * math.Pi / 180
	y := int(math.Floor((1 - math.Log(math.Tan(latRad)+1/math.Cos(latRad))/math.Pi) / 2 * n))
	limit := int(n) - 1
	return clampInt(x, 0, limit), clampInt(y, 0, limit)
}

// tileBounds returns the tile bounds as west, south, east, north.
func tileBounds(x, y, zoom int) (float64, float64, float64, float64) {
	n := math.Exp2(float64(zoom))
	west := float64(x)/n*360 - 180
	east := float64(x+1)/n*360 - 180
	north := math.Atan(math.Sinh(math.Pi*(1-2*float64(y)/n))) * 180 / math.Pi
	south := math.Atan(math.Sinh(math.Pi*(1-2*float64(y+1)/n))) * 180 / math.Pi
	return west, south, east, north
}

func interp(v, fromMin, fromMax, toMin, toMax float64) float64 {
	if fromMax == fromMin {
		return toMin
	}
	t := (v - fromMin) / (fromMax - fromMin)
	t = math.Max(0, math.Min(1, t))
	return toMin + t*(toMax-toMin)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
