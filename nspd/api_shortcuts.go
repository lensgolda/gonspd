package nspd

import (
	"context"
	"fmt"

	"github.com/lensgolda/gonspd/nspd/geometry"
)

const (
	landplotLayerID = 36048
	buildingLayerID = 36049
)

// FindLandplot finds a land plot by cadastral number.
func (c *Client) FindLandplot(ctx context.Context, query string) (*Layer36048Feature, error) {
	def, err := ByLayerID(landplotLayerID)
	if err != nil {
		return nil, err
	}
	layer, err := c.FindInLayer(ctx, query, def)
	if err != nil || layer == nil {
		return nil, err
	}
	typed, ok := layer.(*Layer36048Feature)
	if !ok {
		return nil, fmt.Errorf("nspd: unexpected layer type %T", layer)
	}
	return typed, nil
}

// FindBuilding finds a building by cadastral number.
func (c *Client) FindBuilding(ctx context.Context, query string) (*Layer36049Feature, error) {
	def, err := ByLayerID(buildingLayerID)
	if err != nil {
		return nil, err
	}
	layer, err := c.FindInLayer(ctx, query, def)
	if err != nil || layer == nil {
		return nil, err
	}
	typed, ok := layer.(*Layer36049Feature)
	if !ok {
		return nil, fmt.Errorf("nspd: unexpected layer type %T", layer)
	}
	return typed, nil
}

// SearchLandplots searches land plots by cadastral number.
func (c *Client) SearchLandplots(ctx context.Context, query string) ([]Layer36048Feature, error) {
	def, err := ByLayerID(landplotLayerID)
	if err != nil {
		return nil, err
	}
	layers, err := c.SearchInLayer(ctx, query, def)
	if err != nil {
		return nil, err
	}
	return landplots(layers)
}

// SearchBuildings searches buildings by cadastral number.
func (c *Client) SearchBuildings(ctx context.Context, query string) ([]Layer36049Feature, error) {
	def, err := ByLayerID(buildingLayerID)
	if err != nil {
		return nil, err
	}
	layers, err := c.SearchInLayer(ctx, query, def)
	if err != nil {
		return nil, err
	}
	return buildings(layers)
}

// SearchLandplotsAtPoint searches land plots at a point.
func (c *Client) SearchLandplotsAtPoint(ctx context.Context, pt geometry.Geometry) ([]Layer36048Feature, error) {
	def, err := ByLayerID(landplotLayerID)
	if err != nil {
		return nil, err
	}
	layers, err := c.SearchAtPoint(ctx, pt, def)
	if err != nil {
		return nil, err
	}
	return landplots(layers)
}

// SearchBuildingsAtPoint searches buildings at a point.
func (c *Client) SearchBuildingsAtPoint(ctx context.Context, pt geometry.Geometry) ([]Layer36049Feature, error) {
	def, err := ByLayerID(buildingLayerID)
	if err != nil {
		return nil, err
	}
	layers, err := c.SearchAtPoint(ctx, pt, def)
	if err != nil {
		return nil, err
	}
	return buildings(layers)
}

// SearchLandplotsAtCoords searches land plots at latitude and longitude.
func (c *Client) SearchLandplotsAtCoords(ctx context.Context, lat, lng float64) ([]Layer36048Feature, error) {
	return c.SearchLandplotsAtPoint(ctx, geometry.NewPoint(lng, lat))
}

// SearchBuildingsAtCoords searches buildings at latitude and longitude.
func (c *Client) SearchBuildingsAtCoords(ctx context.Context, lat, lng float64) ([]Layer36049Feature, error) {
	return c.SearchBuildingsAtPoint(ctx, geometry.NewPoint(lng, lat))
}

// SearchLandplotsInContour searches land plots inside a contour.
func (c *Client) SearchLandplotsInContour(ctx context.Context, contour geometry.Geometry) ([]Layer36048Feature, error) {
	def, err := ByLayerID(landplotLayerID)
	if err != nil {
		return nil, err
	}
	layers, err := c.SearchInContour(ctx, contour, def)
	if err != nil {
		return nil, err
	}
	return landplots(layers)
}

// SearchBuildingsInContour searches buildings inside a contour.
func (c *Client) SearchBuildingsInContour(ctx context.Context, contour geometry.Geometry) ([]Layer36049Feature, error) {
	def, err := ByLayerID(buildingLayerID)
	if err != nil {
		return nil, err
	}
	layers, err := c.SearchInContour(ctx, contour, def)
	if err != nil {
		return nil, err
	}
	return buildings(layers)
}

func landplots(layers []Layer) ([]Layer36048Feature, error) {
	if layers == nil {
		return nil, nil
	}
	out := make([]Layer36048Feature, len(layers))
	for i, layer := range layers {
		typed, ok := layer.(*Layer36048Feature)
		if !ok {
			return nil, fmt.Errorf("nspd: unexpected layer type %T", layer)
		}
		out[i] = *typed
	}
	return out, nil
}

func buildings(layers []Layer) ([]Layer36049Feature, error) {
	if layers == nil {
		return nil, nil
	}
	out := make([]Layer36049Feature, len(layers))
	for i, layer := range layers {
		typed, ok := layer.(*Layer36049Feature)
		if !ok {
			return nil, fmt.Errorf("nspd: unexpected layer type %T", layer)
		}
		out[i] = *typed
	}
	return out, nil
}
