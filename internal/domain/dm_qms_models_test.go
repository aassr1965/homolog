package domain

import (
	"testing"
	"time"
)

func TestComputeMateriovigilanceDeadlineAndSLA(t *testing.T) {
	baseTime := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

	// 1. Menace grave -> 48h
	dl48 := ComputeMateriovigilanceDeadline(baseTime, MVSeverityMenaceGrave48h)
	if dl48.Sub(baseTime) != 48*time.Hour {
		t.Fatalf("attendu +48h, obtenu %v", dl48.Sub(baseTime))
	}

	inc := DMMateriovigilanceIncident{
		Severity:        MVSeverityMenaceGrave48h,
		LegalDeadlineAt: dl48,
		Status:          "ouvert",
	}
	inc.EnrichSLA(baseTime.Add(10 * time.Hour))
	if inc.SLAUrgency != "CRITIQUE_48H" || inc.RemainingHours != 38 {
		t.Fatalf("attendu CRITIQUE_48H et 38h, obtenu %s (%dh)", inc.SLAUrgency, inc.RemainingHours)
	}

	// 2. Délai dépassé
	inc.EnrichSLA(baseTime.Add(50 * time.Hour))
	if inc.SLAUrgency != "DEPASSE" {
		t.Fatalf("attendu DEPASSE, obtenu %s", inc.SLAUrgency)
	}

	// 3. Décès / détérioration grave -> 10 jours
	dl10 := ComputeMateriovigilanceDeadline(baseTime, MVSeverityDecesDet10j)
	if dl10.Sub(baseTime) != 10*24*time.Hour {
		t.Fatalf("attendu +10j, obtenu %v", dl10.Sub(baseTime))
	}

	// 4. Autre incident -> 30 jours
	dl30 := ComputeMateriovigilanceDeadline(baseTime, MVSeverityAutre30j)
	if dl30.Sub(baseTime) != 30*24*time.Hour {
		t.Fatalf("attendu +30j, obtenu %v", dl30.Sub(baseTime))
	}
}

func TestValidateCAPAClosure_ISO13485VOE(t *testing.T) {
	// Sans plan d'action -> bloqué
	capa := &DMNonConformityCAPA{
		VOERequired: true,
		VOEResult:   VOEResultEnAttente,
	}
	if err := ValidateCAPAClosure(capa); err == nil {
		t.Fatal("clôture CAPA sans plan d'action doit être refusée")
	}

	// Avec plan d'action mais VOE en attente -> bloqué Clause 8.5.2
	capa.ActionPlan = "Requester revalidation procédé stérilisation ETO"
	if err := ValidateCAPAClosure(capa); err == nil {
		t.Fatal("clôture CAPA avec VOE en attente doit être refusée (ISO 13485 Clause 8.5.2)")
	}

	// Avec VOE efficace mais sans notes/preuves -> bloqué
	capa.VOEResult = VOEResultEfficace
	if err := ValidateCAPAClosure(capa); err == nil {
		t.Fatal("clôture CAPA sans preuves VOE doit être refusée")
	}

	// Conforme
	capa.VOENotes = "Zéro défaut constaté sur les 3 derniers lots stérilisés (Lots L2611, L2612, L2613)."
	if err := ValidateCAPAClosure(capa); err != nil {
		t.Fatalf("clôture CAPA conforme a échoué : %v", err)
	}
}
