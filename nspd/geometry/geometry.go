// Package geometry provides the GeoJSON geometry types used by the NSPD
// client.
//
// Geometries are decoded from GeoJSON, normalized to EPSG:4326, and expose
// bounds, intersection tests and promotion to a multi geometry. The underlying
// geometry library is not part of the public API.
package geometry

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/paulmach/orb"
)

// Geometry is a GeoJSON geometry: Point, MultiPoint, LineString,
// MultiLineString, Polygon or MultiPolygon.
type Geometry struct {
	geom orb.Geometry
}

// Bounds is an axis-aligned bounding box.
type Bounds struct {
	MinX float64
	MinY float64
	MaxX float64
	MaxY float64
}

// IsEmpty reports whether the geometry is absent (JSON null).
func (g Geometry) IsEmpty() bool { return g.geom == nil }

// Type returns the GeoJSON type name, or an empty string for an empty geometry.
func (g Geometry) Type() string {
	if g.geom == nil {
		return ""
	}
	return g.geom.GeoJSONType()
}

// Bounds returns the geometry bounding box.
func (g Geometry) Bounds() Bounds {
	if g.geom == nil {
		return Bounds{}
	}
	bound := g.geom.Bound()
	return Bounds{MinX: bound.Min[0], MinY: bound.Min[1], MaxX: bound.Max[0], MaxY: bound.Max[1]}
}

// ToMulti promotes a single geometry to its multi counterpart. Multi
// geometries are returned unchanged.
func (g Geometry) ToMulti() Geometry {
	switch v := g.geom.(type) {
	case orb.Point:
		return Geometry{geom: orb.MultiPoint{v}}
	case orb.LineString:
		return Geometry{geom: orb.MultiLineString{v}}
	case orb.Polygon:
		return Geometry{geom: orb.MultiPolygon{v}}
	default:
		return g
	}
}

// Intersects reports whether two geometries share at least one point.
func (g Geometry) Intersects(other Geometry) bool {
	if g.geom == nil || other.geom == nil {
		return false
	}
	return intersects(g.geom, other.geom)
}

// MarshalJSON encodes the geometry as a GeoJSON geometry object. The output is
// always in EPSG:4326 and carries no crs member.
func (g Geometry) MarshalJSON() ([]byte, error) {
	if g.geom == nil {
		return []byte("null"), nil
	}
	coords, err := json.Marshal(g.geom)
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	}{Type: g.geom.GeoJSONType(), Coordinates: coords})
}

// UnmarshalJSON decodes a GeoJSON geometry and normalizes it to EPSG:4326.
func (g *Geometry) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		g.geom = nil
		return nil
	}
	var raw struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
		CRS         *struct {
			Properties struct {
				Name string `json:"name"`
			} `json:"properties"`
		} `json:"crs"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	geom, err := decodeCoordinates(raw.Type, raw.Coordinates)
	if err != nil {
		return err
	}
	if raw.CRS != nil && raw.CRS.Properties.Name != "" {
		code, ok := parseEPSG(raw.CRS.Properties.Name)
		if !ok {
			return fmt.Errorf("nspd/geometry: unsupported CRS %q", raw.CRS.Properties.Name)
		}
		if code != 4326 {
			geom, err = reprojectGeometry(Transformer, code, geom)
			if err != nil {
				return err
			}
		}
	}
	g.geom = geom
	return nil
}

func decodeCoordinates(typ string, raw json.RawMessage) (orb.Geometry, error) {
	switch typ {
	case "Point":
		var v orb.Point
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "MultiPoint":
		var v orb.MultiPoint
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "LineString":
		var v orb.LineString
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "MultiLineString":
		var v orb.MultiLineString
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "Polygon":
		var v orb.Polygon
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "MultiPolygon":
		var v orb.MultiPolygon
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return v, nil
	default:
		return nil, fmt.Errorf("nspd/geometry: unsupported geometry type %q", typ)
	}
}

// parseEPSG extracts the EPSG code from names such as "EPSG:3857",
// "urn:ogc:def:crs:EPSG::3857" or "urn:ogc:def:crs:OGC:1.3:CRS84".
func parseEPSG(name string) (int, bool) {
	upper := strings.ToUpper(name)
	if strings.Contains(upper, "CRS84") {
		return 4326, true
	}
	index := strings.Index(upper, "EPSG")
	if index < 0 {
		return 0, false
	}
	rest := upper[index+len("EPSG"):]
	digits := make([]byte, 0, 8)
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if c >= '0' && c <= '9' {
			digits = append(digits, c)
			continue
		}
		if len(digits) > 0 {
			break
		}
	}
	if len(digits) == 0 {
		return 0, false
	}
	code, err := strconv.Atoi(string(digits))
	if err != nil {
		return 0, false
	}
	return code, true
}

// NewPoint builds a Point.
func NewPoint(x, y float64) Geometry {
	return Geometry{geom: orb.Point{x, y}}
}

// NewMultiPoint builds a MultiPoint.
func NewMultiPoint(coords [][2]float64) Geometry {
	return Geometry{geom: orb.MultiPoint(pointSlice(coords))}
}

// NewLineString builds a LineString.
func NewLineString(coords [][2]float64) Geometry {
	return Geometry{geom: orb.LineString(pointSlice(coords))}
}

// NewMultiLineString builds a MultiLineString.
func NewMultiLineString(lines [][][2]float64) Geometry {
	multi := make(orb.MultiLineString, len(lines))
	for i, line := range lines {
		multi[i] = orb.LineString(pointSlice(line))
	}
	return Geometry{geom: multi}
}

// NewPolygon builds a Polygon. The first ring is the exterior, the rest are
// holes.
func NewPolygon(rings [][][2]float64) Geometry {
	return Geometry{geom: polygon(rings)}
}

// NewMultiPolygon builds a MultiPolygon.
func NewMultiPolygon(polygons [][][][2]float64) Geometry {
	multi := make(orb.MultiPolygon, len(polygons))
	for i, rings := range polygons {
		multi[i] = polygon(rings)
	}
	return Geometry{geom: multi}
}

// NewBox builds a rectangular Polygon from its corners.
func NewBox(minX, minY, maxX, maxY float64) Geometry {
	bound := orb.Bound{Min: orb.Point{minX, minY}, Max: orb.Point{maxX, maxY}}
	return Geometry{geom: bound.ToPolygon()}
}

func pointSlice(coords [][2]float64) []orb.Point {
	points := make([]orb.Point, len(coords))
	for i, coord := range coords {
		points[i] = orb.Point(coord)
	}
	return points
}

func polygon(rings [][][2]float64) orb.Polygon {
	poly := make(orb.Polygon, len(rings))
	for i, ring := range rings {
		poly[i] = orb.Ring(pointSlice(ring))
	}
	return poly
}
