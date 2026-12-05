package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/png"
	"io"
	"strings"
	"testing"
)

func testPNG(t *testing.T, w, h int) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func unzip(t *testing.T, data []byte) map[string]string {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(b)
	}
	return files
}

func TestDossierDOCX(t *testing.T) {
	s := sampleScan()
	s.Nodes[2].Name = "shop-api <b>&\"x\"\x01" // markup and a character XML cannot hold
	scope := map[string]bool{"lb": true, "svc": true, "sg": true, "internet": true}
	var buf bytes.Buffer
	if err := DossierDOCX(&buf, s, scope, Meta{Project: "Shop", Scope: "shop", Lang: "fr", Diagram: testPNG(t, 200, 100)}); err != nil {
		t.Fatal(err)
	}
	files := unzip(t, buf.Bytes())
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "docProps/core.xml", "word/_rels/document.xml.rels", "word/styles.xml", "word/document.xml", "word/media/diagram.png"} {
		data, ok := files[name]
		if !ok {
			t.Fatalf("missing %s", name)
		}
		if strings.HasSuffix(name, ".png") {
			continue
		}
		d := xml.NewDecoder(strings.NewReader(data))
		for {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s is not well-formed: %v", name, err)
			}
		}
	}
	doc := files["word/document.xml"]
	for _, want := range []string{"Dossier d&#39;architecture", "Shop · shop", "1. Contexte", "2. Schéma", "3. Flux", "4. Sécurité", "5. Constats",
		"Ressources par type", "Matrice des flux", "shop-api &lt;b&gt;&amp;&#34;x&#34;\uFFFD", `r:embed="rIdDiagram"`, `w:orient="landscape"`,
		fmt.Sprintf(`<wp:extent cx="%d" cy="%d"/>`, maxImageEMU, maxImageEMU/2)} {
		if !strings.Contains(doc, want) {
			t.Errorf("document misses %q", want)
		}
	}
	if strings.Contains(doc, "other &lt;script") {
		t.Error("a resource outside the scope is in the dossier")
	}
	if !strings.Contains(files["word/_rels/document.xml.rels"], `Target="media/diagram.png"`) || !strings.Contains(files["word/styles.xml"], `w:val="fr-FR"`) {
		t.Error("relationships or language")
	}

	// without diagram: no image part, a note says how to include it
	buf.Reset()
	if err := DossierDOCX(&buf, sampleScan(), nil, Meta{Project: "Shop", Lang: "en"}); err != nil {
		t.Fatal(err)
	}
	files = unzip(t, buf.Bytes())
	if _, ok := files["word/media/diagram.png"]; ok || strings.Contains(files["word/_rels/document.xml.rels"], "image") || !strings.Contains(files["word/document.xml"], "No diagram") {
		t.Error("dossier without diagram")
	}
}

func TestDossierHTML(t *testing.T) {
	var buf bytes.Buffer
	if err := DossierHTML(&buf, sampleScan(), nil, Meta{Project: "Shop", Lang: "ar", Diagram: testPNG(t, 10, 10)}); err != nil {
		t.Fatal(err)
	}
	doc := buf.String()
	for _, want := range []string{`dir="rtl"`, `<section id="context">`, `<section id="diagram" class="diagram">`, `src="data:image/png;base64,`, "other &lt;script&gt;", "sev-high", "box-sizing"} {
		if !strings.Contains(doc, want) {
			t.Errorf("dossier misses %q", want)
		}
	}
	if strings.Contains(doc, "<script") {
		t.Fatal("the dossier must not contain scripts")
	}
}
