package nspd

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"

	"github.com/lensgolda/gonspd/nspd/geometry"
)

// ID is a GeoJSON feature identifier. NSPD sends it as a number or a string.
type ID string

// UnmarshalJSON accepts both numeric and string identifiers.
func (id *ID) UnmarshalJSON(data []byte) error {
	value := string(data)
	if value == "null" {
		*id = ""
		return nil
	}
	if strings.HasPrefix(value, `"`) {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*id = ID(s)
		return nil
	}
	*id = ID(value)
	return nil
}

// MarshalJSON keeps numeric identifiers unquoted.
func (id ID) MarshalJSON() ([]byte, error) {
	if id == "" {
		return []byte("null"), nil
	}
	if _, err := strconv.ParseFloat(string(id), 64); err == nil {
		return []byte(id), nil
	}
	return json.Marshal(string(id))
}

// PropertiesOf is a feature properties object parameterized by options type.
type PropertiesOf[O any] struct {
	Category               int         `json:"category"`
	CategoryName           string      `json:"categoryName"`
	Options                O           `json:"options"`
	SystemInfo             *SystemInfo `json:"systemInfo,omitempty"`
	CadastralDistrictsCode *int        `json:"cadastralDistrictsCode,omitempty"`
	Descr                  *string     `json:"descr,omitempty"`
	ExternalKey            *string     `json:"externalKey,omitempty"`
	InteractionID          *int        `json:"interactionId,omitempty"`
	Label                  *string     `json:"label,omitempty"`
	Subcategory            *int        `json:"subcategory,omitempty"`
	Score                  *int        `json:"score,omitempty"`
}

// Properties is the untyped feature properties object.
type Properties = PropertiesOf[Options]

// FeatureOf is a GeoJSON feature parameterized by options type.
type FeatureOf[O any] struct {
	ID         ID                `json:"id"`
	Type       string            `json:"type"`
	Geometry   geometry.Geometry `json:"geometry"`
	Properties PropertiesOf[O]   `json:"properties"`
	BBox       []float64         `json:"bbox,omitempty"`
}

// FeatureGeometry returns the feature geometry.
func (f FeatureOf[O]) FeatureGeometry() geometry.Geometry { return f.Geometry }

// FeatureID returns the feature id, as used by tab requests.
func (f FeatureOf[O]) FeatureID() ID { return f.ID }

// FeatureCategory returns the feature category.
func (f FeatureOf[O]) FeatureCategory() int { return f.Properties.Category }

// FeatureBaseOptions returns the common options of the feature.
func (f FeatureOf[O]) FeatureBaseOptions() BaseOptions {
	if provider, ok := any(f.Properties.Options).(interface{ GetBaseOptions() BaseOptions }); ok {
		return provider.GetBaseOptions()
	}
	return BaseOptions{}
}

// Feature is an untyped NSPD feature.
type Feature struct {
	FeatureOf[Options]
}

// Layer is a typed feature produced by Cast.
type Layer interface {
	LayerMeta() LayerMeta
	FeatureGeometry() geometry.Geometry
}

// LayerDef binds layer metadata to a typed cast function.
type LayerDef struct {
	Meta LayerMeta
	cast func(Feature) (Layer, error)
}

// NewLayerDef builds a LayerDef. Generated layer definitions use it.
func NewLayerDef(meta LayerMeta, cast func(Feature) (Layer, error)) LayerDef {
	return LayerDef{Meta: meta, cast: cast}
}

// Cast converts an untyped feature to the layer's typed representation.
func (d LayerDef) Cast(f Feature) (Layer, error) {
	if d.cast == nil {
		return nil, &UnknownLayerError{Key: d.Meta.Title}
	}
	return d.cast(f)
}

var layerRegistry = struct {
	mu         sync.RWMutex
	byTitle    map[string]LayerDef
	byCategory map[int]LayerDef
	byLayer    map[int]LayerDef
}{
	byTitle:    make(map[string]LayerDef),
	byCategory: make(map[int]LayerDef),
	byLayer:    make(map[int]LayerDef),
}

// RegisterLayer adds a layer definition to the global registry. The first
// layer registered for a category wins, mirroring the NSPD layer tree order.
func RegisterLayer(def LayerDef) {
	layerRegistry.mu.Lock()
	defer layerRegistry.mu.Unlock()
	layerRegistry.byTitle[def.Meta.Title] = def
	layerRegistry.byLayer[def.Meta.LayerID] = def
	if _, exists := layerRegistry.byCategory[def.Meta.CategoryID]; !exists {
		layerRegistry.byCategory[def.Meta.CategoryID] = def
	}
}

// ByTitle returns the layer definition with the given title.
func ByTitle(title string) (LayerDef, error) {
	layerRegistry.mu.RLock()
	defer layerRegistry.mu.RUnlock()
	def, ok := layerRegistry.byTitle[title]
	if !ok {
		return LayerDef{}, &UnknownLayerError{Key: title}
	}
	return def, nil
}

// ByCategoryID returns the layer definition with the given category.
func ByCategoryID(category int) (LayerDef, error) {
	layerRegistry.mu.RLock()
	defer layerRegistry.mu.RUnlock()
	def, ok := layerRegistry.byCategory[category]
	if !ok {
		return LayerDef{}, &UnknownLayerError{Key: category}
	}
	return def, nil
}

// ByLayerID returns the layer definition with the given NSPD layer id.
func ByLayerID(layerID int) (LayerDef, error) {
	layerRegistry.mu.RLock()
	defer layerRegistry.mu.RUnlock()
	def, ok := layerRegistry.byLayer[layerID]
	if !ok {
		return LayerDef{}, &UnknownLayerError{Key: layerID}
	}
	return def, nil
}

// Cast detects the layer by title, then by category, and converts the feature.
func (f Feature) Cast() (Layer, error) {
	def, err := ByTitle(f.Properties.CategoryName)
	if err != nil {
		def, err = ByCategoryID(f.Properties.Category)
		if err != nil {
			return nil, err
		}
	}
	return def.Cast(f)
}

// CastTo converts the feature using an explicit layer definition.
func (f Feature) CastTo(def LayerDef) (Layer, error) {
	return def.Cast(f)
}
