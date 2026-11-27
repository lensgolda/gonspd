package nspd

import (
	"encoding/json"
	"fmt"
)

// GeometryType is the geometry kind reported by NSPD for a layer.
type GeometryType string

// Layer geometry types.
const (
	GeomPolygon            GeometryType = "Polygon"
	GeomLineString         GeometryType = "LineString"
	GeomPoint              GeometryType = "Point"
	GeomGeometryCollection GeometryType = "GeometryCollection"
)

var geometryTypeAliases = map[string]GeometryType{
	"POLYGON":            GeomPolygon,
	"LINESTRING":         GeomLineString,
	"POINT":              GeomPoint,
	"MULTITYPE":          GeomGeometryCollection,
	"Polygon":            GeomPolygon,
	"LineString":         GeomLineString,
	"Point":              GeomPoint,
	"GeometryCollection": GeomGeometryCollection,
}

var geometryTypeWire = map[GeometryType]string{
	GeomPolygon:            "POLYGON",
	GeomLineString:         "LINESTRING",
	GeomPoint:              "POINT",
	GeomGeometryCollection: "MULTITYPE",
}

// UnmarshalJSON normalizes POLYGON/LINESTRING/POINT/MULTITYPE aliases.
func (t *GeometryType) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	normalized, ok := geometryTypeAliases[raw]
	if !ok {
		return fmt.Errorf("nspd: unknown geometry type %q", raw)
	}
	*t = normalized
	return nil
}

// MarshalJSON encodes the layer geometry type using the NSPD wire spelling.
func (t GeometryType) MarshalJSON() ([]byte, error) {
	if wire, ok := geometryTypeWire[t]; ok {
		return json.Marshal(wire)
	}
	return json.Marshal(string(t))
}

// LayerMeta is the NSPD layer configuration as published in the theme tree.
type LayerMeta struct {
	Title                 string       `json:"title"`
	LayerTreeID           int          `json:"layerTreeId"`
	LayerID               int          `json:"layerId"`
	LayerType             string       `json:"layerType"`
	GeometryType          GeometryType `json:"geometryType"`
	LayerName             string       `json:"layerName"`
	LayerVisibleByDefault bool         `json:"layerVisibleByDefault"`
	CategoryID            int          `json:"categoryId"`
}
