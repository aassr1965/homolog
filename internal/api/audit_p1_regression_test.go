package api

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"homolog/internal/domain"
	"homolog/internal/repository"
)

func TestP1_ResolveFeeScheduleProcedureCode(t *testing.T) {
	cases := []struct {
		proc string
		prod string
		want string
	}{
		{"NI", "medicament", "generique_importe"},
		{"NF", "medicament", "generique_local"},
		{"RI", "medicament", "renouvellement"},
		{"RF", "medicament", "renouvellement"},
		{"MI", "medicament", "modification_majeure"},
		{"HOMOLOG_DM", "dm", "dm_classe_iia"},
	}
	for _, tc := range cases {
		if got := repository.ResolveFeeScheduleProcedureCode(tc.proc, tc.prod); got != tc.want {
			t.Errorf("LOG-04 ResolveFeeScheduleProcedureCode(%q, %q) = %q, attendu %q", tc.proc, tc.prod, got, tc.want)
		}
	}
}

func TestP1_GeneratePDTSignatureSealWithItems_BindsToContent(t *testing.T) {
	dossierID := uuid.New()
	userID := uuid.New()
	docID1 := uuid.New()
	docID2 := uuid.New()
	now := time.Now().UTC()

	items1 := []domain.ChecklistItem{
		{ItemCode: "1.A.1", Status: domain.ItemStatusApprovedDT, GEDDocumentID: &docID1, CurrentRevision: "v1.0"},
	}
	items2 := []domain.ChecklistItem{
		{ItemCode: "1.A.1", Status: domain.ItemStatusApprovedDT, GEDDocumentID: &docID2, CurrentRevision: "v1.0"},
	}

	s1 := domain.GeneratePDTSignatureSealWithItems(dossierID, userID, "directeur_technique", now, items1)
	s2 := domain.GeneratePDTSignatureSealWithItems(dossierID, userID, "directeur_technique", now, items2)
	if s1 == s2 {
		t.Fatalf("GXP-02 : le sceau PDT aurait dû changer lorsque le document GED rattaché change (%s)", s1)
	}
}
