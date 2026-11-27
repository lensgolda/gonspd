package nspd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// TabTitle is an NSPD object card tab name.
type TabTitle string

// TabFeature is a feature accepted by tab requests. Both Feature and typed
// layers satisfy it.
type TabFeature interface {
	FeatureID() ID
	FeatureCategory() int
	FeatureBaseOptions() BaseOptions
}

// NSPD card tabs.
const (
	TabLandParts       TabTitle = "Части ЗУ"
	TabLandLinks       TabTitle = "Связанные ЗУ"
	TabPermissionType  TabTitle = "Виды разрешенного использования"
	TabCompositionLand TabTitle = "Состав ЕЗП"
	TabBuildParts      TabTitle = "Части ОКС"
	TabObjectsList     TabTitle = "Объекты"
)

// tabValueList decodes a tab value list where [""] means no value.
type tabValueList []string

func (v *tabValueList) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*v = nil
		return nil
	}
	var raw []string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if len(raw) == 1 && raw[0] == "" {
		*v = nil
		return nil
	}
	*v = raw
	return nil
}

type tabValuesResponse struct {
	Title string       `json:"title"`
	Value tabValueList `json:"value"`
}

type tabGroupItem struct {
	Title string       `json:"title"`
	Value tabValueList `json:"value"`
}

type tabGroupResponse struct {
	Title  string         `json:"title"`
	Object []tabGroupItem `json:"object"`
}

// TabLandParts returns data from the "Части ЗУ" tab.
func (c *Client) TabLandParts(ctx context.Context, feature TabFeature) ([]string, error) {
	return c.tabValues(ctx, feature, "landParts")
}

// TabLandLinks returns data from the "Связанные ЗУ" tab.
func (c *Client) TabLandLinks(ctx context.Context, feature TabFeature) ([]string, error) {
	return c.tabValues(ctx, feature, "landLinks")
}

// TabPermissionType returns data from the "Виды разрешенного использования" tab.
func (c *Client) TabPermissionType(ctx context.Context, feature TabFeature) ([]string, error) {
	return c.tabValues(ctx, feature, "permissionType")
}

// TabCompositionLand returns data from the "Состав ЕЗП" tab.
func (c *Client) TabCompositionLand(ctx context.Context, feature TabFeature) ([]string, error) {
	return c.tabValues(ctx, feature, "compositionLand")
}

// TabBuildParts returns data from the "Части ОКС" tab.
func (c *Client) TabBuildParts(ctx context.Context, feature TabFeature) ([]string, error) {
	return c.tabValues(ctx, feature, "buildParts")
}

// TabObjectsList returns grouped data from the "Объекты" tab.
func (c *Client) TabObjectsList(ctx context.Context, feature TabFeature) (map[string][]string, error) {
	return c.tabGroups(ctx, feature, "objectsList")
}

// GetTabData returns data from the requested tab. The concrete type is
// []string for value tabs and map[string][]string for "Объекты".
func (c *Client) GetTabData(ctx context.Context, feature TabFeature, tab TabTitle) (any, error) {
	switch tab {
	case TabLandParts:
		return c.TabLandParts(ctx, feature)
	case TabLandLinks:
		return c.TabLandLinks(ctx, feature)
	case TabPermissionType:
		return c.TabPermissionType(ctx, feature)
	case TabCompositionLand:
		return c.TabCompositionLand(ctx, feature)
	case TabBuildParts:
		return c.TabBuildParts(ctx, feature)
	case TabObjectsList:
		return c.TabObjectsList(ctx, feature)
	default:
		return nil, fmt.Errorf("nspd: unknown tab %q", string(tab))
	}
}

func (c *Client) tabValues(ctx context.Context, feature TabFeature, tabClass string) ([]string, error) {
	raw, err := c.tabRequest(ctx, feature, tabClass, "values")
	if err != nil || raw == nil {
		return nil, err
	}
	var payload tabValuesResponse
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("nspd: decode tab response: %w", err)
	}
	return payload.Value, nil
}

func (c *Client) tabGroups(ctx context.Context, feature TabFeature, tabClass string) (map[string][]string, error) {
	raw, err := c.tabRequest(ctx, feature, tabClass, "group")
	if err != nil || raw == nil {
		return nil, err
	}
	var payload tabGroupResponse
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("nspd: decode tab response: %w", err)
	}
	data := make(map[string][]string, len(payload.Object))
	for _, item := range payload.Object {
		title := strings.TrimRightFunc(item.Title, func(r rune) bool {
			return unicode.IsSpace(r) || r == ':'
		})
		data[title] = item.Value
	}
	if len(data) == 0 {
		return nil, nil
	}
	return data, nil
}

func (c *Client) tabRequest(ctx context.Context, feature TabFeature, tabClass, kind string) (json.RawMessage, error) {
	params := url.Values{"tabClass": {tabClass}}
	options := feature.FeatureBaseOptions()
	if options.NoCoords {
		if options.ObjdocID != nil {
			params.Set("objdocId", strconv.Itoa(*options.ObjdocID))
		}
		if options.RegistersID != nil {
			params.Set("registersId", strconv.Itoa(*options.RegistersID))
		}
	} else {
		params.Set("categoryId", strconv.Itoa(feature.FeatureCategory()))
		params.Set("geomId", string(feature.FeatureID()))
	}
	resp, err := c.SafeRequest(ctx, http.MethodGet, "/api/geoportal/v1/tab-"+kind+"-data", params, nil)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return raw, nil
}
