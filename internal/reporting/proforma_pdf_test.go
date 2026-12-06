package reporting

import (
	"bytes"
	"testing"
	"time"
)

func TestGenerateAlgerianProformaPDF(t *testing.T) {
	pdfBytes, err := GenerateAlgerianProformaPDF(ProformaInput{
		QuoteNumber:    "DEV-2026-AB12CD",
		IssuedAt:       time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC),
		ValidDays:      30,
		ClientCompany:  "Laboratoire Avenir Pharma",
		ClientContact:  "Dr. Nadia Khelifi",
		ClientEmail:    "nadia@avenirpharma.dz",
		ClientPhone:    "+213 550 00 00 00",
		PlanCode:       "suite_eqms",
		BillingCycle:   "annual",
		DeploymentMode: "dedicated_silo",
		OptionsSummary: "SMQ ISO 13485:2016 (eQMS) • Recherche FTS FR/AR",
		AmountHTDZD:    1200000,
		Notes:          "Paiement par virement bancaire sous 15 jours.",
	})
	if err != nil {
		t.Fatalf("GenerateAlgerianProformaPDF: %v", err)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("Attendu en-tête PDF %%PDF-, obtenu %q", string(pdfBytes[:8]))
	}
	if len(pdfBytes) < 1500 {
		t.Fatalf("PDF généré anormalement petit: %d octets", len(pdfBytes))
	}
	words := AmountDZDToFrenchWords(1428000)
	if words == "" {
		t.Fatalf("Conversion en toutes lettres vide")
	}
}
