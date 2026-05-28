package renderer

import (
	"errors"
	"fmt"
	"strings"

	"waybill-renderer/pkg/cache"
	"waybill-renderer/pkg/common"
	"waybill-renderer/pkg/pdf"
	"waybill-renderer/pkg/template"
	"waybill-renderer/pkg/unitconv"
	"waybill-renderer/pkg/zpl"
)

var (
	ErrInvalidFormat    = errors.New("invalid format, must be 'pdf' or 'zpl'")
	ErrInvalidCarrier   = errors.New("invalid or unsupported carrier")
	ErrMissingOrderNo   = errors.New("missing order number")
	ErrTemplateNotFound = template.ErrTemplateNotFound
)

type TemplateNotFoundError = template.TemplateNotFoundError

type RenderService struct {
	templateEngine *template.TemplateEngine
	pdfRenderer    *pdf.PDFRenderer
	zplRenderer    *zpl.ZPLRenderer
	cacheManager   *cache.CacheManager
}

func NewRenderService(templateBasePath string, cacheManager *cache.CacheManager) *RenderService {
	te := template.NewTemplateEngine(templateBasePath)
	return &RenderService{
		templateEngine: te,
		pdfRenderer:    pdf.NewPDFRenderer(te),
		zplRenderer:    zpl.NewZPLRenderer(te),
		cacheManager:   cacheManager,
	}
}

type RenderRequest struct {
	OrderNo   string                 `json:"order_no"`
	Carrier   string                 `json:"carrier"`
	Format    string                 `json:"format"`
	OrderData map[string]interface{} `json:"order_data"`
	SkipCache bool                   `json:"skip_cache,omitempty"`
}

type RenderResult struct {
	Content      []byte
	ContentType  string
	FromCache    bool
	WeightUnit   string
	WeightConverted bool
}

func (s *RenderService) Render(req *RenderRequest) (*RenderResult, error) {
	if req.OrderNo == "" {
		return nil, ErrMissingOrderNo
	}

	format := strings.ToLower(req.Format)
	if format != "pdf" && format != "zpl" {
		return nil, ErrInvalidFormat
	}

	carrier := strings.ToLower(req.Carrier)
	if carrier == "" {
		return nil, fmt.Errorf("%w: carrier name is empty", ErrInvalidCarrier)
	}

	if !req.SkipCache {
		if entry, found, err := s.cacheManager.Get(req.OrderNo, format, carrier); err == nil && found {
			return &RenderResult{
				Content:     entry.Content,
				ContentType: entry.ContentType,
				FromCache:   true,
			}, nil
		}
	}

	processedData, weightUnit, weightConverted := s.processWeightUnitConversion(req.OrderData)

	var content []byte
	var contentType string
	var err error

	switch format {
	case "pdf":
		content, err = s.renderPDF(carrier, processedData)
		contentType = "application/pdf"
	case "zpl":
		var zplContent string
		zplContent, err = s.renderZPL(carrier, processedData)
		content = []byte(zplContent)
		contentType = "text/plain"
	}

	if err != nil {
		common.ErrorLogger.Printf("Render error for order %s: %v", req.OrderNo, err)
		return nil, err
	}

	if !req.SkipCache {
		if err := s.cacheManager.Set(req.OrderNo, format, carrier, content, contentType); err != nil {
			common.ErrorLogger.Printf("Cache set error for order %s: %v", req.OrderNo, err)
		}
	}

	return &RenderResult{
		Content:         content,
		ContentType:     contentType,
		FromCache:       false,
		WeightUnit:      weightUnit,
		WeightConverted: weightConverted,
	}, nil
}

func (s *RenderService) processWeightUnitConversion(data map[string]interface{}) (map[string]interface{}, string, bool) {
	if data == nil {
		return data, "kg", false
	}

	processedData := deepCopyMap(data)

	destinationCountry := getDestinationCountry(processedData)
	if destinationCountry == "" {
		return processedData, "kg", false
	}

	weightPaths := []string{
		"goods.weight",
		"weight",
		"package.weight",
		"parcel.weight",
	}

	converted := false
	finalUnit := "kg"

	for _, path := range weightPaths {
		weightVal := getNestedValue(processedData, path)
		if weightVal == nil {
			continue
		}

		weight, ok := parseWeight(weightVal)
		if !ok {
			continue
		}

		result := unitconv.ConvertWeightForCountry(weight, unitconv.UnitKilogram, destinationCountry)

		setNestedValue(processedData, path, result.DisplayWeight)

		unitPath := strings.TrimSuffix(path, ".weight") + ".weight_unit"
		labelPath := strings.TrimSuffix(path, ".weight") + ".weight_label"

		setNestedValue(processedData, unitPath, result.DisplayLabel)
		setNestedValue(processedData, labelPath, result.DisplayLabel)

		processedData["weight_unit"] = result.DisplayLabel
		processedData["weight_label"] = result.DisplayLabel

		if result.Converted {
			converted = true
		}
		finalUnit = result.DisplayLabel
	}

	return processedData, finalUnit, converted
}

func getDestinationCountry(data map[string]interface{}) string {
	countryPaths := []string{
		"recipient.country",
		"receiver.country",
		"destination.country",
		"address.country",
		"recipient.country_code",
		"receiver.country_code",
	}

	for _, path := range countryPaths {
		if val := getNestedValue(data, path); val != nil {
			if str, ok := val.(string); ok && str != "" {
				return str
			}
		}
	}

	return ""
}

func parseWeight(val interface{}) (float64, bool) {
	switch v := val.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case string:
		var result float64
		if _, err := fmt.Sscanf(v, "%f", &result); err == nil {
			return result, true
		}
		return 0, false
	default:
		return 0, false
	}
}

func deepCopyMap(m map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(m))
	for k, v := range m {
		result[k] = deepCopyValue(v)
	}
	return result
}

func deepCopyValue(v interface{}) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		return deepCopyMap(val)
	case []interface{}:
		arr := make([]interface{}, len(val))
		for i, item := range val {
			arr[i] = deepCopyValue(item)
		}
		return arr
	default:
		return v
	}
}

func getNestedValue(data map[string]interface{}, path string) interface{} {
	parts := strings.Split(path, ".")
	var current interface{} = data

	for _, part := range parts {
		if current == nil {
			return nil
		}

		switch v := current.(type) {
		case map[string]interface{}:
			current = v[part]
		default:
			return nil
		}
	}

	return current
}

func setNestedValue(data map[string]interface{}, path string, value interface{}) {
	parts := strings.Split(path, ".")
	if len(parts) == 0 {
		return
	}

	if len(parts) == 1 {
		data[parts[0]] = value
		return
	}

	current := data
	for i := 0; i < len(parts)-1; i++ {
		if _, ok := current[parts[i]]; !ok {
			current[parts[i]] = make(map[string]interface{})
		}

		if m, ok := current[parts[i]].(map[string]interface{}); ok {
			current = m
		} else {
			return
		}
	}

	current[parts[len(parts)-1]] = value
}

func (s *RenderService) renderPDF(carrier string, data map[string]interface{}) ([]byte, error) {
	tmpl, err := s.templateEngine.LoadTemplate(carrier)
	if err != nil {
		return nil, err
	}
	if tmpl == nil {
		return nil, template.ErrNilTemplate
	}

	return s.pdfRenderer.Render(carrier, data)
}

func (s *RenderService) renderZPL(carrier string, data map[string]interface{}) (string, error) {
	tmpl, err := s.templateEngine.LoadTemplate(carrier)
	if err != nil {
		return "", err
	}
	if tmpl == nil {
		return "", template.ErrNilTemplate
	}

	return s.zplRenderer.Render(carrier, data)
}

func (s *RenderService) InvalidateCache(orderNo string) error {
	return s.cacheManager.ClearByOrder(orderNo)
}

func (s *RenderService) GetCarriers() []string {
	return []string{"debang", "sf-express"}
}

func (s *RenderService) GetTemplateEngine() *template.TemplateEngine {
	return s.templateEngine
}
