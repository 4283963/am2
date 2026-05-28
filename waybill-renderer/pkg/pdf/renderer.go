package pdf

import (
	"bytes"
	"fmt"

	"github.com/jung-kurt/gofpdf"
	"waybill-renderer/pkg/common"
	"waybill-renderer/pkg/template"
)

type PDFRenderer struct {
	templateEngine *template.TemplateEngine
}

func NewPDFRenderer(te *template.TemplateEngine) *PDFRenderer {
	if te == nil {
		panic("template engine must not be nil")
	}
	return &PDFRenderer{
		templateEngine: te,
	}
}

func (r *PDFRenderer) Render(carrier string, data map[string]interface{}) ([]byte, error) {
	if carrier == "" {
		return nil, fmt.Errorf("carrier must not be empty")
	}

	tmpl, err := r.templateEngine.LoadTemplate(carrier)
	if err != nil {
		return nil, err
	}
	if tmpl == nil {
		return nil, template.ErrNilTemplate
	}

	renderedData, err := r.templateEngine.RenderTemplateData(tmpl, data)
	if err != nil {
		return nil, fmt.Errorf("render template data failed: %w", err)
	}

	orientation := "P"
	if tmpl.Orientation == "landscape" {
		orientation = "L"
	}

	pdf := gofpdf.New(orientation, "mm", "A4", "")
	pdf.SetMargins(tmpl.Layout.MarginLeft, tmpl.Layout.MarginTop, tmpl.Layout.MarginRight)
	pdf.AddPage()

	pdf.SetFont("Arial", "", 12)

	for _, field := range tmpl.Fields.Field {
		value := getFieldValue(field, renderedData, data)

		switch field.Type {
		case "text":
			r.renderTextField(pdf, field, value)
		case "barcode":
			r.renderBarcode(pdf, field, value)
		case "qrcode":
			r.renderQRCode(pdf, field, value)
		case "line":
			r.renderLine(pdf, field)
		case "rect":
			r.renderRect(pdf, field)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("pdf output failed: %w", err)
	}

	return buf.Bytes(), nil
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

func (r *PDFRenderer) renderTextField(pdf *gofpdf.Fpdf, field template.Field, value string) {
	style := ""
	if field.Bold {
		style = "B"
	}

	pdf.SetFont(field.GetFont(), style, float64(field.GetFontSize()))

	x := field.X
	y := field.Y
	w := field.Width
	h := field.Height
	if h == 0 {
		h = 8
	}

	align := "L"
	if field.GetAlign() == "center" {
		align = "C"
	} else if field.GetAlign() == "right" {
		align = "R"
	}

	if w > 0 {
		pdf.SetXY(x, y)
		pdf.MultiCell(w, h, value, "", align, false)
	} else {
		pdf.SetXY(x, y)
		pdf.CellFormat(0, h, value, "", 0, align, false, 0, "")
	}
}

func (r *PDFRenderer) renderBarcode(pdf *gofpdf.Fpdf, field template.Field, value string) {
	w := field.Width
	if w == 0 {
		w = 50
	}
	h := field.Height
	if h == 0 {
		h = 20
	}

	pdf.SetFont("Courier", "", 10)
	pdf.SetXY(field.X, field.Y)
	pdf.CellFormat(w, 5, value, "", 0, "C", false, 0, "")

	pdf.SetDrawColor(0, 0, 0)
	barcodeY := field.Y + 6
	barWidth := 0.5
	barCount := len(value) * 3

	for i := 0; i < barCount; i++ {
		if i%3 == 0 {
			pdf.Rect(field.X+float64(i)*barWidth, barcodeY, barWidth, h-6, "F")
		}
	}
}

func (r *PDFRenderer) renderQRCode(pdf *gofpdf.Fpdf, field template.Field, value string) {
	size := field.Width
	if size == 0 {
		size = 30
	}

	pdf.SetFont("Arial", "", 10)
	pdf.SetXY(field.X, field.Y)
	pdf.CellFormat(size, 5, "QR:", "", 0, "L", false, 0, "")

	pdf.Rect(field.X, field.Y+6, size, size, "D")
}

func (r *PDFRenderer) renderLine(pdf *gofpdf.Fpdf, field template.Field) {
	pdf.SetDrawColor(0, 0, 0)
	pdf.Line(field.X, field.Y, field.X+field.Width, field.Y)
}

func (r *PDFRenderer) renderRect(pdf *gofpdf.Fpdf, field template.Field) {
	pdf.SetDrawColor(0, 0, 0)
	pdf.Rect(field.X, field.Y, field.Width, field.Height, "D")
}

func GenerateSimplePDF(data map[string]interface{}) ([]byte, error) {
	if data == nil {
		data = make(map[string]interface{})
	}

	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	pdf.SetFont("Arial", "B", 16)

	common.InfoLogger.Printf("Generating PDF for order: %v", data["order_no"])

	orderNo, _ := data["order_no"].(string)
	recipient, _ := data["recipient"].(map[string]interface{})

	pdf.Cell(40, 10, "快递面单")
	pdf.Ln(15)

	pdf.SetFont("Arial", "B", 12)
	pdf.Cell(40, 8, "订单号:")
	pdf.SetFont("Arial", "", 12)
	pdf.Cell(0, 8, orderNo)
	pdf.Ln(10)

	if recipient != nil {
		pdf.SetFont("Arial", "B", 12)
		pdf.Cell(40, 8, "收件人:")
		pdf.SetFont("Arial", "", 12)
		if name, ok := recipient["name"].(string); ok {
			pdf.Cell(0, 8, name)
		}
		pdf.Ln(8)

		pdf.SetFont("Arial", "B", 12)
		pdf.Cell(40, 8, "电话:")
		pdf.SetFont("Arial", "", 12)
		if phone, ok := recipient["phone"].(string); ok {
			pdf.Cell(0, 8, phone)
		}
		pdf.Ln(8)

		pdf.SetFont("Arial", "B", 12)
		pdf.Cell(40, 8, "地址:")
		pdf.SetFont("Arial", "", 12)
		if address, ok := recipient["address"].(string); ok {
			pdf.MultiCell(0, 8, address, "", "L", false)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
