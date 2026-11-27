package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/lensgolda/gonspd/nspd"
)

// optionsPrefix is the card field prefix used by NSPD.
const optionsPrefix = "properties.options."

type layerTreeResponse struct {
	Layers []rawLayer `json:"layers"`
}

type rawLayer struct {
	Title                 *string `json:"title"`
	LayerTreeID           *int    `json:"layerTreeId"`
	LayerID               *int    `json:"layerId"`
	LayerType             *string `json:"layerType"`
	GeometryType          *string `json:"geometryType"`
	LayerName             *string `json:"layerName"`
	LayerVisibleByDefault *bool   `json:"layerVisibleByDefault"`
	CategoryID            *int    `json:"categoryId"`
}

type cardResponse struct {
	Title []cardTitle `json:"title"`
	Card  []cardField `json:"card"`
}

type cardTitle struct {
	KeyValue *string `json:"keyValue"`
}

type cardField struct {
	KeyName  string  `json:"keyName"`
	KeyValue string  `json:"keyValue"`
	KeyType  string  `json:"keyType"`
	Postfix  *string `json:"postfix"`
}

// runFetch downloads the layer tree and card schemas from NSPD and writes the
// snapshot file. It never touches the generated Go files.
func runFetch(snapshotPath string, rate float64) error {
	client, err := nspd.NewClient(nspd.WithRateLimit(rate))
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	cached := loadCachedGeometry(snapshotPath)
	data, warnings, err := fetchSnapshot(context.Background(), client, cached)
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		fmt.Fprintf(os.Stderr, "autogen: warning: %s\n", warning)
	}
	if err := writeSnapshot(snapshotPath, data); err != nil {
		return err
	}
	fmt.Printf("autogen: wrote %s (%d layers, %d options)\n", snapshotPath, len(data.Layers), len(data.Options))
	return nil
}

func fetchSnapshot(ctx context.Context, client *nspd.Client, cached map[int]string) (snapshot, []string, error) {
	resp, err := client.SafeRequest(
		ctx,
		http.MethodGet,
		"/api/geoportal/v1/layers-theme-tree",
		url.Values{"themeId": {"1"}},
		nil,
	)
	if err != nil {
		return snapshot{}, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var tree layerTreeResponse
	if err := json.NewDecoder(resp.Body).Decode(&tree); err != nil {
		return snapshot{}, nil, fmt.Errorf("decode layer tree: %w", err)
	}
	if len(tree.Layers) == 0 {
		return snapshot{}, nil, fmt.Errorf("layer tree is empty")
	}

	cards := make(map[int]cardResponse)
	for _, raw := range tree.Layers {
		if raw.CategoryID == nil {
			continue
		}
		category := *raw.CategoryID
		if _, ok := cards[category]; ok {
			continue
		}
		card, err := fetchCard(ctx, client, category)
		if err != nil {
			return snapshot{}, nil, err
		}
		cards[category] = card
	}
	return buildSnapshotFrom(tree.Layers, cards, cached)
}

func fetchCard(ctx context.Context, client *nspd.Client, category int) (cardResponse, error) {
	path := fmt.Sprintf("/api/geoportal/v1/geom-card-display-settings/%d", category)
	resp, err := client.SafeRequest(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return cardResponse{}, fmt.Errorf("fetch card %d: %w", category, err)
	}
	defer func() { _ = resp.Body.Close() }()

	var card cardResponse
	if err := json.NewDecoder(resp.Body).Decode(&card); err != nil {
		return cardResponse{}, fmt.Errorf("decode card %d: %w", category, err)
	}
	return card, nil
}

// buildSnapshotFrom converts raw NSPD responses into a deterministic snapshot.
// It returns warnings for layers whose geometry type had to be inferred.
func buildSnapshotFrom(rawLayers []rawLayer, cards map[int]cardResponse, cached map[int]string) (snapshot, []string, error) {
	var warnings []string
	layers := make([]layer, 0, len(rawLayers))
	categories := make(map[int]bool)
	seen := make(map[int]bool, len(rawLayers))
	for _, raw := range rawLayers {
		parsed, err := parseLayer(raw, cached, &warnings)
		if err != nil {
			return snapshot{}, nil, err
		}
		if seen[parsed.LayerID] {
			return snapshot{}, nil, fmt.Errorf("duplicate layer id %d", parsed.LayerID)
		}
		seen[parsed.LayerID] = true
		layers = append(layers, parsed)
		categories[parsed.CategoryID] = true
	}

	optionsByCategory := make(map[string]options, len(categories))
	for category := range categories {
		card, ok := cards[category]
		if !ok {
			return snapshot{}, nil, fmt.Errorf("missing card for category %d", category)
		}
		parsed, err := parseCard(card)
		if err != nil {
			return snapshot{}, nil, fmt.Errorf("category %d: %w", category, err)
		}
		optionsByCategory[strconv.Itoa(category)] = parsed
	}

	sort.SliceStable(layers, func(i, j int) bool {
		if layers[i].CategoryID != layers[j].CategoryID {
			return layers[i].CategoryID < layers[j].CategoryID
		}
		return layers[i].LayerID < layers[j].LayerID
	})
	return snapshot{Layers: layers, Options: optionsByCategory}, warnings, nil
}

func parseLayer(raw rawLayer, cached map[int]string, warnings *[]string) (layer, error) {
	if raw.LayerID == nil {
		return layer{}, fmt.Errorf("layer without layerId")
	}
	layerID := *raw.LayerID

	title, err := requiredString(raw.Title)
	if err != nil {
		return layer{}, fmt.Errorf("layer %d: title: %w", layerID, err)
	}
	layerTreeID, err := requiredInt(raw.LayerTreeID)
	if err != nil {
		return layer{}, fmt.Errorf("layer %d: layerTreeId: %w", layerID, err)
	}
	layerType, err := requiredString(raw.LayerType)
	if err != nil {
		return layer{}, fmt.Errorf("layer %d: layerType: %w", layerID, err)
	}
	layerName, err := requiredString(raw.LayerName)
	if err != nil {
		return layer{}, fmt.Errorf("layer %d: layerName: %w", layerID, err)
	}
	visible, err := requiredBool(raw.LayerVisibleByDefault)
	if err != nil {
		return layer{}, fmt.Errorf("layer %d: layerVisibleByDefault: %w", layerID, err)
	}
	categoryID, err := requiredInt(raw.CategoryID)
	if err != nil {
		return layer{}, fmt.Errorf("layer %d: categoryId: %w", layerID, err)
	}

	geometryType := ""
	if raw.GeometryType != nil && strings.TrimSpace(*raw.GeometryType) != "" {
		geometryType = strings.TrimSpace(*raw.GeometryType)
	} else if cachedType := cached[layerID]; cachedType != "" {
		geometryType = cachedType
		*warnings = append(*warnings, fmt.Sprintf("layer %d has no geometryType; using cached %s", layerID, cachedType))
	} else {
		geometryType = "POLYGON"
		*warnings = append(*warnings, fmt.Sprintf("layer %d has no geometryType; defaulting to POLYGON", layerID))
	}

	return layer{
		Title:                 title,
		LayerTreeID:           layerTreeID,
		LayerID:               layerID,
		LayerType:             layerType,
		GeometryType:          geometryType,
		LayerName:             layerName,
		LayerVisibleByDefault: visible,
		CategoryID:            categoryID,
	}, nil
}

// parseCard reproduces the pynspd card processing: title key, prefix filter,
// field filters and type aliases.
func parseCard(card cardResponse) (options, error) {
	if len(card.Title) != 1 {
		return options{}, fmt.Errorf("expected exactly one card title, got %d", len(card.Title))
	}
	titleKey := stripOptionsPrefix(card.Title[0].KeyValue)

	fields := make([]field, 0, len(card.Card))
	for _, raw := range card.Card {
		keyValue := strings.TrimSpace(raw.KeyValue)
		if !strings.HasPrefix(keyValue, optionsPrefix) {
			continue
		}
		name := strings.TrimPrefix(keyValue, optionsPrefix)
		if name == "-" || name == "" || !isASCII(name) || strings.Contains(name, " ") {
			continue
		}
		fieldType, err := cardFieldType(strings.TrimSpace(raw.KeyType))
		if err != nil {
			return options{}, fmt.Errorf("field %q: %w", name, err)
		}
		if fieldType == "str" && strings.Contains(name, "_area") {
			fieldType = "str|float"
		}
		title := strings.TrimSpace(raw.KeyName)
		if raw.Postfix != nil {
			title += " (" + strings.TrimSpace(*raw.Postfix) + ")"
		}
		fields = append(fields, field{Name: name, Type: fieldType, Title: title})
	}
	return options{TitleKey: titleKey, Fields: fields}, nil
}

func cardFieldType(keyType string) (string, error) {
	switch keyType {
	case "text", "href":
		return "str", nil
	case "number":
		return "float", nil
	case "date":
		return "datetime", nil
	default:
		return "", fmt.Errorf("unknown keyType %q", keyType)
	}
}

func stripOptionsPrefix(value *string) *string {
	if value == nil {
		return nil
	}
	if !strings.HasPrefix(*value, optionsPrefix) {
		return nil
	}
	stripped := strings.TrimPrefix(*value, optionsPrefix)
	return &stripped
}

func isASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] > unicode.MaxASCII {
			return false
		}
	}
	return true
}

func requiredString(value *string) (string, error) {
	if value == nil {
		return "", fmt.Errorf("missing value")
	}
	return *value, nil
}

func requiredInt(value *int) (int, error) {
	if value == nil {
		return 0, fmt.Errorf("missing value")
	}
	return *value, nil
}

func requiredBool(value *bool) (bool, error) {
	if value == nil {
		return false, fmt.Errorf("missing value")
	}
	return *value, nil
}

// loadCachedGeometry reads the geometry types of the current snapshot, used as
// a fallback when NSPD omits geometryType from the tree.
func loadCachedGeometry(path string) map[int]string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var data snapshot
	if json.Unmarshal(raw, &data) != nil {
		return nil
	}
	cached := make(map[int]string, len(data.Layers))
	for _, l := range data.Layers {
		cached[l.LayerID] = l.GeometryType
	}
	return cached
}

func writeSnapshot(path string, data snapshot) error {
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "snapshot-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	return os.Rename(name, path)
}
