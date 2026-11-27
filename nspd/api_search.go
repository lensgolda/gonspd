package nspd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// ThemeID selects an NSPD search theme.
type ThemeID int

// NSPD search themes.
const (
	ThemeRealEstateObjects                 ThemeID = 1
	ThemeCadastralDivision                 ThemeID = 2
	ThemeAdministrativeTerritorialDivision ThemeID = 4
	ThemeZonesAndTerritories               ThemeID = 5
	ThemeTerritorialZones                  ThemeID = 7
	ThemeComplexesOfObjects                ThemeID = 15
)

type searchResponse struct {
	Data struct {
		Type     string    `json:"type"`
		Features []Feature `json:"features"`
	} `json:"data"`
	Meta []searchMeta `json:"meta"`
}

type searchMeta struct {
	TotalCount int `json:"totalCount"`
	CategoryID int `json:"categoryId"`
}

// Search performs a search by a predefined theme.
func (c *Client) Search(ctx context.Context, query string, theme ThemeID) ([]Feature, error) {
	return c.search(ctx, url.Values{
		"query":            {query},
		"thematicSearchId": {strconv.Itoa(int(theme))},
	})
}

// SearchInLayer performs a search restricted to one layer.
func (c *Client) SearchInLayer(ctx context.Context, query string, def LayerDef) ([]Layer, error) {
	raw, err := c.search(ctx, url.Values{
		"query":    {query},
		"layersId": {strconv.Itoa(def.Meta.LayerID)},
	})
	if err != nil {
		return nil, err
	}
	return castAll(raw, def)
}

// SearchInLayers performs a search restricted to several layers and returns
// untyped features.
func (c *Client) SearchInLayers(ctx context.Context, query string, defs ...LayerDef) ([]Feature, error) {
	ids := make([]string, len(defs))
	for i, def := range defs {
		ids[i] = strconv.Itoa(def.Meta.LayerID)
	}
	return c.search(ctx, url.Values{
		"query":    {query},
		"layersId": ids,
	})
}

// Find searches by theme and returns the single exact match, if any.
func (c *Client) Find(ctx context.Context, query string, theme ThemeID) (*Feature, error) {
	features, err := c.Search(ctx, query, theme)
	if err != nil {
		return nil, err
	}
	return filterByQuery(features, query)
}

// FindInLayer searches one layer and returns the single exact match, if any.
func (c *Client) FindInLayer(ctx context.Context, query string, def LayerDef) (Layer, error) {
	layers, err := c.SearchInLayer(ctx, query, def)
	if err != nil {
		return nil, err
	}
	return filterLayers(layers, query)
}

func (c *Client) search(ctx context.Context, params url.Values) ([]Feature, error) {
	resp, err := c.SafeRequest(ctx, http.MethodGet, "/api/geoportal/v2/search/geoportal", params, nil)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var payload searchResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("nspd: decode search response: %w", err)
	}
	if len(payload.Data.Features) == 0 {
		return nil, nil
	}
	return payload.Data.Features, nil
}

func castAll(features []Feature, def LayerDef) ([]Layer, error) {
	if len(features) == 0 {
		return nil, nil
	}
	layers := make([]Layer, len(features))
	for i, feature := range features {
		layer, err := def.Cast(feature)
		if err != nil {
			return nil, err
		}
		layers[i] = layer
	}
	return layers, nil
}

func filterByQuery(features []Feature, query string) (*Feature, error) {
	if len(features) == 0 {
		return nil, nil
	}
	matched := make([]Feature, 0, len(features))
	for _, feature := range features {
		if containsQuery(feature, query) {
			matched = append(matched, feature)
		}
	}
	if len(matched) > 1 {
		exact := make([]Feature, 0, len(matched))
		for _, feature := range matched {
			if exactMatch(feature, query) {
				exact = append(exact, feature)
			}
		}
		matched = exact
	}
	if len(matched) == 0 {
		return nil, nil
	}
	if len(matched) != 1 {
		return nil, &AmbiguousError{Query: query}
	}
	return &matched[0], nil
}

func filterLayers(layers []Layer, query string) (Layer, error) {
	if len(layers) == 0 {
		return nil, nil
	}
	matched := make([]Layer, 0, len(layers))
	for _, layer := range layers {
		feature, err := featureFromLayer(layer)
		if err != nil {
			return nil, err
		}
		if containsQuery(feature, query) {
			matched = append(matched, layer)
		}
	}
	if len(matched) > 1 {
		exact := make([]Layer, 0, len(matched))
		for _, layer := range matched {
			feature, err := featureFromLayer(layer)
			if err != nil {
				return nil, err
			}
			if exactMatch(feature, query) {
				exact = append(exact, layer)
			}
		}
		matched = exact
	}
	if len(matched) == 0 {
		return nil, nil
	}
	if len(matched) != 1 {
		return nil, &AmbiguousError{Query: query}
	}
	return matched[0], nil
}

func featureFromLayer(layer Layer) (Feature, error) {
	raw, err := json.Marshal(layer)
	if err != nil {
		return Feature{}, err
	}
	var feature Feature
	if err := json.Unmarshal(raw, &feature); err != nil {
		return Feature{}, err
	}
	return feature, nil
}

// containsQuery reports whether the query occurs anywhere in the feature
// properties, matching the NSPD search behaviour.
func containsQuery(feature Feature, query string) bool {
	raw, err := json.Marshal(feature.Properties)
	if err != nil {
		return false
	}
	return strings.Contains(string(raw), query)
}

// exactMatch reports whether the query is an exact property value and the
// feature belongs to a known layer.
func exactMatch(feature Feature, query string) bool {
	raw, err := json.Marshal(feature.Properties)
	if err != nil {
		return false
	}
	var props map[string]any
	if err := json.Unmarshal(raw, &props); err != nil {
		return false
	}
	options, _ := props["options"].(map[string]any)
	delete(props, "options")

	if !anyStringEquals(props, query) && !optionExactMatch(options, query) {
		return false
	}
	_, castErr := feature.Cast()
	return castErr == nil
}

func anyStringEquals(props map[string]any, query string) bool {
	for _, value := range props {
		if s, ok := value.(string); ok && s == query {
			return true
		}
	}
	return false
}

func optionExactMatch(options map[string]any, query string) bool {
	for key, value := range options {
		if strings.Contains(key, "parent") {
			continue
		}
		if s, ok := value.(string); ok && s == query {
			return true
		}
	}
	return false
}
