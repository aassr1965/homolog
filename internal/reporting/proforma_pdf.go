package reporting

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

// ProformaInput contient les données nécessaires à la génération d'une Facture Proforma algérienne en PDF.
type ProformaInput struct {
	QuoteNumber    string
	IssuedAt       time.Time
	ValidDays      int
	ClientCompany  string
	ClientContact  string
	ClientEmail    string
	ClientPhone    string
	PlanCode       string
	BillingCycle   string
	DeploymentMode string
	OptionsSummary string
	AmountHTDZD    int64
	Notes          string
}

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func formatDZDAmount(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	var out []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ' ')
		}
		out = append(out, byte(c))
	}
	if neg {
		return "-" + string(out) + " DZD"
	}
	return string(out) + " DZD"
}

// AmountDZDToFrenchWords convertit un montant entier en DZD en toutes lettres (français réglementaire).
func AmountDZDToFrenchWords(n int64) string {
	if n == 0 {
		return "zéro dinar algérien"
	}
	if n < 0 {
		return "moins " + AmountDZDToFrenchWords(-n)
	}
	parts := []string{}
	scales := []struct {
		val      int64
		singular string
		plural   string
	}{
		{1_000_000_000, "milliard", "milliards"},
		{1_000_000, "million", "millions"},
		{1_000, "mille", "mille"},
	}
	rem := n
	for _, sc := range scales {
		if rem >= sc.val {
			q := rem / sc.val
			rem %= sc.val
			if sc.val == 1_000 && q == 1 {
				parts = append(parts, "mille")
			} else {
				w := convertBelow1000(q)
				unit := sc.singular
				if q > 1 {
					unit = sc.plural
				}
				parts = append(parts, w+" "+unit)
			}
		}
	}
	if rem > 0 {
		parts = append(parts, convertBelow1000(rem))
	}
	res := strings.Join(parts, " ")
	if n == 1 {
		return res + " dinar algérien"
	}
	return res + " dinars algériens"
}

func convertBelow1000(n int64) string {
	units := []string{"", "un", "deux", "trois", "quatre", "cinq", "six", "sept", "huit", "neuf",
		"dix", "onze", "douze", "treize", "quatorze", "quinze", "seize", "dix-sept", "dix-huit", "dix-neuf"}
	tens := []string{"", "", "vingt", "trente", "quarante", "cinquante", "soixante", "soixante", "quatre-vingt", "quatre-vingt"}

	var parts []string
	if n >= 100 {
		c := n / 100
		n %= 100
		if c == 1 {
			parts = append(parts, "cent")
		} else if n == 0 {
			parts = append(parts, units[c]+" cents")
		} else {
			parts = append(parts, units[c]+" cent")
		}
	}
	if n > 0 {
		if n < 20 {
			parts = append(parts, units[n])
		} else {
			d := n / 10
			u := n % 10
			switch {
			case d == 7 || d == 9:
				if u == 1 && d == 7 {
					parts = append(parts, "soixante-et-onze")
				} else {
					parts = append(parts, tens[d]+"-"+units[10+u])
				}
			case d == 8 && u == 0:
				parts = append(parts, "quatre-vingts")
			case u == 0:
				parts = append(parts, tens[d])
			case u == 1 && d != 8:
				parts = append(parts, tens[d]+"-et-un")
			default:
				parts = append(parts, tens[d]+"-"+units[u])
			}
		}
	}
	return strings.Join(parts, " ")
}

// GenerateAlgerianProformaPDF génère une Facture Proforma PDF A4 conforme aux mentions fiscales algériennes (Décret 05-468).
func GenerateAlgerianProformaPDF(in ProformaInput) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(14, 14, 14)
	pdf.SetAutoPageBreak(true, 16)
	pdf.AddPage()
	tr := pdf.UnicodeTranslatorFromDescriptor("")

	if in.IssuedAt.IsZero() {
		in.IssuedAt = time.Now()
	}
	if in.ValidDays <= 0 {
		in.ValidDays = 30
	}
	quoteNum := strings.TrimSpace(in.QuoteNumber)
	if quoteNum == "" {
		quoteNum = "BROUILLON"
	}

	editorName := envOrDefault("EDITOR_LEGAL_NAME", "SANAD PHARMA SARL (Éditeur Progiciel)")
	editorAddr := envOrDefault("EDITOR_ADDRESS", "Alger, Algérie")
	editorRC := envOrDefault("EDITOR_RC", "RC : À configurer (EDITOR_RC)")
	editorNIF := envOrDefault("EDITOR_NIF", "NIF : À configurer (EDITOR_NIF)")
	editorNIS := envOrDefault("EDITOR_NIS", "NIS : À configurer (EDITOR_NIS)")
	editorAI := envOrDefault("EDITOR_AI", "AI : À configurer (EDITOR_AI)")
	editorRIB := envOrDefault("EDITOR_BANK_RIB", "RIB : À configurer (EDITOR_BANK_RIB)")

	// En-tête Émetteur & Titre Proforma
	pdf.SetFillColor(2, 132, 199)
	pdf.Rect(14, 14, 182, 2.5, "F")
	pdf.Ln(5)

	yTop := pdf.GetY()
	pdf.SetFont("Helvetica", "B", 14)
	pdf.SetTextColor(2, 132, 199)
	pdf.CellFormat(100, 7, tr(editorName), "", 2, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(51, 65, 85)
	pdf.CellFormat(100, 4.5, tr(editorAddr), "", 2, "L", false, 0, "")
	pdf.CellFormat(100, 4.5, tr(editorRC+"  |  "+editorAI), "", 2, "L", false, 0, "")
	pdf.CellFormat(100, 4.5, tr(editorNIF+"  |  "+editorNIS), "", 2, "L", false, 0, "")
	pdf.CellFormat(100, 4.5, tr(editorRIB), "", 2, "L", false, 0, "")

	pdf.SetXY(118, yTop)
	pdf.SetFont("Helvetica", "B", 14)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(78, 7, tr("FACTURE PROFORMA"), "", 2, "R", false, 0, "")
	pdf.SetFont("Helvetica", "B", 10)
	pdf.SetTextColor(2, 132, 199)
	pdf.CellFormat(78, 5.5, tr("N° : "+quoteNum), "", 2, "R", false, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	pdf.SetTextColor(51, 65, 85)
	pdf.CellFormat(78, 4.5, tr("Date d'émission : "+in.IssuedAt.Format("02/01/2006")), "", 2, "R", false, 0, "")
	pdf.CellFormat(78, 4.5, tr(fmt.Sprintf("Validité : %d jours (jusqu'au %s)", in.ValidDays, in.IssuedAt.AddDate(0, 0, in.ValidDays).Format("02/01/2006"))), "", 2, "R", false, 0, "")

	pdf.SetY(yTop + 30)
	pdf.Ln(2)

	// Cadre Client / Destinataire
	pdf.SetFillColor(248, 250, 252)
	pdf.SetDrawColor(203, 213, 225)
	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(182, 6.5, tr("  CLIENT / DESTINATAIRE"), "LTR", 1, "L", true, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	clientLines := fmt.Sprintf("Raison sociale : %s\nContact : %s   |   Email : %s   |   Tél : %s\nMode de déploiement souhaité : %s",
		in.ClientCompany, in.ClientContact, in.ClientEmail, in.ClientPhone, in.DeploymentMode)
	pdf.MultiCell(182, 5, tr(clientLines), "LBR", "L", true)
	pdf.Ln(6)

	// Tableau des prestations
	pdf.SetFillColor(226, 232, 240)
	pdf.SetFont("Helvetica", "B", 9)
	pdf.CellFormat(84, 7.5, tr("Désignation de la prestation"), "1", 0, "L", true, 0, "")
	pdf.CellFormat(24, 7.5, tr("Cycle"), "1", 0, "C", true, 0, "")
	pdf.CellFormat(14, 7.5, tr("Qté"), "1", 0, "C", true, 0, "")
	pdf.CellFormat(30, 7.5, tr("P.U. HT"), "1", 0, "R", true, 0, "")
	pdf.CellFormat(30, 7.5, tr("Montant HT"), "1", 1, "R", true, 0, "")

	opts := strings.TrimSpace(in.OptionsSummary)
	if opts == "" {
		opts = "Socle standard"
	}
	desig := fmt.Sprintf("Licence SANAD PHARMA — Forfait %s\nOptions incluses : %s", in.PlanCode, opts)

	pdf.SetFont("Helvetica", "", 9)
	xStart, yStart := pdf.GetX(), pdf.GetY()
	pdf.MultiCell(84, 5, tr(desig), "1", "L", false)
	rowH := pdf.GetY() - yStart
	pdf.SetXY(xStart+84, yStart)
	pdf.CellFormat(24, rowH, tr(in.BillingCycle), "1", 0, "C", false, 0, "")
	pdf.CellFormat(14, rowH, "1", "1", 0, "C", false, 0, "")
	pdf.CellFormat(30, rowH, tr(formatDZDAmount(in.AmountHTDZD)), "1", 0, "R", false, 0, "")
	pdf.CellFormat(30, rowH, tr(formatDZDAmount(in.AmountHTDZD)), "1", 1, "R", false, 0, "")

	pdf.Ln(5)

	// Récapitulatif fiscal algérien (HT, TVA 19%, TTC)
	tva := (in.AmountHTDZD * 19) / 100
	ttc := in.AmountHTDZD + tva

	pdf.SetX(116)
	pdf.SetFont("Helvetica", "", 9.5)
	pdf.CellFormat(44, 6.5, tr("Total HT"), "1", 0, "L", false, 0, "")
	pdf.CellFormat(36, 6.5, tr(formatDZDAmount(in.AmountHTDZD)), "1", 1, "R", false, 0, "")

	pdf.SetX(116)
	pdf.CellFormat(44, 6.5, tr("TVA (19 %)"), "1", 0, "L", false, 0, "")
	pdf.CellFormat(36, 6.5, tr(formatDZDAmount(tva)), "1", 1, "R", false, 0, "")

	pdf.SetX(116)
	pdf.SetFillColor(240, 249, 255)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.SetTextColor(2, 132, 199)
	pdf.CellFormat(44, 7.5, tr("Total TTC (DZD)"), "1", 0, "L", true, 0, "")
	pdf.CellFormat(36, 7.5, tr(formatDZDAmount(ttc)), "1", 1, "R", true, 0, "")

	pdf.Ln(6)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Helvetica", "B", 9)
	words := AmountDZDToFrenchWords(ttc)
	pdf.MultiCell(182, 5, tr("Arrêtée la présente facture proforma à la somme toutes taxes comprises de :\n"+strings.ToUpper(words[:1])+words[1:]+" TTC."), "", "L", false)

	pdf.Ln(4)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(71, 85, 105)
	conds := "Modalités de règlement : Par virement bancaire ou chèque certifié (exonéré de droit de timbre conformément à l'art. 258 du Code du Timbre).\n"
	if strings.TrimSpace(in.Notes) != "" {
		conds += "Conditions particulières : " + strings.TrimSpace(in.Notes) + "\n"
	}
	conds += "Mention réglementaire : La présente facture proforma ne vaut pas facture définitive. L'activation du compte et le provisionnement de l'espace interviennent après acceptation écrite du client."
	pdf.MultiCell(182, 4.5, tr(conds), "T", "L", false)

	pdf.Ln(10)
	pdf.SetFont("Helvetica", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(91, 6, tr("Accord Client (Date, Cachet & Signature)"), "", 0, "L", false, 0, "")
	pdf.CellFormat(91, 6, tr("Pour l'Éditeur SANAD PHARMA (Cachet & Signature)"), "", 1, "R", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
