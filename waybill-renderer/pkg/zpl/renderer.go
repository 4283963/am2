package zpl

import (
	"fmt"
	"strings"

	"waybill-renderer/pkg/template"
)

type ZPLRenderer struct {
	templateEngine *template.TemplateEngine
}

func NewZPLRenderer(te *template.TemplateEngine) *ZPLRenderer {
	if te == nil {
		panic("template engine must not be nil")
	}
	return &ZPLRenderer{
		templateEngine: te,
	}
}

func (r *ZPLRenderer) Render(carrier string, data map[string]interface{}) (string, error) {
	if carrier == "" {
		return "", fmt.Errorf("carrier must not be empty")
	}

	tmpl, err := r.templateEngine.LoadTemplate(carrier)
	if err != nil {
		return "", err
	}
	if tmpl == nil {
		return "", template.ErrNilTemplate
	}

	renderedData, err := r.templateEngine.RenderTemplateData(tmpl, data)
	if err != nil {
		return "", fmt.Errorf("render template data failed: %w", err)
	}

	var zpl strings.Builder

	zpl.WriteString("^XA")
	zpl.WriteString("\n")

	if tmpl.ZPLConfig.LabelWidth > 0 {
		zpl.WriteString(fmt.Sprintf("^PW%d\n", tmpl.ZPLConfig.LabelWidth))
	}
	if tmpl.ZPLConfig.LabelLength > 0 {
		zpl.WriteString(fmt.Sprintf("^LL%d\n", tmpl.ZPLConfig.LabelLength))
	}

	for _, field := range tmpl.Fields.Field {
		value := getFieldValue(field, renderedData, data)

		switch field.Type {
		case "text":
			zpl.WriteString(r.renderTextField(field, value))
		case "barcode":
			zpl.WriteString(r.renderBarcodeField(field, value))
		case "qrcode":
			zpl.WriteString(r.renderQRCodeField(field, value))
		case "line":
			zpl.WriteString(r.renderLineField(field))
		case "rect":
			zpl.WriteString(r.renderRectField(field))
		}
	}

	zpl.WriteString("^XZ")

	return zpl.String(), nil
}

func getFieldValue(field template.Field, renderedData map[string]interface{}, originalData map[string]interface{}) string {
	if val, ok := renderedData[field.Name]; ok {
		return fmt.Sprintf("%v", val)
	}

	if originalData != nil {
		if val := template.GetNestedValue(originalData, field.Name); val != nil {
			return fmt.Sprintf("%v", val)
		}
	}

	return field.Value
}

func (r *ZPLRenderer) renderTextField(field template.Field, value string) string {
	var zpl strings.Builder

	font := "A"
	if field.Font != "" {
		font = field.Font
	}

	fontSize := 20
	if field.FontSize > 0 {
		fontSize = field.FontSize
	}

	x := int(field.X * 8)
	y := int(field.Y * 8)

	zpl.WriteString(fmt.Sprintf("^FO%d,%d", x, y))
	zpl.WriteString(fmt.Sprintf("^A%sN,%d,%d", font, fontSize, fontSize/2))

	if field.Width > 0 {
		w := int(field.Width * 8)
		h := int(field.Height * 8)
		if h == 0 {
			h = fontSize + 10
		}
		zpl.WriteString(fmt.Sprintf("^FB%d,%d,0,%s,0", w, 1, strings.ToUpper(field.GetAlign())))
	}

	zpl.WriteString(fmt.Sprintf("^FD%s^FS", escapeZPL(value)))
	zpl.WriteString("\n")

	return zpl.String()
}

func (r *ZPLRenderer) renderBarcodeField(field template.Field, value string) string {
	var zpl strings.Builder

	x := int(field.X * 8)
	y := int(field.Y * 8)

	height := 50
	if field.Height > 0 {
		height = int(field.Height * 8)
	}

	zpl.WriteString(fmt.Sprintf("^FO%d,%d", x, y))
	zpl.WriteString(fmt.Sprintf("^BY2,3,%d", height))
	zpl.WriteString("^BCN,,Y,N,N")
	zpl.WriteString(fmt.Sprintf("^FD%s^FS", value))
	zpl.WriteString("\n")

	return zpl.String()
}

func (r *ZPLRenderer) renderQRCodeField(field template.Field, value string) string {
	var zpl strings.Builder

	x := int(field.X * 8)
	y := int(field.Y * 8)

	size := 5
	if field.Width > 0 {
		size = int(field.Width / 10)
		if size < 1 {
			size = 1
		}
	}

	zpl.WriteString(fmt.Sprintf("^FO%d,%d", x, y))
	zpl.WriteString(fmt.Sprintf("^BQN,2,%d,Q,7", size))
	zpl.WriteString(fmt.Sprintf("^FDQA,%s^FS", value))
	zpl.WriteString("\n")

	return zpl.String()
}

func (r *ZPLRenderer) renderLineField(field template.Field) string {
	var zpl strings.Builder

	x := int(field.X * 8)
	y := int(field.Y * 8)
	w := int(field.Width * 8)

	zpl.WriteString(fmt.Sprintf("^FO%d,%d^GB%d,2,2^FS", x, y, w))
	zpl.WriteString("\n")

	return zpl.String()
}

func (r *ZPLRenderer) renderRectField(field template.Field) string {
	var zpl strings.Builder

	x := int(field.X * 8)
	y := int(field.Y * 8)
	w := int(field.Width * 8)
	h := int(field.Height * 8)

	zpl.WriteString(fmt.Sprintf("^FO%d,%d^GB%d,%d,2^FS", x, y, w, h))
	zpl.WriteString("\n")

	return zpl.String()
}

func escapeZPL(s string) string {
	s = strings.ReplaceAll(s, "^", "\\^")
	s = strings.ReplaceAll(s, "~", "\\~")
	return s
}

func GenerateSimpleZPL(data map[string]interface{}) (string, error) {
	if data == nil {
		data = make(map[string]interface{})
	}

	var zpl strings.Builder

	orderNo, _ := data["order_no"].(string)
	recipient, _ := data["recipient"].(map[string]interface{})

	zpl.WriteString("^XA\n")
	zpl.WriteString("^PW800\n")
	zpl.WriteString("^LL1200\n")

	zpl.WriteString("^FO50,50^A0N,50,50^FD快递面单^FS\n")

	zpl.WriteString("^FO50,120^A0N,30,30^FD订单号:^FS\n")
	zpl.WriteString(fmt.Sprintf("^FO200,120^A0N,30,30^FD%s^FS\n", orderNo))

	if recipient != nil {
		if name, ok := recipient["name"].(string); ok {
			zpl.WriteString("^FO50,170^A0N,30,30^FD收件人:^FS\n")
			zpl.WriteString(fmt.Sprintf("^FO200,170^A0N,30,30^FD%s^FS\n", name))
		}

		if phone, ok := recipient["phone"].(string); ok {
			zpl.WriteString("^FO50,220^A0N,30,30^FD电话:^FS\n")
			zpl.WriteString(fmt.Sprintf("^FO200,220^A0N,30,30^FD%s^FS\n", phone))
		}

		if address, ok := recipient["address"].(string); ok {
			zpl.WriteString("^FO50,270^A0N,30,30^FD地址:^FS\n")
			zpl.WriteString(fmt.Sprintf("^FO200,270^A0N,30,30^FB400,3,0,L,0^FD%s^FS\n", address))
		}
	}

	zpl.WriteString(fmt.Sprintf("^FO50,400^BY3^BCN,100,Y,N,N^FD%s^FS\n", orderNo))

	zpl.WriteString("^XZ")

	return zpl.String(), nil
}
