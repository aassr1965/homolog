package domain

import (
	"testing"
	"time"
)

func TestNotesANPP2026_ChecklistRequirements(t *testing.T) {
	// 1. CTD Fabrication Locale (NF) : 1.A.10 (Note 44-2026) et 3.2.R.2.TA (Note 60-2026) doivent être [E]
	nfItems := GenerateCTDChecklist(ProcedureNF, OriginGeneriqueLocal, false)
	var has1A10, has32R2TA bool
	for _, it := range nfItems {
		if it.ItemCode == "1.A.10" && it.IsMandatory && it.RequirementLevel == RequirementExiged {
			has1A10 = true
		}
		if it.ItemCode == "3.2.R.2.TA" && it.IsMandatory && it.RequirementLevel == RequirementExiged {
			has32R2TA = true
		}
	}
	if !has1A10 {
		t.Fatal("1.A.10 (Note ANPP 44-2026 — situation fiscale) doit être obligatoire [E] sur CTD NF")
	}
	if !has32R2TA {
		t.Fatal("3.2.R.2.TA (Note ANPP 60-2026 — transfert analytique) doit être obligatoire [E] sur CTD NF")
	}

	// 2. CTD Importation (NI) : 1.A.10 [E], mais 3.2.R.2.TA doit être NA
	niItems := GenerateCTDChecklist(ProcedureNI, OriginGeneriqueImporte, false)
	for _, it := range niItems {
		if it.ItemCode == "3.2.R.2.TA" && it.IsMandatory {
			t.Fatal("3.2.R.2.TA ne doit pas être obligatoire pour un produit importé NI")
		}
	}

	// 3. DM Checklist : DM.A.6 (Note 44-2026) et DM.T.4 (Note 62-2026) doivent être obligatoires
	dmItems := GenerateDMChecklist("IIb", true)
	var hasDMA6, hasDMT4 bool
	for _, it := range dmItems {
		if it.ItemCode == "DM.A.6" && it.IsMandatory {
			hasDMA6 = true
		}
		if it.ItemCode == "DM.T.4" && it.IsMandatory {
			hasDMT4 = true
		}
	}
	if !hasDMA6 {
		t.Fatal("DM.A.6 (Note ANPP 44-2026 — situation fiscale) manquant dans la checklist DM")
	}
	if !hasDMT4 {
		t.Fatal("DM.T.4 (Note ANPP 62-2026 — études de stabilité DM/DMDIV) manquant dans la checklist DM")
	}

	// 4. Corporate Fabrication : FAB.ENV.01 (Décret 24-196 / Note 13/MIPP/2026 — 11 juin 2027) obligatoire [E]
	fabItems := GenerateCorporateChecklist(CategoryFabrication, NatureOuvertureInitiale)
	hasICPE := false
	for _, it := range fabItems {
		if it.ItemCode == "FAB.ENV.01" && it.IsMandatory && it.RequirementLevel == "E" {
			hasICPE = true
		}
	}
	if !hasICPE {
		t.Fatal("FAB.ENV.01 (Décret 24-196 / Note 13/MIPP/2026) manquant dans la checklist Fabrication")
	}
}

func TestArrete14Fevrier2021_TwoThirdsShelfLifeRule(t *testing.T) {
	ddf := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ddp := time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC) // 3 ans (1096 jours)

	// Arrivée après 6 mois (~83% restant >= 66.7%) -> conforme
	arrivalOK := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	ratioOK, meetsOK, _ := EvaluateImportTwoThirdsRule(ddf, ddp, arrivalOK)
	if !meetsOK || ratioOK < 80.0 {
		t.Fatalf("attendu conforme >= 2/3, reçu ratio=%.1f%% meets=%v", ratioOK, meetsOK)
	}

	// Arrivée après 15 mois (~58% restant < 66.7%) -> non conforme
	arrivalKO := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)
	ratioKO, meetsKO, _ := EvaluateImportTwoThirdsRule(ddf, ddp, arrivalKO)
	if meetsKO || ratioKO >= 66.7 {
		t.Fatalf("attendu non conforme < 2/3, reçu ratio=%.1f%% meets=%v", ratioKO, meetsKO)
	}
}
