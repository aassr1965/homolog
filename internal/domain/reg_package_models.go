package domain

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ChecklistTemplateUpdate définit un item CTD/DM ajouté ou modifié par un paquet réglementaire .pkg
type ChecklistTemplateUpdate struct {
	ProcedureCode    string `json:"procedure_code"` // ex: NI, NF, RI, HOMOLOG_DM
	ModuleNumber     int    `json:"module_number"`
	SubModule        string `json:"sub_module"`
	ItemCode         string `json:"item_code"`
	TitleFR          string `json:"title_fr"`
	DescriptionFR    string `json:"description_fr"`
	RequirementLevel string `json:"requirement_level"` // E, C, F, S
}

// VariationRubriqueUpdate définit une rubrique de variation ANPP (LD-DEPP07) ajoutée ou modifiée par un .pkg
type VariationRubriqueUpdate struct {
	Code             string `json:"code"`     // ex: A.1, B.II.a.1, B.IV.9
	Category         string `json:"category"` // A, B.I, B.II, C
	TitleFR          string `json:"title_fr"`
	DescriptionFR    string `json:"description_fr"`
	VariationType    string `json:"variation_type"` // Mmin, Mmod, Mmaj
	RequiredDocsNote string `json:"required_docs_note"`
}

// RegulatoryWatchUpdate définit un texte officiel ANPP / JORADP (+ PDF optionnel) ajouté ou mis à jour par un .pkg
type RegulatoryWatchUpdate struct {
	LegalReference   string `json:"legal_reference"` // ex: Note-ANPP-99-2026
	TitleFR          string `json:"title_fr"`
	JORADPNumber     string `json:"joradp_number,omitempty"`
	PublishedDate    string `json:"published_date,omitempty"` // YYYY-MM-DD
	Category         string `json:"category,omitempty"`       // enregistrement, dm, pharmacovigilance, agrements, dce
	ImpactLevel      string `json:"impact_level,omitempty"`   // critique, majeur, mineur
	SummaryFR        string `json:"summary_fr"`
	ImpactAnalysis   string `json:"impact_analysis,omitempty"`
	DocumentFilename string `json:"document_filename,omitempty"`
	PDFBase64        string `json:"pdf_base64,omitempty"`
}

// RegulatoryPackagePayload représente le contenu réglementaire canonique signé dans un fichier .pkg
type RegulatoryPackagePayload struct {
	PackageID            string                    `json:"package_id"`
	PackageVersion       string                    `json:"package_version"`
	Title                string                    `json:"title"`
	IssuedBy             string                    `json:"issued_by"`
	IssuedAt             time.Time                 `json:"issued_at"`
	ReleaseNotes         string                    `json:"release_notes"`
	ChecklistTemplates   []ChecklistTemplateUpdate `json:"checklist_templates"`
	VariationRubriques   []VariationRubriqueUpdate `json:"variation_rubriques"`
	RegulatoryWatchItems []RegulatoryWatchUpdate   `json:"regulatory_watch_items,omitempty"`
}

// SignedRegulatoryPackage est l'enveloppe cryptographique officielle d'un paquet .pkg hors-ligne SANAD PHARMA
type SignedRegulatoryPackage struct {
	Format          string                   `json:"format"` // SANAD_REG_PKG_V1
	Payload         RegulatoryPackagePayload `json:"payload"`
	PayloadSHA256   string                   `json:"payload_sha256"`
	SignatureAlg    string                   `json:"signature_alg"` // Ed25519
	SignerPubKeyHex string                   `json:"signer_pubkey_hex"`
	SignatureHex    string                   `json:"signature_hex"`
}

// RegPackageDiffItem représente une ligne du tableau comparatif (Diff) avant application d'un .pkg
type RegPackageDiffItem struct {
	ModelKind           string `json:"model_kind"` // ctd_checklist | variation_rubrique
	ProcedureOrCategory string `json:"procedure_or_category"`
	ItemCode            string `json:"item_code"`
	ChangeType          string `json:"change_type"` // added | modified | unchanged
	OldTitleFR          string `json:"old_title_fr,omitempty"`
	NewTitleFR          string `json:"new_title_fr"`
	OldRequirement      string `json:"old_requirement,omitempty"`
	NewRequirement      string `json:"new_requirement"`
	OldDescriptionFR    string `json:"old_description_fr,omitempty"`
	NewDescriptionFR    string `json:"new_description_fr"`
}

// RegPackageDiffReport résume la vérification cryptographique et le Diff complet d'un paquet .pkg
type RegPackageDiffReport struct {
	PackageID         string               `json:"package_id"`
	PackageVersion    string               `json:"package_version"`
	Title             string               `json:"title"`
	IssuedBy          string               `json:"issued_by"`
	IssuedAt          time.Time            `json:"issued_at"`
	ReleaseNotes      string               `json:"release_notes"`
	SignatureValid    bool                 `json:"signature_valid"`
	SignatureMessage  string               `json:"signature_message"`
	PayloadSHA256     string               `json:"payload_sha256"`
	SignerFingerprint string               `json:"signer_fingerprint"`
	AlreadyApplied    bool                 `json:"already_applied"`
	AddedCount        int                  `json:"added_count"`
	ModifiedCount     int                  `json:"modified_count"`
	UnchangedCount    int                  `json:"unchanged_count"`
	Items             []RegPackageDiffItem `json:"items"`
}

// AppliedRegPackageSummary résume un paquet .pkg déjà déployé sans redémarrage
type AppliedRegPackageSummary struct {
	ID             string    `json:"id"`
	PackageID      string    `json:"package_id"`
	PackageVersion string    `json:"package_version"`
	Title          string    `json:"title"`
	IssuedBy       string    `json:"issued_by"`
	IssuedAt       time.Time `json:"issued_at"`
	ReleaseNotes   string    `json:"release_notes"`
	PayloadSHA256  string    `json:"payload_sha256"`
	AddedCount     int       `json:"added_count"`
	ModifiedCount  int       `json:"modified_count"`
	AppliedByEmail string    `json:"applied_by_email"`
	AppliedAt      time.Time `json:"applied_at"`
}

// CanonicalPayloadBytes sérialise le payload de manière déterministe et calcule son SHA-256
func CanonicalPayloadBytes(p RegulatoryPackagePayload) ([]byte, string, error) {
	if p.ChecklistTemplates == nil {
		p.ChecklistTemplates = []ChecklistTemplateUpdate{}
	}
	if p.VariationRubriques == nil {
		p.VariationRubriques = []VariationRubriqueUpdate{}
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(b)
	return b, hex.EncodeToString(sum[:]), nil
}

// SignRegulatoryPackage signe cryptographiquement un payload réglementaire avec une clé privée Ed25519
func SignRegulatoryPackage(p RegulatoryPackagePayload, privKey ed25519.PrivateKey) (*SignedRegulatoryPackage, error) {
	if len(privKey) != ed25519.PrivateKeySize {
		return nil, errors.New("clé privée Ed25519 invalide")
	}
	raw, shaHex, err := CanonicalPayloadBytes(p)
	if err != nil {
		return nil, err
	}
	sig := ed25519.Sign(privKey, raw)
	pub := privKey.Public().(ed25519.PublicKey)

	return &SignedRegulatoryPackage{
		Format:          "SANAD_REG_PKG_V1",
		Payload:         p,
		PayloadSHA256:   shaHex,
		SignatureAlg:    "Ed25519",
		SignerPubKeyHex: hex.EncodeToString(pub),
		SignatureHex:    hex.EncodeToString(sig),
	}, nil
}

// VerifyRegulatoryPackage vérifie le format, l'empreinte SHA-256 et la signature Ed25519 d'un paquet .pkg contre la clé publique de confiance
func VerifyRegulatoryPackage(pkg *SignedRegulatoryPackage, trustedPubKey ed25519.PublicKey) (bool, string) {
	if pkg == nil {
		return false, "Paquet .pkg vide"
	}
	if pkg.Format != "SANAD_REG_PKG_V1" {
		return false, fmt.Sprintf("Format de paquet non reconnu (%s)", pkg.Format)
	}
	if !strings.EqualFold(pkg.SignatureAlg, "Ed25519") {
		return false, "Algorithme de signature non supporté (Ed25519 requis)"
	}
	if strings.TrimSpace(pkg.Payload.PackageID) == "" || strings.TrimSpace(pkg.Payload.PackageVersion) == "" {
		return false, "Métadonnées package_id ou package_version manquantes"
	}

	raw, computedSHA, err := CanonicalPayloadBytes(pkg.Payload)
	if err != nil {
		return false, "Erreur de sérialisation canonique du payload"
	}
	if !strings.EqualFold(strings.TrimSpace(pkg.PayloadSHA256), computedSHA) {
		return false, "Intégrité compromise : l'empreinte SHA-256 du contenu ne correspond pas au manifeste"
	}

	sigBytes, err := hex.DecodeString(strings.TrimSpace(pkg.SignatureHex))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return false, "Signature Ed25519 absente ou malformée"
	}

	if len(trustedPubKey) != ed25519.PublicKeySize {
		return false, "Clé publique éditeur de confiance non configurée"
	}
	if !strings.EqualFold(strings.TrimSpace(pkg.SignerPubKeyHex), hex.EncodeToString(trustedPubKey)) {
		return false, "Clé publique signataire non reconnue par l'autorité éditeur SANAD PHARMA"
	}
	if !ed25519.Verify(trustedPubKey, raw, sigBytes) {
		return false, "Signature cryptographique Ed25519 INVALIDE (paquet altéré ou non authentique)"
	}
	return true, "Signature Ed25519 authentifiée et empreinte SHA-256 intègre"
}
