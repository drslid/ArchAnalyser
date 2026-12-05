package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/png" // diagram size
	"io"
	"strings"
	"time"

	"archanalyser/internal/graph"
)

// The Word version of the dossier is plain WordprocessingML (ECMA-376) written here: a document,
// its styles, core properties and the diagram, zipped. A4 landscape like the HTML document.

const (
	pageWidth   = 16838 // A4 landscape, twentieths of a point
	pageHeight  = 11906
	pageMargin  = 850 // 15 mm
	textWidth   = pageWidth - 2*pageMargin
	emuPerTwip  = 635 // DrawingML units
	maxImageEMU = int64(textWidth) * emuPerTwip
	maxImageH   = int64(pageHeight-2*pageMargin-1400) * emuPerTwip // room for the heading
)

var wordLang = map[string]string{"en": "en-US", "fr": "fr-FR", "de": "de-DE", "es": "es-ES", "it": "it-IT", "pt": "pt-PT", "ru": "ru-RU", "ar": "ar-SA", "zh": "zh-CN"}

var sevFill = map[string]string{"high": "F9DEDC", "medium": "FFE4B3", "low": "E8EAED", "info": "D3E3FD"}

// DossierDOCX writes the architecture dossier as a Word document.
func DossierDOCX(w io.Writer, s *graph.Scan, scope map[string]bool, m Meta) error {
	v := buildDossier(s, scope, m)
	d := &docxWriter{rtl: v.Dir == "rtl"}
	d.para("Title", v.Title)
	d.para("Subtitle", v.Subtitle)
	d.para("Note", v.ReadOnly)
	for _, p := range v.Parts {
		d.para("Heading1", fmt.Sprintf("%d. %s", p.N, p.Title))
		if p.Intro != "" {
			d.para("", p.Intro)
		}
		if len(p.Facts) > 0 {
			d.facts(p.Facts)
		}
		if p.Diagram {
			if err := d.image(v.png); err != nil {
				return err
			}
		}
		for _, t := range p.Tables {
			d.para("Heading2", t.Title)
			d.table(t)
			d.para("Note", t.More) // also separates two tables, which Word would merge
		}
		if p.Empty != "" {
			d.para("Note", p.Empty)
		}
	}
	d.para("Note", v.Generated)
	fmt.Fprintf(&d.b, `<w:sectPr><w:pgSz w:w="%d" w:h="%d" w:orient="landscape"/><w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="425" w:footer="425" w:gutter="0"/></w:sectPr>`,
		pageWidth, pageHeight, pageMargin, pageMargin, pageMargin, pageMargin)

	lang := wordLang[v.Lang]
	if lang == "" {
		lang = "en-US"
	}
	created := m.Generated
	if created.IsZero() {
		created = time.Now()
	}
	rels := `<Relationship Id="rIdStyles" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`
	if len(v.png) > 0 {
		rels += `<Relationship Id="rIdDiagram" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/diagram.png"/>`
	}
	files := []struct {
		name string
		data []byte
	}{
		{"[Content_Types].xml", []byte(xml.Header + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/>` +
			`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
			`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
			`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/></Types>`)},
		{"_rels/.rels", []byte(xml.Header + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>`)},
		{"docProps/core.xml", []byte(xml.Header + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
			`<dc:title>` + escape(v.Title+" · "+v.Subtitle) + `</dc:title><dc:creator>ArchAnalyser</dc:creator><dc:language>` + lang + `</dc:language>` +
			`<dcterms:created xsi:type="dcterms:W3CDTF">` + created.UTC().Format(time.RFC3339) + `</dcterms:created></cp:coreProperties>`)},
		{"word/_rels/document.xml.rels", []byte(xml.Header + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + rels + `</Relationships>`)},
		{"word/styles.xml", []byte(docxStyles(lang, d.rtl))},
		{"word/document.xml", []byte(xml.Header + `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
			`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
			`<w:body>` + d.b.String() + `</w:body></w:document>`)},
	}
	if len(v.png) > 0 {
		files = append(files, struct {
			name string
			data []byte
		}{"word/media/diagram.png", v.png})
	}
	z := zip.NewWriter(w)
	for _, f := range files {
		fw, err := z.Create(f.name)
		if err != nil {
			return err
		}
		if _, err := fw.Write(f.data); err != nil {
			return err
		}
	}
	return z.Close()
}

type docxWriter struct {
	b   strings.Builder
	rtl bool
}

// escape returns text safe in XML; characters XML cannot hold become U+FFFD.
func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func (d *docxWriter) pPr(style, jc string) string {
	if style == "" && jc == "" && !d.rtl {
		return ""
	}
	out := "<w:pPr>"
	if style != "" {
		out += `<w:pStyle w:val="` + style + `"/>`
	}
	if d.rtl {
		out += "<w:bidi/>"
	}
	if jc != "" {
		out += `<w:jc w:val="` + jc + `"/>`
	}
	return out + "</w:pPr>"
}

func run(text, rPr string) string {
	if text == "" {
		return ""
	}
	return "<w:r>" + rPr + `<w:t xml:space="preserve">` + escape(text) + "</w:t></w:r>"
}

func (d *docxWriter) para(style, text string) {
	if style == "Note" && text == "" {
		d.b.WriteString("<w:p/>")
		return
	}
	d.b.WriteString("<w:p>" + d.pPr(style, "") + run(text, "") + "</w:p>")
}

// end is the paragraph alignment of numbers: the end of the line in the reading direction.
func (d *docxWriter) end() string {
	if d.rtl {
		return "left"
	}
	return "right"
}

func (d *docxWriter) tableStart(cols int, header bool) {
	d.b.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="Grid"/>`)
	if d.rtl {
		d.b.WriteString("<w:bidiVisual/>")
	}
	d.b.WriteString(`<w:tblW w:w="5000" w:type="pct"/><w:tblLook w:val="0020" w:firstRow="` + map[bool]string{true: "1", false: "0"}[header] + `" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="1" w:noVBand="1"/></w:tblPr><w:tblGrid>`)
	for range cols {
		fmt.Fprintf(&d.b, `<w:gridCol w:w="%d"/>`, textWidth/cols)
	}
	d.b.WriteString("</w:tblGrid>")
}

func (d *docxWriter) cell(lines []string, fill, jc, rPr string) {
	d.b.WriteString("<w:tc><w:tcPr><w:tcW w:w=\"0\" w:type=\"auto\"/>")
	if fill != "" {
		d.b.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="` + fill + `"/>`)
	}
	d.b.WriteString("</w:tcPr>")
	if len(lines) == 0 {
		lines = []string{""}
	}
	for _, l := range lines {
		d.b.WriteString("<w:p>" + d.pPr("Cell", jc) + run(l, rPr) + "</w:p>")
	}
	d.b.WriteString("</w:tc>")
}

func (d *docxWriter) table(t docTable) {
	d.tableStart(len(t.Columns), true)
	d.b.WriteString("<w:tr><w:trPr><w:tblHeader/></w:trPr>")
	for _, c := range t.Columns {
		d.cell([]string{c.Label}, "F0F4F9", "", "<w:rPr><w:b/></w:rPr>")
	}
	d.b.WriteString("</w:tr>")
	for _, row := range t.Rows {
		d.b.WriteString("<w:tr><w:trPr><w:cantSplit/></w:trPr>")
		for _, c := range row {
			fill, jc, rPr := "", "", ""
			switch c.Kind {
			case "number":
				jc = d.end()
			case "code", "mono":
				rPr = `<w:rPr><w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:cs="Consolas"/></w:rPr>`
			}
			if c.Sev != "" {
				fill = sevFill[c.Sev]
			}
			d.cell(c.Lines, fill, jc, rPr)
		}
		d.b.WriteString("</w:tr>")
	}
	d.b.WriteString("</w:tbl>")
}

func (d *docxWriter) facts(facts [][2]string) {
	d.tableStart(2, false)
	for _, f := range facts {
		d.b.WriteString("<w:tr>")
		d.cell([]string{f[0]}, "F0F4F9", "", "<w:rPr><w:b/></w:rPr>")
		d.cell(strings.Split(f[1], "\n"), "", "", "")
		d.b.WriteString("</w:tr>")
	}
	d.b.WriteString("</w:tbl>")
	d.para("Note", "")
}

// image places the diagram at the text width, or lower when it is tall, keeping its proportions.
func (d *docxWriter) image(png []byte) error {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(png))
	if err != nil {
		return fmt.Errorf("diagram: %w", err)
	}
	if cfg.Width == 0 || cfg.Height == 0 {
		return fmt.Errorf("diagram: empty image")
	}
	cx := maxImageEMU
	cy := cx * int64(cfg.Height) / int64(cfg.Width)
	if cy > maxImageH {
		cy = maxImageH
		cx = cy * int64(cfg.Width) / int64(cfg.Height)
	}
	fmt.Fprintf(&d.b, `<w:p>%s<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/><wp:docPr id="1" name="Diagram"/>`+
		`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr>`+
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic>`+
		`<pic:nvPicPr><pic:cNvPr id="1" name="diagram.png"/><pic:cNvPicPr/></pic:nvPicPr>`+
		`<pic:blipFill><a:blip r:embed="rIdDiagram"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>`+
		`</pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`, d.pPr("", "center"), cx, cy, cx, cy)
	return nil
}

func docxStyles(lang string, rtl bool) string {
	bidi := ""
	if rtl {
		bidi = ` w:bidi="` + lang + `"`
	}
	style := func(id, name, pPr, rPr string) string {
		return `<w:style w:type="paragraph" w:styleId="` + id + `"><w:name w:val="` + name + `"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/>` +
			`<w:pPr>` + pPr + `</w:pPr><w:rPr>` + rPr + `</w:rPr></w:style>`
	}
	border := func(side string) string {
		return `<w:` + side + ` w:val="single" w:sz="4" w:space="0" w:color="C4C7C5"/>`
	}
	return xml.Header + `<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Microsoft YaHei" w:cs="Arial"/>` +
		`<w:sz w:val="20"/><w:szCs w:val="20"/><w:lang w:val="` + lang + `" w:eastAsia="zh-CN"` + bidi + `/></w:rPr></w:rPrDefault>` +
		`<w:pPrDefault><w:pPr><w:spacing w:after="80" w:line="264" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>` +
		style("Title", "Title", `<w:spacing w:after="60"/>`, `<w:sz w:val="48"/><w:szCs w:val="48"/>`) +
		style("Subtitle", "Subtitle", `<w:spacing w:after="60"/>`, `<w:color w:val="444746"/><w:sz w:val="26"/><w:szCs w:val="26"/>`) +
		style("Heading1", "heading 1", `<w:keepNext/><w:spacing w:before="360" w:after="120"/><w:outlineLvl w:val="0"/>`, `<w:b/><w:bCs/><w:sz w:val="32"/><w:szCs w:val="32"/>`) +
		style("Heading2", "heading 2", `<w:keepNext/><w:spacing w:before="240" w:after="80"/><w:outlineLvl w:val="1"/>`, `<w:b/><w:bCs/><w:sz w:val="24"/><w:szCs w:val="24"/>`) +
		style("Note", "Note", `<w:spacing w:after="120"/>`, `<w:color w:val="5F6368"/><w:sz w:val="16"/><w:szCs w:val="16"/>`) +
		style("Cell", "Table text", `<w:spacing w:after="0" w:line="240" w:lineRule="auto"/>`, `<w:sz w:val="16"/><w:szCs w:val="16"/>`) +
		`<w:style w:type="table" w:styleId="Grid"><w:name w:val="Table Grid"/><w:tblPr><w:tblBorders>` +
		border("top") + border("left") + border("bottom") + border("right") + border("insideH") + border("insideV") +
		`</w:tblBorders><w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:left w:w="80" w:type="dxa"/><w:bottom w:w="40" w:type="dxa"/><w:right w:w="80" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>` +
		`</w:styles>`
}
