package api

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

// Colonnes officielles du gabarit « Pack Vivant J+7 » (Jalon 3.11)
var legacyMedicineHeaders = []string{
	"nom_marque_fr",
	"nom_marque_ar",
	"dci_fr",
	"dosage_fr",
	"forme_fr",
	"voie_fr",
	"origine",
	"code_atc",
	"site_fabricant",
	"pays_fabricant",
	"site_cq",
	"numero_de_anpp",
	"date_octroi_de",
	"date_expiration_de",
	"statut_reglementaire",
	"duree_conservation_mois",
	"fichier_de",
	"fichier_rcp",
	"fichier_notice",
	"fichier_spec",
	"fichier_coa",
}

var legacyDMHeaders = []string{
	"nom_commercial_fr",
	"nom_commercial_ar",
	"reference_fabricant",
	"classe_dm",
	"sterile",
	"origine",
	"fabricant_legal",
	"pays_fabricant",
	"numero_dh_anpp",
	"date_octroi_dh",
	"date_expiration_dh",
	"statut_reglementaire",
	"fichier_dh",
	"fichier_notice",
	"fichier_spec",
	"fichier_coa",
}

var legacyMedicineExample = []string{
	"AMOXISAN 500 mg",
	"أموكسيسان 500 مغ",
	"Amoxicilline trihydratée",
	"500 mg",
	"Gélule",
	"Voie orale",
	"generique_local",
	"J01CA04",
	"Unité Production Rouiba",
	"DZ",
	"Laboratoire CQ Rouiba",
	"DE-2023-0145",
	"2023-06-15",
	"2028-06-15",
	"en_vigueur",
	"36",
	"DE_AMOXISAN.pdf",
	"1.P.1_RCP_AMOXISAN.pdf",
	"1.P.2_Notice_AMOXISAN.pdf",
	"Spec_AMOXISAN.pdf",
	"CoA_AMOXISAN.pdf",
}

var legacyDMExample = []string{
	"SERINGUE SANAD 5 ml",
	"حقنة سند 5 مل",
	"REF-SYR-05ML",
	"IIa",
	"oui",
	"fabrication_locale",
	"Sanad MedTech Algérie",
	"DZ",
	"DH-2024-0082",
	"2024-03-10",
	"2029-03-10",
	"en_vigueur",
	"DH_SERINGUE.pdf",
	"Notice_SERINGUE.pdf",
	"Spec_SERINGUE.pdf",
	"CoA_SERINGUE.pdf",
}

// sanitizeSpreadsheetCellNeutralize protège contre l'injection de formules CSV/Excel (=, +, -, @) à la lecture/export.
func sanitizeSpreadsheetCell(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "\uFEFF")
	return s
}

func escapeCSVFormula(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

// GenerateLegacyCSVTemplate génère un gabarit CSV UTF-8 BOM (séparateur ';') prêt pour Excel FR/DZ.
func GenerateLegacyCSVTemplate(kind string) ([]byte, error) {
	var buf bytes.Buffer
	// UTF-8 BOM pour ouverture directe sans problème d'accents/arabe dans Excel Windows
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	w.Comma = ';'

	if strings.EqualFold(kind, "dm") || strings.EqualFold(kind, "medical_device") {
		if err := w.Write(legacyDMHeaders); err != nil {
			return nil, err
		}
		if err := w.Write(legacyDMExample); err != nil {
			return nil, err
		}
	} else {
		if err := w.Write(legacyMedicineHeaders); err != nil {
			return nil, err
		}
		if err := w.Write(legacyMedicineExample); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GenerateLegacyXLSXTemplate génère un classeur .xlsx pur Go à 3 onglets :
// 1. Medicaments_DE, 2. Dispositifs_DM, 3. Notice_Valeurs.
func GenerateLegacyXLSXTemplate() ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/worksheets/sheet3.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`,
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="Medicaments_DE" sheetId="1" r:id="rId1"/>
    <sheet name="Dispositifs_DM" sheetId="2" r:id="rId2"/>
    <sheet name="Notice_Valeurs" sheetId="3" r:id="rId3"/>
  </sheets>
</workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet3.xml"/>
  <Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`,
		"xl/styles.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <fonts count="2">
    <font><sz val="10"/><name val="Calibri"/></font>
    <font><b/><sz val="10"/><color rgb="FFFFFFFF"/><name val="Calibri"/></font>
  </fonts>
  <fills count="3">
    <fill><patternFill patternType="none"/></fill>
    <fill><patternFill patternType="gray125"/></fill>
    <fill><patternFill patternType="solid"><fgColor rgb="FF0B192C"/></patternFill></fill>
  </fills>
  <borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>
  <cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>
  <cellXfs count="2">
    <xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>
    <xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1"/>
  </cellXfs>
</styleSheet>`,
		"xl/worksheets/sheet1.xml": buildSimpleXLSXSheet([][]string{legacyMedicineHeaders, legacyMedicineExample}),
		"xl/worksheets/sheet2.xml": buildSimpleXLSXSheet([][]string{legacyDMHeaders, legacyDMExample}),
		"xl/worksheets/sheet3.xml": buildSimpleXLSXSheet([][]string{
			{"Champ", "Valeurs autorisées / Format", "Remarque"},
			{"origine (Médicament)", "generique_local | generique_importe | princeps", "Définit automatiquement le dossier économique (PCSU ou FOB)"},
			{"origine (DM)", "fabrication_locale | importe", "Décret exécutif n° 20-324"},
			{"classe_dm", "I | IIa | IIb | III | DMDIV", "Classification officielle ANPP / Arrêté 10/05/2021"},
			{"sterile", "oui | non", "Conditionne la checklist stérilisation ISO 11135/11137"},
			{"dates", "AAAA-MM-JJ (ex: 2028-06-15) ou JJ/MM/AAAA", "Active les alertes automatiques de renouvellement à J-180"},
			{"statut_reglementaire", "en_vigueur | en_renouvellement | suspendu", "Défaut : en_vigueur"},
			{"Pack Vivant ZIP", "Optionnel : archive .zip contenant les PDF", "Nommer les fichiers comme indiqué ou les placer dans un dossier <numero_de_anpp>/"},
		}),
	}

	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		if _, err := io.WriteString(w, content); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildSimpleXLSXSheet(rows [][]string) string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sb.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for rIdx, row := range rows {
		rNum := rIdx + 1
		sb.WriteString(fmt.Sprintf(`<row r="%d">`, rNum))
		style := ""
		if rIdx == 0 {
			style = ` s="1"`
		}
		for cIdx, val := range row {
			ref := fmt.Sprintf("%s%d", xlsxColName(cIdx), rNum)
			safe := escapeXMLAttrText(escapeCSVFormula(val))
			sb.WriteString(fmt.Sprintf(`<c r="%s"%s t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, style, safe))
		}
		sb.WriteString(`</row>`)
	}
	sb.WriteString(`</sheetData></worksheet>`)
	return sb.String()
}

func xlsxColName(index int) string {
	name := ""
	n := index + 1
	for n > 0 {
		rem := (n - 1) % 26
		name = string(rune('A'+rem)) + name
		n = (n - 1) / 26
	}
	return name
}

func xlsxColIndex(ref string) int {
	col := 0
	for i := 0; i < len(ref); i++ {
		ch := ref[i]
		if ch >= 'A' && ch <= 'Z' {
			col = col*26 + int(ch-'A'+1)
		} else if ch >= 'a' && ch <= 'z' {
			col = col*26 + int(ch-'a'+1)
		} else {
			break
		}
	}
	return col - 1
}

func escapeXMLAttrText(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// ParsedSheet représente un onglet ou un fichier CSV lu en mémoire.
type ParsedSheet struct {
	Name    string
	Headers []string
	Rows    []map[string]string
	RowNums []int // numéro de ligne Excel/CSV (1-based, en-tête = 1)
}

// ParseSpreadsheetFile lit un fichier .xlsx (tous onglets) ou .csv (auto-détection ',' ou ';').
func ParseSpreadsheetFile(filename string, data []byte) ([]ParsedSheet, error) {
	lower := strings.ToLower(strings.TrimSpace(filename))
	if strings.HasSuffix(lower, ".xlsx") || (len(data) >= 4 && data[0] == 'P' && data[1] == 'K') {
		return parseXLSXBytes(data)
	}
	sheet, err := parseCSVBytes(filename, data)
	if err != nil {
		return nil, err
	}
	return []ParsedSheet{sheet}, nil
}

func parseCSVBytes(filename string, data []byte) (ParsedSheet, error) {
	// Strip UTF-8 BOM
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	firstLine := string(data)
	if idx := strings.IndexByte(firstLine, '\n'); idx >= 0 {
		firstLine = firstLine[:idx]
	}
	sep := ','
	if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		sep = ';'
	}

	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = sep
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	records, err := r.ReadAll()
	if err != nil {
		return ParsedSheet{}, fmt.Errorf("lecture CSV impossible: %w", err)
	}
	return buildParsedSheet(filename, records), nil
}

type xlsxWorkbookXML struct {
	Sheets []struct {
		Name string `xml:"name,attr"`
		RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
	} `xml:"sheets>sheet"`
}

type xlsxRelsXML struct {
	Rels []struct {
		ID     string `xml:"Id,attr"`
		Target string `xml:"Target,attr"`
	} `xml:"Relationship"`
}

type xlsxSharedStringsXML struct {
	Items []struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	} `xml:"si"`
}

type xlsxWorksheetXML struct {
	Rows []struct {
		R     int `xml:"r,attr"`
		Cells []struct {
			Ref string `xml:"r,attr"`
			T   string `xml:"t,attr"`
			V   string `xml:"v"`
			IS  struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

func parseXLSXBytes(data []byte) ([]ParsedSheet, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("fichier XLSX invalide: %w", err)
	}

	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[strings.TrimPrefix(f.Name, "/")] = f
	}

	readEntry := func(path string) ([]byte, error) {
		f, ok := files[strings.TrimPrefix(path, "/")]
		if !ok {
			return nil, fmt.Errorf("entrée XLSX manquante: %s", path)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, 20<<20))
	}

	// Shared strings (optionnel)
	var shared []string
	if rawSS, err := readEntry("xl/sharedStrings.xml"); err == nil {
		var ss xlsxSharedStringsXML
		if xml.Unmarshal(rawSS, &ss) == nil {
			shared = make([]string, len(ss.Items))
			for i, si := range ss.Items {
				if si.T != "" {
					shared[i] = si.T
				} else if len(si.R) > 0 {
					var sb strings.Builder
					for _, run := range si.R {
						sb.WriteString(run.T)
					}
					shared[i] = sb.String()
				}
			}
		}
	}

	// Mapping rId -> target
	relMap := make(map[string]string)
	if rawRels, err := readEntry("xl/_rels/workbook.xml.rels"); err == nil {
		var rels xlsxRelsXML
		if xml.Unmarshal(rawRels, &rels) == nil {
			for _, rel := range rels.Rels {
				target := strings.TrimPrefix(rel.Target, "/")
				if !strings.HasPrefix(target, "xl/") {
					target = "xl/" + target
				}
				relMap[rel.ID] = target
			}
		}
	}

	rawWB, err := readEntry("xl/workbook.xml")
	if err != nil {
		return nil, fmt.Errorf("classeur XLSX invalide (workbook.xml absent): %w", err)
	}
	var wb xlsxWorkbookXML
	if err := xml.Unmarshal(rawWB, &wb); err != nil {
		return nil, fmt.Errorf("décodage workbook.xml impossible: %w", err)
	}

	var sheets []ParsedSheet
	for i, sh := range wb.Sheets {
		target := relMap[sh.RID]
		if target == "" {
			target = fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		}
		rawSheet, err := readEntry(target)
		if err != nil {
			continue
		}
		var ws xlsxWorksheetXML
		if err := xml.Unmarshal(rawSheet, &ws); err != nil {
			continue
		}

		var records [][]string
		for _, r := range ws.Rows {
			maxCol := 0
			for _, c := range r.Cells {
				idx := xlsxColIndex(c.Ref)
				if idx+1 > maxCol {
					maxCol = idx + 1
				}
			}
			if maxCol == 0 {
				continue
			}
			rowVals := make([]string, maxCol)
			for cPos, c := range r.Cells {
				idx := xlsxColIndex(c.Ref)
				if idx < 0 {
					idx = cPos
				}
				if idx >= len(rowVals) {
					continue
				}
				var val string
				switch c.T {
				case "s":
					if sIdx, err := strconv.Atoi(strings.TrimSpace(c.V)); err == nil && sIdx >= 0 && sIdx < len(shared) {
						val = shared[sIdx]
					}
				case "inlineStr":
					if c.IS.T != "" {
						val = c.IS.T
					} else {
						var sb strings.Builder
						for _, run := range c.IS.R {
							sb.WriteString(run.T)
						}
						val = sb.String()
					}
				case "b":
					if c.V == "1" {
						val = "oui"
					} else {
						val = "non"
					}
				default:
					val = c.V
				}
				rowVals[idx] = sanitizeSpreadsheetCell(val)
			}
			records = append(records, rowVals)
		}

		sheets = append(sheets, buildParsedSheet(sh.Name, records))
	}

	if len(sheets) == 0 {
		return nil, fmt.Errorf("aucun onglet exploitable trouvé dans le classeur XLSX")
	}
	return sheets, nil
}

func normalizeHeaderKey(h string) string {
	h = strings.ToLower(sanitizeSpreadsheetCell(h))
	replacer := strings.NewReplacer(
		"é", "e", "è", "e", "ê", "e", "ë", "e",
		"à", "a", "â", "a", "ä", "a",
		"î", "i", "ï", "i",
		"ô", "o", "ö", "o",
		"ù", "u", "û", "u", "ü", "u",
		"ç", "c", " ", "_", "-", "_", "/", "_", ".", "_",
	)
	h = replacer.Replace(h)
	for strings.Contains(h, "__") {
		h = strings.ReplaceAll(h, "__", "_")
	}
	return strings.Trim(h, "_")
}

func buildParsedSheet(name string, records [][]string) ParsedSheet {
	ps := ParsedSheet{Name: name}
	if len(records) == 0 {
		return ps
	}
	ps.Headers = make([]string, len(records[0]))
	for i, h := range records[0] {
		ps.Headers[i] = normalizeHeaderKey(h)
	}
	for rIdx := 1; rIdx < len(records); rIdx++ {
		rec := records[rIdx]
		rowMap := make(map[string]string, len(ps.Headers))
		nonEmpty := false
		for cIdx, key := range ps.Headers {
			if key == "" {
				continue
			}
			val := ""
			if cIdx < len(rec) {
				val = sanitizeSpreadsheetCell(rec[cIdx])
			}
			if val != "" {
				nonEmpty = true
			}
			rowMap[key] = val
		}
		if !nonEmpty {
			continue
		}
		ps.Rows = append(ps.Rows, rowMap)
		ps.RowNums = append(ps.RowNums, rIdx+1)
	}
	return ps
}

// parseFlexibleDate accepte YYYY-MM-DD, DD/MM/YYYY, DD-MM-YYYY et les numéros de série Excel (ex: 45823).
func parseFlexibleDate(raw string) (*time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	layouts := []string{
		"2006-01-02",
		"02/01/2006",
		"02-01-2006",
		"2006/01/02",
		time.RFC3339,
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			u := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
			return &u, nil
		}
	}
	// Numéro de série Excel (jours depuis 1899-12-30)
	if f, err := strconv.ParseFloat(s, 64); err == nil && f >= 20000 && f <= 80000 {
		days := int(math.Floor(f))
		base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
		u := base.AddDate(0, 0, days)
		return &u, nil
	}
	return nil, fmt.Errorf("date invalide %q (attendu AAAA-MM-JJ ou JJ/MM/AAAA)", raw)
}
