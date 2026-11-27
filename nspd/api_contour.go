package nspd

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"net/url"

	"github.com/lensgolda/gonspd/nspd/geometry"
)

// minSplit stops the contour recursion when a box can no longer be split.
const minSplit = 1e-9

// errStopIteration ends SearchInContourIter when the consumer stops.
var errStopIteration = errors.New("nspd: stop iteration")

// ContourIterOption configures SearchInContourIter.
type ContourIterOption func(*contourIterConfig)

type contourIterConfig struct {
	OnlyIntersects bool
}

// WithOnlyIntersects keeps only features that intersect the original contour.
func WithOnlyIntersects(v bool) ContourIterOption {
	return func(c *contourIterConfig) { c.OnlyIntersects = v }
}

// SearchInContour searches a layer inside a polygon and returns typed features.
func (c *Client) SearchInContour(ctx context.Context, contour geometry.Geometry, def LayerDef) ([]Layer, error) {
	raw, err := c.searchInContour(ctx, contour, def.Meta.CategoryID)
	if err != nil {
		return nil, err
	}
	return castAll(raw, def)
}

// SearchInContourIter searches a layer inside a contour, splitting oversized
// boxes recursively. The number of requests depends on the search area.
func (c *Client) SearchInContourIter(ctx context.Context, contour geometry.Geometry, def LayerDef, opts ...ContourIterOption) iter.Seq2[Layer, error] {
	config := contourIterConfig{}
	for _, opt := range opts {
		opt(&config)
	}
	return func(yield func(Layer, error) bool) {
		cache := make(map[[md5.Size]byte]struct{})
		stopped := false
		err := c.iterSearchInBox(ctx, contour.Bounds(), def, func(layer Layer) bool {
			raw, marshalErr := json.Marshal(layer)
			if marshalErr != nil {
				stopped = true
				_ = yield(nil, marshalErr)
				return false
			}
			sum := md5.Sum(raw)
			if _, seen := cache[sum]; seen {
				return true
			}
			cache[sum] = struct{}{}
			if config.OnlyIntersects && !contour.Intersects(layer.FeatureGeometry()) {
				return true
			}
			if !yield(layer, nil) {
				stopped = true
				return false
			}
			return true
		})
		if err != nil && !stopped && !errors.Is(err, errStopIteration) {
			_ = yield(nil, err)
		}
	}
}

func (c *Client) iterSearchInBox(ctx context.Context, bounds geometry.Bounds, def LayerDef, yield func(Layer) bool) error {
	layers, err := c.SearchInContour(ctx, geometry.NewBox(bounds.MinX, bounds.MinY, bounds.MaxX, bounds.MaxY), def)
	if err == nil {
		for _, layer := range layers {
			if !yield(layer) {
				return errStopIteration
			}
		}
		return nil
	}
	if !errors.Is(err, ErrTooBigContour) {
		return err
	}
	if bounds.MaxX-bounds.MinX < minSplit || bounds.MaxY-bounds.MinY < minSplit {
		return err
	}
	for _, sub := range splitBounds(bounds) {
		if err := c.iterSearchInBox(ctx, sub, def, yield); err != nil {
			return err
		}
	}
	return nil
}

func splitBounds(b geometry.Bounds) [4]geometry.Bounds {
	midX := (b.MinX + b.MaxX) / 2
	midY := (b.MinY + b.MaxY) / 2
	return [4]geometry.Bounds{
		{MinX: b.MinX, MinY: b.MinY, MaxX: midX, MaxY: midY},
		{MinX: midX, MinY: midY, MaxX: b.MaxX, MaxY: b.MaxY},
		{MinX: midX, MinY: b.MinY, MaxX: b.MaxX, MaxY: midY},
		{MinX: b.MinX, MinY: midY, MaxX: midX, MaxY: b.MaxY},
	}
}

func (c *Client) searchInContour(ctx context.Context, contour geometry.Geometry, categoryID int) ([]Feature, error) {
	payload, err := buildIntersectsPayload(contour, categoryID)
	if err != nil {
		return nil, err
	}
	resp, err := c.retry(ctx, func() (*http.Response, error) {
		response, requestErr := c.Request(
			ctx,
			http.MethodPost,
			"/api/geoportal/v1/intersects",
			url.Values{"typeIntersect": {"fullObject"}},
			payload,
		)
		if requestErr != nil && isTooBigContour(requestErr) {
			return nil, fmt.Errorf("%w: %v", ErrTooBigContour, requestErr)
		}
		return response, requestErr
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var collection struct {
		Features []Feature `json:"features"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&collection); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrTooBigContour, err)
	}
	if len(collection.Features) == 0 {
		return nil, nil
	}
	return collection.Features, nil
}

type intersectsPayload struct {
	Categories []intersectsCategory `json:"categories"`
	Geom       intersectsGeometry   `json:"geom"`
}

type intersectsCategory struct {
	ID int `json:"id"`
}

type intersectsGeometry struct {
	Type     string              `json:"type"`
	Features []intersectsFeature `json:"features"`
}

type intersectsFeature struct {
	Type       string          `json:"type"`
	Geometry   json.RawMessage `json:"geometry"`
	Properties map[string]any  `json:"properties"`
}

func buildIntersectsPayload(contour geometry.Geometry, categoryID int) (intersectsPayload, error) {
	raw, err := json.Marshal(contour)
	if err != nil {
		return intersectsPayload{}, err
	}
	var geom map[string]any
	if err := json.Unmarshal(raw, &geom); err != nil {
		return intersectsPayload{}, err
	}
	geom["crs"] = map[string]any{
		"type":       "name",
		"properties": map[string]any{"name": "EPSG:4326"},
	}
	geomRaw, err := json.Marshal(geom)
	if err != nil {
		return intersectsPayload{}, err
	}
	return intersectsPayload{
		Categories: []intersectsCategory{{ID: categoryID}},
		Geom: intersectsGeometry{
			Type: "FeatureCollection",
			Features: []intersectsFeature{{
				Type:       "Feature",
				Geometry:   geomRaw,
				Properties: map[string]any{},
			}},
		},
	}, nil
}

func isTooBigContour(err error) bool {
	var responseErr *ResponseError
	if !errors.As(err, &responseErr) || !errors.Is(responseErr.Kind, ErrServer) {
		return false
	}
	return containsTooBigContour(responseErr.Response)
}

func containsTooBigContour(resp *http.Response) bool {
	if resp == nil || resp.Body == nil {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return err == nil && bytes.Contains(raw, []byte(`"code":400104`))
}
