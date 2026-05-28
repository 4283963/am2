package template

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"text/template"
)

var (
	ErrTemplateNotFound = errors.New("template not found")
	ErrInvalidTemplate  = errors.New("invalid template")
	ErrNilTemplate      = errors.New("template is nil")
)

type TemplateNotFoundError struct {
	Carrier  string
	Path     string
	BasePath string
}

func (e *TemplateNotFoundError) Error() string {
	return fmt.Sprintf("template not found for carrier %q: path %q (base: %q)", e.Carrier, e.Path, e.BasePath)
}

func (e *TemplateNotFoundError) Unwrap() error {
	return ErrTemplateNotFound
}

func (e *TemplateNotFoundError) Is(target error) bool {
	return target == ErrTemplateNotFound
}

type WaybillTemplate struct {
	XMLName     xml.Name  `xml:"waybill"`
	ID          string    `xml:"id,attr"`
	Name        string    `xml:"name,attr"`
	Carrier     string    `xml:"carrier,attr"`
	Width       float64   `xml:"width,attr"`
	Height      float64   `xml:"height,attr"`
	Orientation string    `xml:"orientation,attr"`
	Layout      Layout    `xml:"layout"`
	Fields      Fields    `xml:"fields"`
	ZPLConfig   ZPLConfig `xml:"zpl-config"`
}

type Layout struct {
	MarginTop    float64 `xml:"margin-top,attr"`
	MarginBottom float64 `xml:"margin-bottom,attr"`
	MarginLeft   float64 `xml:"margin-left,attr"`
	MarginRight  float64 `xml:"margin-right,attr"`
}

type Fields struct {
	Field []Field `xml:"field"`
}

type Field struct {
	Name     string  `xml:"name,attr"`
	Type     string  `xml:"type,attr"`
	X        float64 `xml:"x,attr"`
	Y        float64 `xml:"y,attr"`
	Width    float64 `xml:"width,attr,omitempty"`
	Height   float64 `xml:"height,attr,omitempty"`
	FontSize int     `xml:"font-size,attr,omitempty"`
	Font     string  `xml:"font,attr,omitempty"`
	Bold     bool    `xml:"bold,attr,omitempty"`
	Align    string  `xml:"align,attr,omitempty"`
	Format   string  `xml:"format,attr,omitempty"`
	Value    string  `xml:",chardata"`
}

type ZPLConfig struct {
	Density       int    `xml:"density,attr"`
	LabelWidth    int    `xml:"label-width,attr"`
	LabelLength   int    `xml:"label-length,attr"`
	PrintSpeed    string `xml:"print-speed,attr"`
	MediaTracking string `xml:"media-tracking,attr"`
}

type TemplateEngine struct {
	basePath  string
	templates map[string]*WaybillTemplate
}

func NewTemplateEngine(basePath string) *TemplateEngine {
	absPath, err := filepath.Abs(basePath)
	if err != nil {
		absPath = basePath
	}
	return &TemplateEngine{
		basePath:  absPath,
		templates: make(map[string]*WaybillTemplate),
	}
}

func (e *TemplateEngine) GetBasePath() string {
	return e.basePath
}

func (e *TemplateEngine) LoadTemplate(carrier string) (*WaybillTemplate, error) {
	if carrier == "" {
		return nil, &TemplateNotFoundError{
			Carrier:  "",
			Path:     filepath.Join(e.basePath, ".xml"),
			BasePath: e.basePath,
		}
	}

	carrier = strings.ToLower(carrier)

	if tmpl, ok := e.templates[carrier]; ok {
		if tmpl == nil {
			delete(e.templates, carrier)
		} else {
			return tmpl, nil
		}
	}

	templatePath := filepath.Join(e.basePath, carrier+".xml")

	if _, err := os.Stat(templatePath); os.IsNotExist(err) {
		return nil, &TemplateNotFoundError{
			Carrier:  carrier,
			Path:     templatePath,
			BasePath: e.basePath,
		}
	}

	data, err := os.ReadFile(templatePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read template file %q: %w", templatePath, err)
	}

	var tmpl WaybillTemplate
	if err := xml.Unmarshal(data, &tmpl); err != nil {
		return nil, fmt.Errorf("%w: file %q: %v", ErrInvalidTemplate, templatePath, err)
	}

	if tmpl.Carrier == "" {
		tmpl.Carrier = carrier
	}

	e.templates[carrier] = &tmpl
	return &tmpl, nil
}

func (e *TemplateEngine) RenderTemplateData(tmpl *WaybillTemplate, data map[string]interface{}) (map[string]interface{}, error) {
	if tmpl == nil {
		return nil, ErrNilTemplate
	}

	if len(tmpl.Fields.Field) == 0 {
		return make(map[string]interface{}), nil
	}

	result := make(map[string]interface{}, len(tmpl.Fields.Field))

	for _, field := range tmpl.Fields.Field {
		value := field.Value
		if strings.Contains(value, "{{") && strings.Contains(value, "}}") {
			rendered, err := renderValue(value, data)
			if err != nil {
				result[field.Name] = value
			} else {
				result[field.Name] = rendered
			}
		} else {
			result[field.Name] = value
		}
	}

	return result, nil
}

func renderValue(templateStr string, data map[string]interface{}) (string, error) {
	tmpl, err := template.New("field").Parse(templateStr)
	if err != nil {
		return "", err
	}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func GetNestedValue(data map[string]interface{}, path string) interface{} {
	if data == nil {
		return ""
	}

	parts := strings.Split(path, ".")
	var current interface{} = data

	for _, part := range parts {
		if current == nil {
			return ""
		}

		switch v := current.(type) {
		case map[string]interface{}:
			current = v[part]
		default:
			rv := reflect.ValueOf(current)
			if rv.Kind() == reflect.Map {
				mapValue := rv.MapIndex(reflect.ValueOf(part))
				if mapValue.IsValid() {
					current = mapValue.Interface()
				} else {
					return ""
				}
			} else {
				return ""
			}
		}
	}

	if current == nil {
		return ""
	}

	return current
}

func (f *Field) GetFontSize() int {
	if f.FontSize > 0 {
		return f.FontSize
	}
	return 12
}

func (f *Field) GetFont() string {
	if f.Font != "" {
		return f.Font
	}
	return "Arial"
}

func (f *Field) GetAlign() string {
	if f.Align != "" {
		return f.Align
	}
	return "left"
}
