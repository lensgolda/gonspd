package geometry

import (
	"fmt"
	"sync"

	"github.com/paulmach/orb"
	"github.com/wroge/wgs84"
)

// Reprojector converts a coordinate from an EPSG code to EPSG:4326.
type Reprojector interface {
	Reproject(code int, x, y float64) (lon, lat float64, err error)
}

// Transformer normalizes geometries decoded by UnmarshalJSON to EPSG:4326.
// Replace it before decoding to plug in a custom implementation.
var Transformer Reprojector = WGS84{}

// WGS84 is the default zero-dependency reprojector.
type WGS84 struct{}

// Reproject converts x, y from code to longitude and latitude.
func (WGS84) Reproject(code int, x, y float64) (float64, float64, error) {
	if code == 4326 {
		return x, y, nil
	}
	transform, err := transformFor(code)
	if err != nil {
		return 0, 0, err
	}
	lon, lat, _ := transform(x, y, 0)
	return lon, lat, nil
}

var transformCache sync.Map // map[int]wgs84.Func

func transformFor(code int) (wgs84.Func, error) {
	if cached, ok := transformCache.Load(code); ok {
		return cached.(wgs84.Func), nil
	}
	from, err := wgs84.EPSG().SafeCode(code)
	if err != nil {
		return nil, fmt.Errorf("nspd/geometry: unsupported EPSG:%d: %w", code, err)
	}
	to := wgs84.EPSG().Code(4326)
	if to == nil {
		return nil, fmt.Errorf("nspd/geometry: EPSG:4326 is unavailable")
	}
	transform := wgs84.Transform(from, to)
	transformCache.Store(code, transform)
	return transform, nil
}

// reprojectGeometry rewrites every vertex to EPSG:4326.
func reprojectGeometry(reprojector Reprojector, code int, g orb.Geometry) (orb.Geometry, error) {
	convert := func(p orb.Point) (orb.Point, error) {
		lon, lat, err := reprojector.Reproject(code, p[0], p[1])
		if err != nil {
			return orb.Point{}, err
		}
		return orb.Point{lon, lat}, nil
	}
	switch v := g.(type) {
	case orb.Point:
		return convert(v)
	case orb.MultiPoint:
		out := make(orb.MultiPoint, len(v))
		for i, p := range v {
			q, err := convert(p)
			if err != nil {
				return nil, err
			}
			out[i] = q
		}
		return out, nil
	case orb.LineString:
		out, err := convertLine(convert, v)
		if err != nil {
			return nil, err
		}
		return orb.LineString(out), nil
	case orb.MultiLineString:
		out := make(orb.MultiLineString, len(v))
		for i, line := range v {
			converted, err := convertLine(convert, line)
			if err != nil {
				return nil, err
			}
			out[i] = orb.LineString(converted)
		}
		return out, nil
	case orb.Polygon:
		out, err := convertPolygon(convert, v)
		if err != nil {
			return nil, err
		}
		return out, nil
	case orb.MultiPolygon:
		out := make(orb.MultiPolygon, len(v))
		for i, poly := range v {
			converted, err := convertPolygon(convert, poly)
			if err != nil {
				return nil, err
			}
			out[i] = converted
		}
		return out, nil
	default:
		return g, nil
	}
}

func convertLine(convert func(orb.Point) (orb.Point, error), line []orb.Point) ([]orb.Point, error) {
	out := make([]orb.Point, len(line))
	for i, p := range line {
		q, err := convert(p)
		if err != nil {
			return nil, err
		}
		out[i] = q
	}
	return out, nil
}

func convertPolygon(convert func(orb.Point) (orb.Point, error), poly orb.Polygon) (orb.Polygon, error) {
	out := make(orb.Polygon, len(poly))
	for i, ring := range poly {
		converted, err := convertLine(convert, ring)
		if err != nil {
			return nil, err
		}
		out[i] = orb.Ring(converted)
	}
	return out, nil
}
