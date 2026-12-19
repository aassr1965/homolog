package ged

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"encoding/xml"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const maxExtractedTextBytes = 512 * 1024 // Plafond sécurisé compatible PostgreSQL tsvector (< 1 Mo)

// ExtractText extrait le texte brut indexable (FR/AR) d'un fichier PDF, DOCX, XLSX ou texte pur sans dépendance externe.
func ExtractText(filename string, data []byte) string {
	if len(data) == 0 {
		return ""
	}
	ext := strings.ToLower(filepath.Ext(filename))
	var out string
	switch ext {
	case ".docx":
		out = extractDOCX(data)
	case ".xlsx":
		out = extractXLSX(data)
	case ".pdf":
		out = extractPDF(data)
	case ".txt", ".md", ".csv", ".json", ".log":
		out = string(data)
	case ".html", ".htm", ".xml":
		out = stripXMLTags(string(data))
	default:
		// Détection par signature magique si extension absente ou générique
		if bytes.HasPrefix(data, []byte("%PDF-")) {
			out = extractPDF(data)
		} else if utf8.Valid(data) {
			out = string(data)
		}
	}

	out = sanitizeExtractedText(out)
	if len(out) > maxExtractedTextBytes {
		out = out[:maxExtractedTextBytes]
		// Garantir une coupe UTF-8 propre
		for len(out) > 0 && !utf8.ValidString(out) {
			out = out[:len(out)-1]
		}
	}
	return out
}

func sanitizeExtractedText(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	s = strings.ToValidUTF8(s, " ")
	// Normalisation des espaces multiples tout en préservant les sauts de ligne
	spaceRe := regexp.MustCompile(`[ \t\r]+`)
	s = spaceRe.ReplaceAllString(s, " ")
	nlRe := regexp.MustCompile(`\n{3,}`)
	s = nlRe.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// maxTotalExtractBytes borne le volume cumulé décompressé sur l'ensemble des entrées d'une archive/PDF (anti zip-bomb CONC-02).
const maxTotalExtractBytes int64 = 16 * 1024 * 1024

func extractDOCX(data []byte) string {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	var sb strings.Builder
	remaining := maxTotalExtractBytes
	for _, f := range zr.File {
		if remaining <= 0 {
			break
		}
		if f.Name == "word/document.xml" ||
			(strings.HasPrefix(f.Name, "word/header") && strings.HasSuffix(f.Name, ".xml")) ||
			(strings.HasPrefix(f.Name, "word/footer") && strings.HasSuffix(f.Name, ".xml")) {
			rc, err := f.Open()
			if err != nil {
				continue
			}
			limit := int64(10 * 1024 * 1024)
			if remaining < limit {
				limit = remaining
			}
			xmlBytes, err := io.ReadAll(io.LimitReader(rc, limit))
			rc.Close()
			if err != nil {
				continue
			}
			remaining -= int64(len(xmlBytes))
			sb.WriteString(extractWordXMLText(xmlBytes))
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

func extractWordXMLText(xmlBytes []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(xmlBytes))
	var sb strings.Builder
	var inText bool
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" || t.Name.Local == "instrText" {
				inText = true
			}
		case xml.EndElement:
			if t.Name.Local == "t" || t.Name.Local == "instrText" {
				inText = false
			} else if t.Name.Local == "p" || t.Name.Local == "tr" {
				sb.WriteString("\n")
			} else if t.Name.Local == "tc" {
				sb.WriteString(" ")
			}
		case xml.CharData:
			if inText {
				sb.Write(t)
			}
		}
	}
	return sb.String()
}

func extractXLSX(data []byte) string {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	var sharedStrings []string
	var sb strings.Builder
	remaining := maxTotalExtractBytes

	// 1. Lire sharedStrings.xml en priorité
	for _, f := range zr.File {
		if remaining <= 0 {
			break
		}
		if f.Name == "xl/sharedStrings.xml" {
			rc, err := f.Open()
			if err == nil {
				limit := int64(10 * 1024 * 1024)
				if remaining < limit {
					limit = remaining
				}
				b, err := io.ReadAll(io.LimitReader(rc, limit))
				rc.Close()
				if err == nil {
					remaining -= int64(len(b))
					sharedStrings = parseSharedStrings(b)
					for _, s := range sharedStrings {
						sb.WriteString(s)
						sb.WriteString(" ")
					}
					sb.WriteString("\n")
				}
			}
			break
		}
	}

	// 2. Lire les feuilles inline (chaînes directes ou nombres)
	for _, f := range zr.File {
		if remaining <= 0 {
			break
		}
		if strings.HasPrefix(f.Name, "xl/worksheets/sheet") && strings.HasSuffix(f.Name, ".xml") {
			rc, err := f.Open()
			if err != nil {
				continue
			}
			limit := int64(10 * 1024 * 1024)
			if remaining < limit {
				limit = remaining
			}
			b, err := io.ReadAll(io.LimitReader(rc, limit))
			rc.Close()
			if err == nil {
				remaining -= int64(len(b))
				sb.WriteString(extractSheetInlineText(b))
				sb.WriteString("\n")
			}
		}
	}
	return sb.String()
}

func parseSharedStrings(xmlBytes []byte) []string {
	type si struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	}
	type sst struct {
		SI []si `xml:"si"`
	}
	var parsed sst
	if err := xml.Unmarshal(xmlBytes, &parsed); err != nil {
		return nil
	}
	res := make([]string, 0, len(parsed.SI))
	for _, item := range parsed.SI {
		if item.T != "" {
			res = append(res, item.T)
		} else if len(item.R) > 0 {
			var run strings.Builder
			for _, r := range item.R {
				run.WriteString(r.T)
			}
			res = append(res, run.String())
		}
	}
	return res
}

func extractSheetInlineText(xmlBytes []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(xmlBytes))
	var sb strings.Builder
	var inText bool
	var isSharedIdx bool
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "c" {
				isSharedIdx = false
				for _, attr := range t.Attr {
					if attr.Name.Local == "t" && attr.Value == "s" {
						isSharedIdx = true
					}
				}
			} else if t.Name.Local == "t" || (t.Name.Local == "v" && !isSharedIdx) {
				inText = true
			}
		case xml.EndElement:
			if t.Name.Local == "t" || t.Name.Local == "v" {
				inText = false
				sb.WriteString(" ")
			} else if t.Name.Local == "row" {
				sb.WriteString("\n")
			}
		case xml.CharData:
			if inText {
				sb.Write(t)
			}
		}
	}
	return sb.String()
}

var (
	pdfStreamRe = regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\n?endstream`)
	pdfBTETRe   = regexp.MustCompile(`(?s)BT\s(.*?)\sET`)
	pdfTJOrTjRe = regexp.MustCompile(`(?s)\[(.*?)\]\s*TJ|(\((?:\\.|[^\\()])*\)|<[0-9A-Fa-f\s]+>)\s*Tj`)
	pdfTJItemRe = regexp.MustCompile(`\((?:\\.|[^\\()])*\)|<[0-9A-Fa-f\s]+>|-?\d+(?:\.\d+)?`)
	pdfTextOpRe = regexp.MustCompile(`\((?:\\.|[^\\()])*\)|<[0-9A-Fa-f\s]+>`)
)

func extractPDF(data []byte) string {
	var sb strings.Builder
	remaining := maxTotalExtractBytes
	matches := pdfStreamRe.FindAllSubmatch(data, -1)
	for _, m := range matches {
		if remaining <= 0 {
			break
		}
		rawStream := m[1]
		content := rawStream
		if zr, err := zlib.NewReader(bytes.NewReader(rawStream)); err == nil {
			limit := int64(8 * 1024 * 1024)
			if remaining < limit {
				limit = remaining
			}
			decompressed, err := io.ReadAll(io.LimitReader(zr, limit))
			zr.Close()
			if err == nil && len(decompressed) > 0 {
				remaining -= int64(len(decompressed))
				content = decompressed
			}
		}
		btMatches := pdfBTETRe.FindAll(content, -1)
		for _, bt := range btMatches {
			extracted := extractBTBlock(bt)
			if extracted != "" {
				sb.WriteString(extracted)
				sb.WriteString("\n")
			}
		}
	}
	return sb.String()
}

// extractBTBlock décode proprement les tableaux TJ (sans couper les mots sur les micro-ajustements de kerning) et les opérateurs Tj.
func extractBTBlock(bt []byte) string {
	ops := pdfTJOrTjRe.FindAllSubmatch(bt, -1)
	if len(ops) == 0 {
		// Repli si un PDF utilise des opérateurs exotiques (' ou ")
		tokens := pdfTextOpRe.FindAll(bt, -1)
		var fallback strings.Builder
		for _, tok := range tokens {
			if d := decodePDFTextToken(tok); d != "" {
				fallback.WriteString(d)
			}
		}
		return strings.TrimSpace(fallback.String())
	}

	var sb strings.Builder
	for _, op := range ops {
		if len(op[1]) > 0 {
			// Tableau [ (mot) -12 (suite) -250 (autre) ] TJ
			items := pdfTJItemRe.FindAll(op[1], -1)
			for _, item := range items {
				if len(item) == 0 {
					continue
				}
				if item[0] == '(' || item[0] == '<' {
					sb.WriteString(decodePDFTextToken(item))
				} else {
					// Ajustement numérique de kerning (en millièmes d'em) : <= -160 correspond généralement à un espace mot
					if v, err := strconv.ParseFloat(string(item), 64); err == nil && v <= -160 {
						s := sb.String()
						if len(s) > 0 && s[len(s)-1] != ' ' && s[len(s)-1] != '\n' {
							sb.WriteByte(' ')
						}
					}
				}
			}
			sb.WriteByte('\n')
		} else if len(op[2]) > 0 {
			// Opérateur simple (...) Tj ou <...> Tj
			decoded := decodePDFTextToken(op[2])
			if decoded != "" {
				sb.WriteString(decoded)
				if !strings.HasSuffix(decoded, " ") && !strings.HasSuffix(decoded, "\n") {
					sb.WriteByte(' ')
				}
			}
		}
	}
	return strings.TrimSpace(sb.String())
}

func decodePDFTextToken(tok []byte) string {
	if len(tok) < 2 {
		return ""
	}
	// Chaîne hexadécimale <...> (souvent UTF-16BE pour l'arabe ou Unicode)
	if tok[0] == '<' && tok[len(tok)-1] == '>' {
		hexStr := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
				return -1
			}
			return r
		}, string(tok[1:len(tok)-1]))
		if len(hexStr)%2 != 0 {
			hexStr += "0"
		}
		raw, err := hex.DecodeString(hexStr)
		if err != nil {
			return ""
		}
		return decodePDFBytes(raw)
	}
	// Chaîne littérale (...)
	if tok[0] == '(' && tok[len(tok)-1] == ')' {
		inner := tok[1 : len(tok)-1]
		var buf bytes.Buffer
		for i := 0; i < len(inner); i++ {
			if inner[i] == '\\' && i+1 < len(inner) {
				i++
				switch inner[i] {
				case 'n':
					buf.WriteByte('\n')
				case 'r':
					buf.WriteByte('\r')
				case 't':
					buf.WriteByte('\t')
				case '(', ')', '\\':
					buf.WriteByte(inner[i])
				default:
					buf.WriteByte(inner[i])
				}
			} else {
				buf.WriteByte(inner[i])
			}
		}
		return decodePDFBytes(buf.Bytes())
	}
	return ""
}

func decodePDFBytes(raw []byte) string {
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		// UTF-16BE BOM
		u16 := make([]uint16, 0, (len(raw)-2)/2)
		for i := 2; i+1 < len(raw); i += 2 {
			u16 = append(u16, uint16(raw[i])<<8|uint16(raw[i+1]))
		}
		return string(utf16.Decode(u16))
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	// Fallback Latin-1 / Windows-1252 basique
	var sb strings.Builder
	for _, b := range raw {
		sb.WriteRune(rune(b))
	}
	return sb.String()
}

func stripXMLTags(s string) string {
	tagRe := regexp.MustCompile(`<[^>]+>`)
	return tagRe.ReplaceAllString(s, " ")
}
