// Command autogen generates the typed NSPD layer schemas from snapshot.json.
//
// The snapshot is committed raw data (layer tree and card field definitions);
// generation is deterministic and offline. Run it with:
//
//	go generate ./nspd
//
// Refresh the snapshot from NSPD and regenerate:
//
//	go run ./internal/autogen -fetch
//	go generate ./nspd
package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"unicode"
)

//go:embed snapshot.json
var snapshotFS embed.FS

type snapshot struct {
	Layers  []layer            `json:"layers"`
	Options map[string]options `json:"options"`
}

type layer struct {
	Title                 string `json:"title"`
	LayerTreeID           int    `json:"layerTreeId"`
	LayerID               int    `json:"layerId"`
	LayerType             string `json:"layerType"`
	GeometryType          string `json:"geometryType"`
	LayerName             string `json:"layerName"`
	LayerVisibleByDefault bool   `json:"layerVisibleByDefault"`
	CategoryID            int    `json:"categoryId"`
}

type options struct {
	TitleKey *string `json:"titleKey"`
	Fields   []field `json:"fields"`
}

type field struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

type optionsView struct {
	Name     string
	Category int
	TitleKey string
	Fields   []fieldView
}

type fieldView struct {
	GoName string
	GoType string
	Tag    string
	Title  string
}

type layerView struct {
	Name                  string
	MetaVar               string
	Title                 string
	LayerTreeID           int
	LayerID               int
	LayerType             string
	GoGeometryType        string
	LayerName             string
	LayerVisibleByDefault bool
	CategoryID            int
}

func main() {
	check := flag.Bool("check", false, "verify that generated files are up to date")
	fetch := flag.Bool("fetch", false, "fetch the schema snapshot from NSPD and write it to -snapshot")
	snapshotPath := flag.String("snapshot", "internal/autogen/snapshot.json", "snapshot path used by -fetch, relative to the current directory")
	rate := flag.Float64("rate", 1, "maximum NSPD requests per second for -fetch; 0 disables the limiter")
	flag.Parse()

	if *fetch {
		if err := runFetch(*snapshotPath, *rate); err != nil {
			fail("fetch: %v", err)
		}
		return
	}

	raw, err := snapshotFS.ReadFile("snapshot.json")
	if err != nil {
		fail("read snapshot: %v", err)
	}
	var data snapshot
	if err := json.Unmarshal(raw, &data); err != nil {
		fail("parse snapshot: %v", err)
	}

	optionsViews, err := buildOptions(data)
	if err != nil {
		fail("%v", err)
	}
	layerViews, err := buildLayers(data)
	if err != nil {
		fail("%v", err)
	}

	files := map[string][]byte{}
	if files["options_autogen.go"], err = render("options", optionsTemplate, optionsViews); err != nil {
		fail("render options: %v", err)
	}
	if files["layers_autogen.go"], err = render("layers", layersTemplate, layerViews); err != nil {
		fail("render layers: %v", err)
	}
	if files["layer_titles_autogen.go"], err = render("titles", titlesTemplate, layerViews); err != nil {
		fail("render titles: %v", err)
	}

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)

	if *check {
		for _, name := range names {
			existing, readErr := os.ReadFile(name)
			if readErr != nil || !bytes.Equal(existing, files[name]) {
				fail("%s is out of date; run go generate ./nspd", name)
			}
		}
		return
	}
	for _, name := range names {
		if err := os.WriteFile(name, files[name], 0o644); err != nil {
			fail("write %s: %v", name, err)
		}
	}
}

func buildOptions(data snapshot) ([]optionsView, error) {
	categories := make([]int, 0, len(data.Options))
	for key := range data.Options {
		category, err := strconv.Atoi(key)
		if err != nil {
			return nil, fmt.Errorf("invalid option category %q: %w", key, err)
		}
		categories = append(categories, category)
	}
	sort.Ints(categories)

	views := make([]optionsView, 0, len(categories))
	for _, category := range categories {
		def := data.Options[strconv.Itoa(category)]
		titleKey := "-"
		if def.TitleKey != nil {
			titleKey = *def.TitleKey
		}
		view := optionsView{Name: fmt.Sprintf("Options%d", category), Category: category, TitleKey: titleKey}
		used := map[string]bool{
			"Extra":       true,
			"NoCoords":    true,
			"ObjdocID":    true,
			"RegistersID": true,
		}
		for _, f := range def.Fields {
			goName := goName(f.Name)
			if used[goName] {
				return nil, fmt.Errorf("duplicate Go field %q in Options%d", goName, category)
			}
			used[goName] = true
			goType, err := goType(f.Type)
			if err != nil {
				return nil, fmt.Errorf("options %d field %s: %w", category, f.Name, err)
			}
			view.Fields = append(view.Fields, fieldView{
				GoName: goName,
				GoType: goType,
				Tag:    jsonTag(f),
				Title:  f.Title,
			})
		}
		views = append(views, view)
	}
	return views, nil
}

func buildLayers(data snapshot) ([]layerView, error) {
	layers := append([]layer(nil), data.Layers...)
	sort.SliceStable(layers, func(i, j int) bool {
		if layers[i].CategoryID != layers[j].CategoryID {
			return layers[i].CategoryID < layers[j].CategoryID
		}
		return layers[i].LayerID < layers[j].LayerID
	})

	titles := map[string]bool{}
	ids := map[int]bool{}
	views := make([]layerView, 0, len(layers))
	for _, l := range layers {
		if titles[l.Title] {
			return nil, fmt.Errorf("duplicate layer title %q", l.Title)
		}
		titles[l.Title] = true
		if ids[l.LayerID] {
			return nil, fmt.Errorf("duplicate layer id %d", l.LayerID)
		}
		ids[l.LayerID] = true
		if _, ok := data.Options[strconv.Itoa(l.CategoryID)]; !ok {
			return nil, fmt.Errorf("layer %d references unknown category %d", l.LayerID, l.CategoryID)
		}
		geom, err := goGeometryType(l.GeometryType)
		if err != nil {
			return nil, fmt.Errorf("layer %d: %w", l.LayerID, err)
		}
		views = append(views, layerView{
			Name:                  fmt.Sprintf("Layer%dFeature", l.LayerID),
			MetaVar:               fmt.Sprintf("layer%dMeta", l.LayerID),
			Title:                 l.Title,
			LayerTreeID:           l.LayerTreeID,
			LayerID:               l.LayerID,
			LayerType:             l.LayerType,
			GoGeometryType:        geom,
			LayerName:             l.LayerName,
			LayerVisibleByDefault: l.LayerVisibleByDefault,
			CategoryID:            l.CategoryID,
		})
	}
	return views, nil
}

func render(name, source string, data any) ([]byte, error) {
	tmpl, err := template.New(name).Funcs(template.FuncMap{"quote": strconv.Quote}).Parse(source)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return format.Source(buf.Bytes())
}

// goName converts a wire field name to an exported Go identifier.
func goName(name string) string {
	parts := strings.FieldsFunc(name, func(r rune) bool { return r == '_' || r == '-' })
	var b strings.Builder
	for _, part := range parts {
		runes := []rune(part)
		b.WriteRune(unicode.ToUpper(runes[0]))
		b.WriteString(strings.ToLower(string(runes[1:])))
	}
	result := b.String()
	if result == "" {
		return "Field"
	}
	if unicode.IsDigit([]rune(result)[0]) {
		return "Field" + result
	}
	return result
}

func goType(wireType string) (string, error) {
	switch wireType {
	case "str":
		return "string", nil
	case "float":
		return "float64", nil
	case "datetime":
		return "Date", nil
	case "str|float":
		return "FlexFloat", nil
	default:
		return "", fmt.Errorf("unsupported field type %q", wireType)
	}
}

func jsonTag(f field) string {
	suffix := ",omitempty"
	if f.Type == "datetime" {
		suffix = ",omitzero"
	}
	return "json:" + strconv.Quote(f.Name+suffix)
}

func goGeometryType(wire string) (string, error) {
	switch wire {
	case "POLYGON":
		return "GeomPolygon", nil
	case "LINESTRING":
		return "GeomLineString", nil
	case "POINT":
		return "GeomPoint", nil
	case "MULTITYPE":
		return "GeomGeometryCollection", nil
	default:
		return "", fmt.Errorf("unsupported geometry type %q", wire)
	}
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "autogen: "+format+"\n", args...)
	os.Exit(1)
}

var optionsTemplate = strings.Join([]string{
	"// Code generated by internal/autogen; DO NOT EDIT.",
	"",
	"package nspd",
	"",
	"{{range .}}",
	"// {{.Name}} holds the NSPD options of category {{.Category}} (title key {{.TitleKey}}).",
	"type {{.Name}} struct {",
	"\tBaseOptions",
	"{{range .Fields}}\t{{if .Title}}// {{.Title}}",
	"{{end}}\t{{.GoName}} {{.GoType}} `{{.Tag}}`",
	"{{end}}\tExtra map[string]any `json:\"-\"`",
	"}",
	"",
	"// UnmarshalJSON decodes options and captures unknown keys in Extra.",
	"func (o *{{.Name}}) UnmarshalJSON(data []byte) error {",
	"\ttype alias {{.Name}}",
	"\tvar value alias",
	"\textras, err := decodeOptions(data, &value)",
	"\tif err != nil {",
	"\t\treturn err",
	"\t}",
	"\t*o = {{.Name}}(value)",
	"\to.Extra = extras",
	"\treturn nil",
	"}",
	"",
	"// MarshalJSON encodes the options, merging Extra back into the object.",
	"func (o {{.Name}}) MarshalJSON() ([]byte, error) {",
	"\ttype alias {{.Name}}",
	"\treturn marshalOptions(alias(o), o.Extra)",
	"}",
	"",
	"// GetBaseOptions exposes the fields common to every options object.",
	"func (o {{.Name}}) GetBaseOptions() BaseOptions { return o.BaseOptions }",
	"",
	"{{end}}",
}, "\n")

var layersTemplate = strings.Join([]string{
	"// Code generated by internal/autogen; DO NOT EDIT.",
	"",
	"package nspd",
	"",
	"import \"encoding/json\"",
	"",
	"{{range .}}",
	"// {{.Name}} is the typed feature of layer {{quote .Title}}.",
	"type {{.Name}} struct {",
	"\tFeatureOf[Options{{.CategoryID}}]",
	"}",
	"",
	"func ({{.Name}}) LayerMeta() LayerMeta { return {{.MetaVar}} }",
	"",
	"var {{.MetaVar}} = LayerMeta{",
	"\tTitle:                 {{quote .Title}},",
	"\tLayerTreeID:           {{.LayerTreeID}},",
	"\tLayerID:               {{.LayerID}},",
	"\tLayerType:             {{quote .LayerType}},",
	"\tGeometryType:          {{.GoGeometryType}},",
	"\tLayerName:             {{quote .LayerName}},",
	"\tLayerVisibleByDefault: {{.LayerVisibleByDefault}},",
	"\tCategoryID:            {{.CategoryID}},",
	"}",
	"",
	"func cast{{.LayerID}}(f Feature) (Layer, error) {",
	"\traw, err := json.Marshal(f)",
	"\tif err != nil {",
	"\t\treturn nil, err",
	"\t}",
	"\tvar typed {{.Name}}",
	"\tif err := json.Unmarshal(raw, &typed); err != nil {",
	"\t\treturn nil, err",
	"\t}",
	"\treturn &typed, nil",
	"}",
	"",
	"{{end}}",
	"func init() {",
	"{{range .}}\tRegisterLayer(NewLayerDef({{.MetaVar}}, cast{{.LayerID}}))",
	"{{end}}}",
}, "\n")

var titlesTemplate = strings.Join([]string{
	"// Code generated by internal/autogen; DO NOT EDIT.",
	"",
	"package nspd",
	"",
	"// LayerTitles lists every layer title known to the registry.",
	"var LayerTitles = []string{",
	"{{range .}}\t{{quote .Title}},",
	"{{end}}}",
}, "\n")
