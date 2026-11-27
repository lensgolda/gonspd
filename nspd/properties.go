package nspd

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BaseOptions contains the fields present in every NSPD options object.
type BaseOptions struct {
	NoCoords    bool `json:"geocoderObject,omitempty"`
	ObjdocID    *int `json:"objdocId,omitempty"`
	RegistersID *int `json:"registersId,omitempty"`
}

// Options is the untyped options object of a Feature. Keys that are not
// modelled by a typed layer schema are preserved in Extra.
type Options struct {
	BaseOptions
	Extra map[string]any `json:"-"`
}

// UnmarshalJSON decodes options and captures unknown keys in Extra.
func (o *Options) UnmarshalJSON(data []byte) error {
	type alias Options
	var value alias
	extras, err := decodeOptions(data, &value)
	if err != nil {
		return err
	}
	*o = Options(value)
	o.Extra = extras
	return nil
}

// MarshalJSON encodes the options, merging Extra back into the object.
func (o Options) MarshalJSON() ([]byte, error) {
	type alias Options
	return marshalOptions(alias(o), o.Extra)
}

// GetBaseOptions exposes the fields common to every options object.
func (o Options) GetBaseOptions() BaseOptions { return o.BaseOptions }

// SystemInfo describes NSPD record bookkeeping.
type SystemInfo struct {
	Inserted   *time.Time `json:"inserted,omitempty"`
	InsertedBy *string    `json:"insertedBy,omitempty"`
	Updated    *time.Time `json:"updated,omitempty"`
	UpdatedBy  *string    `json:"updatedBy,omitempty"`
}

// Date handles NSPD dates, which use "dd.mm.yyyy" as well as ISO-8601.
type Date struct {
	time.Time
}

// UnmarshalJSON parses a date value; an empty string or null means no date.
func (d *Date) UnmarshalJSON(data []byte) error {
	value := strings.Trim(string(data), `"`)
	if value == "" || value == "null" {
		d.Time = time.Time{}
		return nil
	}
	for _, layout := range []string{"02.01.2006", time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, value); err == nil {
			d.Time = t
			return nil
		}
	}
	return fmt.Errorf("nspd: cannot parse date %q", value)
}

// MarshalJSON encodes the date as "dd.mm.yyyy" or null.
func (d Date) MarshalJSON() ([]byte, error) {
	if d.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(d.Format("02.01.2006"))
}

// FlexFloat accepts a JSON number or a numeric string.
type FlexFloat float64

// UnmarshalJSON parses a number or a numeric string.
func (f *FlexFloat) UnmarshalJSON(data []byte) error {
	value := strings.Trim(string(data), `"`)
	if value == "" || value == "null" {
		*f = 0
		return nil
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return fmt.Errorf("nspd: cannot parse float %q: %w", value, err)
	}
	*f = FlexFloat(parsed)
	return nil
}

// MarshalJSON encodes the value as a JSON number.
func (f FlexFloat) MarshalJSON() ([]byte, error) {
	return json.Marshal(float64(f))
}

var jsonKeyCache sync.Map // map[reflect.Type]map[string]struct{}

// decodeOptions decodes data into out and returns keys not modelled by out.
func decodeOptions[T any](data []byte, out *T) (map[string]any, error) {
	if err := json.Unmarshal(data, out); err != nil {
		return nil, err
	}
	var all map[string]any
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	for key := range jsonKeysOf(*out) {
		delete(all, key)
	}
	if len(all) == 0 {
		return nil, nil
	}
	return all, nil
}

// marshalOptions encodes value and merges extras that are not already present.
func marshalOptions(value any, extras map[string]any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(extras) == 0 {
		return raw, nil
	}
	var merged map[string]any
	if err := json.Unmarshal(raw, &merged); err != nil {
		return nil, err
	}
	for key, val := range extras {
		if _, exists := merged[key]; !exists {
			merged[key] = val
		}
	}
	return json.Marshal(merged)
}

func jsonKeysOf(v any) map[string]struct{} {
	t := reflect.TypeOf(v)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if cached, ok := jsonKeyCache.Load(t); ok {
		return cached.(map[string]struct{})
	}
	keys := make(map[string]struct{})
	collectJSONKeys(t, keys)
	jsonKeyCache.Store(t, keys)
	return keys
}

func collectJSONKeys(t reflect.Type, keys map[string]struct{}) {
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.Anonymous && field.Type.Kind() == reflect.Struct {
			collectJSONKeys(field.Type, keys)
			continue
		}
		if !field.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" {
			name = field.Name
		}
		if name == "-" {
			continue
		}
		keys[name] = struct{}{}
	}
}
