package ged

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"strings"
	"testing"
)

func buildTestZip(files map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	_ = zw.Close()
	return buf.Bytes()
}

func TestExtractText_DOCX_Bilingual(t *testing.T) {
	docx := buildTestZip(map[string]string{
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:r><w:t>Notice Patient Amoxicilline 500mg — Stérilisation ISO 11135</w:t></w:r></w:p>
    <w:p><w:r><w:t>نشرة المريض: أموكسيسيلين 500 ملغ</w:t></w:r></w:p>
  </w:body>
</w:document>`,
	})

	txt := ExtractText("notice.docx", docx)
	if !strings.Contains(txt, "Amoxicilline 500mg") {
		t.Fatalf("texte français non extrait du DOCX : %q", txt)
	}
	if !strings.Contains(txt, "أموكسيسيلين") {
		t.Fatalf("texte arabe non extrait du DOCX : %q", txt)
	}
}

func TestExtractText_XLSX(t *testing.T) {
	xlsx := buildTestZip(map[string]string{
		"xl/sharedStrings.xml": `<?xml version="1.0" encoding="UTF-8"?>
<sst><si><t>Lot LOT-2609-A4</t></si><si><t>Acétonitrile HPLC</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet><sheetData><row><c t="s"><v>0</v></c><c><v>355000</v></c></row></sheetData></worksheet>`,
	})

	txt := ExtractText("controle.xlsx", xlsx)
	if !strings.Contains(txt, "LOT-2609-A4") || !strings.Contains(txt, "Acétonitrile") || !strings.Contains(txt, "355000") {
		t.Fatalf("contenu XLSX incomplet : %q", txt)
	}
}

func TestExtractText_PDF_CompressedStream(t *testing.T) {
	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	_, _ = zw.Write([]byte("BT /F1 12 Tf 72 720 Td (Certificat BPF ISO 13485:2016) Tj ET"))
	_ = zw.Close()

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n1 0 obj\n<< /Filter /FlateDecode >>\nstream\n")
	pdf.Write(compressed.Bytes())
	pdf.WriteString("\nendstream\nendobj\n%%EOF")

	txt := ExtractText("certificat.pdf", pdf.Bytes())
	if !strings.Contains(txt, "Certificat BPF ISO 13485:2016") {
		t.Fatalf("texte PDF compressé non extrait : %q", txt)
	}
}

func TestExtractText_SanitizeNul(t *testing.T) {
	txt := ExtractText("notes.txt", []byte("Lot\x00 Conforme   \x00   ANPP"))
	if strings.Contains(txt, "\x00") || txt != "Lot Conforme ANPP" {
		t.Fatalf("nettoyage inattendu : %q", txt)
	}
}
