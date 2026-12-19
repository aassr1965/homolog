package api

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/audit"
	"homolog/internal/domain"
)

const maxRegPackageBytes int64 = 10 << 20 // 10 Mo max pour un paquet réglementaire .pkg

// RegPackageHandler gère les mises à jour réglementaires hors-ligne (.pkg signés Ed25519 - Jalon 2.10)
type RegPackageHandler struct {
	pool          *pgxpool.Pool
	auditService  *audit.Service
	trustedPub    ed25519.PublicKey
	signingPriv   ed25519.PrivateKey // Optionnel (dev / éditeur) pour générer des paquets .pkg signés
	mu            sync.RWMutex
	activeCache   map[string]domain.RegPackageDiffItem
	onAppliedHook func(context.Context)
}

// WithOnAppliedHook enregistre un rappel exécuté en arrière-plan après déploiement d'un .pkg (ex: réindexation Sanad Assistant)
func (h *RegPackageHandler) WithOnAppliedHook(fn func(context.Context)) *RegPackageHandler {
	h.onAppliedHook = fn
	return h
}

// NewRegPackageHandler instancie le gestionnaire de paquets .pkg signés avec clé publique Ed25519
func NewRegPackageHandler(pool *pgxpool.Pool, auditService *audit.Service, jwtSecret string) *RegPackageHandler {
	var pub ed25519.PublicKey
	var priv ed25519.PrivateKey

	// 1. Clé publique/privée explicite en variable d'environnement (production air-gapped)
	if rawPriv := strings.TrimSpace(os.Getenv("SANAD_PKG_SIGNING_SEED_HEX")); rawPriv != "" {
		if seed, err := hex.DecodeString(rawPriv); err == nil && len(seed) == ed25519.SeedSize {
			priv = ed25519.NewKeyFromSeed(seed)
			pub = priv.Public().(ed25519.PublicKey)
		}
	}
	if len(pub) == 0 {
		if rawPub := strings.TrimSpace(os.Getenv("SANAD_PKG_PUBLIC_KEY_HEX")); rawPub != "" {
			if decoded, err := hex.DecodeString(rawPub); err == nil && len(decoded) == ed25519.PublicKeySize {
				pub = ed25519.PublicKey(decoded)
			}
		}
	}
	// 2. Repli déterministe pour environnement local / démonstration hors-ligne uniquement (interdit en production SEC-06)
	if len(pub) == 0 && !strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production") {
		seedInput := "SANAD_PHARMA_REG_PKG_AUTHORITY_V1|" + jwtSecret
		seed := sha256.Sum256([]byte(seedInput))
		priv = ed25519.NewKeyFromSeed(seed[:])
		pub = priv.Public().(ed25519.PublicKey)
	}

	h := &RegPackageHandler{
		pool:         pool,
		auditService: auditService,
		trustedPub:   pub,
		signingPriv:  priv,
		activeCache:  make(map[string]domain.RegPackageDiffItem),
	}
	if pool != nil {
		_ = h.reloadActiveOverrides(context.Background())
	}
	return h
}

func isRegPackageAdmin(role string) bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("DEPLOYMENT_MODE")), "saas") {
		switch domain.UserRole(role) {
		case domain.RoleSuperAdminEditeur, domain.RoleAdminSystemeLocal:
			return true
		default:
			return false
		}
	}
	switch domain.UserRole(role) {
	case domain.RoleSuperAdminEditeur,
		domain.RoleAdminSystemeLocal,
		domain.RoleAdminLaboratoire,
		domain.RoleDirecteurTechnique:
		return true
	default:
		return false
	}
}

func (h *RegPackageHandler) reloadActiveOverrides(ctx context.Context) error {
	if h.pool == nil {
		return nil
	}
	rows, err := h.pool.Query(ctx, `
		SELECT model_kind, procedure_or_category, item_code, title_fr, description_fr, requirement_or_type
		FROM regulatory_model_overrides
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	cache := make(map[string]domain.RegPackageDiffItem)
	for rows.Next() {
		var kind, proc, code, title, desc, req string
		if err := rows.Scan(&kind, &proc, &code, &title, &desc, &req); err == nil {
			key := strings.ToUpper(kind + "|" + proc + "|" + code)
			cache[key] = domain.RegPackageDiffItem{
				ModelKind:           kind,
				ProcedureOrCategory: proc,
				ItemCode:            code,
				NewTitleFR:          title,
				NewDescriptionFR:    desc,
				NewRequirement:      req,
			}
		}
	}
	h.mu.Lock()
	h.activeCache = cache
	h.mu.Unlock()
	return nil
}

func (h *RegPackageHandler) lookupCurrentModel(kind, procOrCat, code string) (title, desc, req string, found bool) {
	key := strings.ToUpper(kind + "|" + procOrCat + "|" + code)
	h.mu.RLock()
	if ov, ok := h.activeCache[key]; ok {
		h.mu.RUnlock()
		return ov.NewTitleFR, ov.NewDescriptionFR, ov.NewRequirement, true
	}
	h.mu.RUnlock()

	if kind == "variation_rubrique" {
		if rub := domain.FindRubriqueDefinition(code); rub != nil {
			return rub.Title, rub.EscalationConditionSummary, string(rub.DefaultClassification), true
		}
	}
	if kind == "ctd_checklist" {
		items := domain.GenerateCTDChecklist(domain.ProcedureCode(strings.ToUpper(procOrCat)), domain.OriginGeneriqueLocal, false)
		for _, it := range items {
			if strings.EqualFold(it.ItemCode, code) {
				return it.TitleFR, it.DescriptionFR, string(it.RequirementLevel), true
			}
		}
	}
	return "", "", "", false
}

func (h *RegPackageHandler) buildDiffReport(ctx context.Context, pkg *domain.SignedRegulatoryPackage) domain.RegPackageDiffReport {
	sigValid, sigMsg := domain.VerifyRegulatoryPackage(pkg, h.trustedPub)
	pubFP := ""
	if len(h.trustedPub) > 0 {
		sum := sha256.Sum256(h.trustedPub)
		pubFP = strings.ToUpper(hex.EncodeToString(sum[:8]))
	}

	var alreadyApplied bool
	if h.pool != nil && pkg != nil && pkg.Payload.PackageID != "" {
		_ = h.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM regulatory_update_packages WHERE package_id = $1)`, pkg.Payload.PackageID).Scan(&alreadyApplied)
	}

	report := domain.RegPackageDiffReport{
		SignatureValid:    sigValid,
		SignatureMessage:  sigMsg,
		SignerFingerprint: pubFP,
		AlreadyApplied:    alreadyApplied,
		Items:             make([]domain.RegPackageDiffItem, 0),
	}
	if pkg == nil {
		return report
	}
	report.PackageID = pkg.Payload.PackageID
	report.PackageVersion = pkg.Payload.PackageVersion
	report.Title = pkg.Payload.Title
	report.IssuedBy = pkg.Payload.IssuedBy
	report.IssuedAt = pkg.Payload.IssuedAt
	report.ReleaseNotes = pkg.Payload.ReleaseNotes
	report.PayloadSHA256 = pkg.PayloadSHA256

	for _, ct := range pkg.Payload.ChecklistTemplates {
		oldTitle, oldDesc, oldReq, exists := h.lookupCurrentModel("ctd_checklist", ct.ProcedureCode, ct.ItemCode)
		change := "added"
		if exists {
			if strings.TrimSpace(oldTitle) == strings.TrimSpace(ct.TitleFR) &&
				strings.TrimSpace(oldReq) == strings.TrimSpace(ct.RequirementLevel) &&
				strings.TrimSpace(oldDesc) == strings.TrimSpace(ct.DescriptionFR) {
				change = "unchanged"
				report.UnchangedCount++
			} else {
				change = "modified"
				report.ModifiedCount++
			}
		} else {
			report.AddedCount++
		}
		report.Items = append(report.Items, domain.RegPackageDiffItem{
			ModelKind:           "ctd_checklist",
			ProcedureOrCategory: strings.ToUpper(ct.ProcedureCode),
			ItemCode:            ct.ItemCode,
			ChangeType:          change,
			OldTitleFR:          oldTitle,
			NewTitleFR:          ct.TitleFR,
			OldRequirement:      oldReq,
			NewRequirement:      ct.RequirementLevel,
			OldDescriptionFR:    oldDesc,
			NewDescriptionFR:    ct.DescriptionFR,
		})
	}

	for _, vr := range pkg.Payload.VariationRubriques {
		oldTitle, oldDesc, oldReq, exists := h.lookupCurrentModel("variation_rubrique", vr.Category, vr.Code)
		change := "added"
		if exists {
			if strings.TrimSpace(oldTitle) == strings.TrimSpace(vr.TitleFR) &&
				strings.TrimSpace(oldReq) == strings.TrimSpace(vr.VariationType) &&
				strings.TrimSpace(oldDesc) == strings.TrimSpace(vr.DescriptionFR) {
				change = "unchanged"
				report.UnchangedCount++
			} else {
				change = "modified"
				report.ModifiedCount++
			}
		} else {
			report.AddedCount++
		}
		report.Items = append(report.Items, domain.RegPackageDiffItem{
			ModelKind:           "variation_rubrique",
			ProcedureOrCategory: vr.Category,
			ItemCode:            vr.Code,
			ChangeType:          change,
			OldTitleFR:          oldTitle,
			NewTitleFR:          vr.TitleFR,
			OldRequirement:      oldReq,
			NewRequirement:      vr.VariationType,
			OldDescriptionFR:    oldDesc,
			NewDescriptionFR:    vr.DescriptionFR,
		})
	}

	for _, rw := range pkg.Payload.RegulatoryWatchItems {
		var oldTitle, oldSummary, oldImpact string
		exists := false
		if h.pool != nil && strings.TrimSpace(rw.LegalReference) != "" {
			err := h.pool.QueryRow(ctx, `
				SELECT COALESCE(title_fr, ''), COALESCE(summary_fr, ''), COALESCE(impact_level, '')
				FROM regulatory_watch_items
				WHERE organization_id IS NULL AND legal_reference = $1
				LIMIT 1
			`, strings.TrimSpace(rw.LegalReference)).Scan(&oldTitle, &oldSummary, &oldImpact)
			if err == nil {
				exists = true
			}
		}
		change := "added"
		if exists {
			if strings.TrimSpace(oldTitle) == strings.TrimSpace(rw.TitleFR) &&
				strings.TrimSpace(oldSummary) == strings.TrimSpace(rw.SummaryFR) {
				change = "unchanged"
				report.UnchangedCount++
			} else {
				change = "modified"
				report.ModifiedCount++
			}
		} else {
			report.AddedCount++
		}
		reqBadge := rw.ImpactLevel
		if reqBadge == "" {
			reqBadge = "majeur"
		}
		if rw.PDFBase64 != "" {
			reqBadge += " + PDF"
		}
		report.Items = append(report.Items, domain.RegPackageDiffItem{
			ModelKind:           "regulatory_watch",
			ProcedureOrCategory: rw.Category,
			ItemCode:            rw.LegalReference,
			ChangeType:          change,
			OldTitleFR:          oldTitle,
			NewTitleFR:          rw.TitleFR,
			OldRequirement:      oldImpact,
			NewRequirement:      reqBadge,
			OldDescriptionFR:    oldSummary,
			NewDescriptionFR:    rw.SummaryFR,
		})
	}

	return report
}

func readSignedPackageFromRequest(r *http.Request, w http.ResponseWriter) (*domain.SignedRegulatoryPackage, []byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRegPackageBytes)
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	var raw []byte
	var err error
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			return nil, nil, fmt.Errorf("formulaire multipart .pkg invalide")
		}
		f, _, fErr := r.FormFile("file")
		if fErr != nil {
			return nil, nil, fmt.Errorf("fichier .pkg obligatoire")
		}
		defer f.Close()
		raw, err = io.ReadAll(io.LimitReader(f, maxRegPackageBytes))
	} else {
		raw, err = io.ReadAll(r.Body)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("lecture du paquet .pkg impossible")
	}
	var pkg domain.SignedRegulatoryPackage
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return nil, nil, fmt.Errorf("format .pkg JSON invalide: %w", err)
	}
	return &pkg, raw, nil
}

// ListPackages retourne l'historique des paquets réglementaires .pkg déjà appliqués à chaud
func (h *RegPackageHandler) ListPackages(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isRegPackageAdmin(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Privilège administrateur ou PDT requis pour gérer les paquets réglementaires .pkg")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, package_id, package_version, title, issued_by, issued_at,
		       release_notes, payload_sha256, added_count, modified_count, applied_by_email, applied_at
		FROM regulatory_update_packages
		ORDER BY applied_at DESC
		LIMIT 100
	`)
	if err != nil {
		log.Printf("[ERROR] ListPackages: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de charger l'historique des mises à jour .pkg")
		return
	}
	defer rows.Close()

	list := make([]domain.AppliedRegPackageSummary, 0)
	for rows.Next() {
		var p domain.AppliedRegPackageSummary
		if err := rows.Scan(
			&p.ID, &p.PackageID, &p.PackageVersion, &p.Title, &p.IssuedBy, &p.IssuedAt,
			&p.ReleaseNotes, &p.PayloadSHA256, &p.AddedCount, &p.ModifiedCount, &p.AppliedByEmail, &p.AppliedAt,
		); err == nil {
			list = append(list, p)
		}
	}

	h.mu.RLock()
	activeOverridesCount := len(h.activeCache)
	h.mu.RUnlock()

	pubSum := sha256.Sum256(h.trustedPub)
	writeJSON(w, http.StatusOK, map[string]any{
		"packages":               list,
		"total":                  len(list),
		"active_overrides_count": activeOverridesCount,
		"trusted_pubkey_fp":      strings.ToUpper(hex.EncodeToString(pubSum[:8])),
	})
}

// PreviewPackage vérifie la signature Ed25519 d'un .pkg et renvoie la vue comparative (Diff) sans rien modifier
func (h *RegPackageHandler) PreviewPackage(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isRegPackageAdmin(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Privilège administrateur ou PDT requis")
		return
	}

	pkg, _, err := readSignedPackageFromRequest(r, w)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	report := h.buildDiffReport(r.Context(), pkg)
	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionRegPackagePreviewed,
			EntityType:     "regulatory_update_package",
			EntityID:       report.PackageID,
			Details: map[string]any{
				"version":         report.PackageVersion,
				"signature_valid": report.SignatureValid,
				"added_count":     report.AddedCount,
				"modified_count":  report.ModifiedCount,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusOK, report)
}

// ApplyPackage vérifie la signature Ed25519 et déploie à chaud (sans redémarrage) les modèles réglementaires du .pkg
func (h *RegPackageHandler) ApplyPackage(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isRegPackageAdmin(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Privilège administrateur ou PDT requis")
		return
	}

	pkg, rawJSON, err := readSignedPackageFromRequest(r, w)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	report := h.buildDiffReport(r.Context(), pkg)
	if !report.SignatureValid {
		if h.auditService != nil {
			_, _ = h.auditService.Log(r.Context(), &audit.Entry{
				OrganizationID: user.OrganizationID,
				UserID:         &user.UserID,
				UserEmail:      user.Email,
				UserRole:       user.Role,
				Action:         audit.ActionRegPackageRejected,
				EntityType:     "regulatory_update_package",
				EntityID:       report.PackageID,
				Details: map[string]any{
					"reason": report.SignatureMessage,
				},
				IPAddress: getClientIP(r),
				UserAgent: r.UserAgent(),
				Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
			})
		}
		writeJSONError(w, http.StatusBadRequest, "INVALID_PACKAGE_SIGNATURE : "+report.SignatureMessage)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Impossible de démarrer la transaction de déploiement .pkg")
		return
	}
	defer tx.Rollback(r.Context())

	_, err = tx.Exec(r.Context(), `
		INSERT INTO regulatory_update_packages (
			package_id, package_version, title, issued_by, issued_at, release_notes,
			payload_sha256, signature_hex, signer_pubkey_hex,
			added_count, modified_count, applied_by, applied_by_email, applied_at, raw_package_json
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9,
			$10, $11, $12, $13, NOW(), $14
		)
		ON CONFLICT (package_id) DO UPDATE SET
			package_version = EXCLUDED.package_version,
			title = EXCLUDED.title,
			release_notes = EXCLUDED.release_notes,
			payload_sha256 = EXCLUDED.payload_sha256,
			signature_hex = EXCLUDED.signature_hex,
			added_count = EXCLUDED.added_count,
			modified_count = EXCLUDED.modified_count,
			applied_by = EXCLUDED.applied_by,
			applied_by_email = EXCLUDED.applied_by_email,
			applied_at = NOW(),
			raw_package_json = EXCLUDED.raw_package_json
	`,
		pkg.Payload.PackageID, pkg.Payload.PackageVersion, pkg.Payload.Title, pkg.Payload.IssuedBy,
		pkg.Payload.IssuedAt, pkg.Payload.ReleaseNotes, pkg.PayloadSHA256, pkg.SignatureHex,
		pkg.SignerPubKeyHex, report.AddedCount, report.ModifiedCount, user.UserID, user.Email, rawJSON,
	)
	if err != nil {
		log.Printf("[ERROR] ApplyPackage insert package: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur d'enregistrement du paquet .pkg")
		return
	}

	for _, ct := range pkg.Payload.ChecklistTemplates {
		b, _ := json.Marshal(ct)
		_, err = tx.Exec(r.Context(), `
			INSERT INTO regulatory_model_overrides (
				model_kind, procedure_or_category, item_code, title_fr, description_fr, requirement_or_type,
				payload_json, source_package_id, updated_at
			) VALUES ('ctd_checklist', $1, $2, $3, $4, $5, $6, $7, NOW())
			ON CONFLICT (model_kind, procedure_or_category, item_code) DO UPDATE SET
				title_fr = EXCLUDED.title_fr,
				description_fr = EXCLUDED.description_fr,
				requirement_or_type = EXCLUDED.requirement_or_type,
				payload_json = EXCLUDED.payload_json,
				source_package_id = EXCLUDED.source_package_id,
				updated_at = NOW()
		`, strings.ToUpper(ct.ProcedureCode), ct.ItemCode, ct.TitleFR, ct.DescriptionFR, ct.RequirementLevel, b, pkg.Payload.PackageID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur application modèle CTD")
			return
		}
	}

	for _, vr := range pkg.Payload.VariationRubriques {
		b, _ := json.Marshal(vr)
		_, err = tx.Exec(r.Context(), `
			INSERT INTO regulatory_model_overrides (
				model_kind, procedure_or_category, item_code, title_fr, description_fr, requirement_or_type,
				payload_json, source_package_id, updated_at
			) VALUES ('variation_rubrique', $1, $2, $3, $4, $5, $6, $7, NOW())
			ON CONFLICT (model_kind, procedure_or_category, item_code) DO UPDATE SET
				title_fr = EXCLUDED.title_fr,
				description_fr = EXCLUDED.description_fr,
				requirement_or_type = EXCLUDED.requirement_or_type,
				payload_json = EXCLUDED.payload_json,
				source_package_id = EXCLUDED.source_package_id,
				updated_at = NOW()
		`, vr.Category, vr.Code, vr.TitleFR, vr.DescriptionFR, vr.VariationType, b, pkg.Payload.PackageID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur application rubrique variation")
			return
		}
	}

	watchAppliedCount := 0
	for _, rw := range pkg.Payload.RegulatoryWatchItems {
		ref := strings.TrimSpace(rw.LegalReference)
		if ref == "" || strings.TrimSpace(rw.TitleFR) == "" {
			continue
		}
		cat := strings.TrimSpace(rw.Category)
		if cat == "" {
			cat = "enregistrement"
		}
		imp := strings.TrimSpace(rw.ImpactLevel)
		if imp == "" {
			imp = "majeur"
		}
		joradp := strings.TrimSpace(rw.JORADPNumber)
		if joradp == "" {
			joradp = "Paquet Réglementaire SANAD " + pkg.Payload.PackageVersion
		}
		pubDate := time.Now().UTC().Format("2006-01-02")
		if d := strings.TrimSpace(rw.PublishedDate); d != "" {
			if _, pErr := time.Parse("2006-01-02", d); pErr == nil {
				pubDate = d
			}
		}

		var docFilename string
		var docSHA string
		var docSize int64
		if strings.TrimSpace(rw.PDFBase64) != "" {
			pdfBytes, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(rw.PDFBase64))
			if decErr != nil || !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
				writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("PDF Base64 invalide pour le texte %s", ref))
				return
			}
			docFilename = filepath.Base(strings.TrimSpace(rw.DocumentFilename))
			if docFilename == "" || docFilename == "." || docFilename == "/" {
				docFilename = strings.ToLower(strings.ReplaceAll(ref, "/", "_")) + ".pdf"
			}
			sum := sha256.Sum256(pdfBytes)
			docSHA = hex.EncodeToString(sum[:])
			docSize = int64(len(pdfBytes))

			_, err = tx.Exec(r.Context(), `
				INSERT INTO regulatory_watch_documents (document_filename, document_pdf, document_sha256, document_size_bytes, updated_at)
				VALUES ($1, $2, $3, $4, NOW())
				ON CONFLICT (document_filename) DO UPDATE SET
					document_pdf = EXCLUDED.document_pdf,
					document_sha256 = EXCLUDED.document_sha256,
					document_size_bytes = EXCLUDED.document_size_bytes,
					updated_at = NOW()
			`, docFilename, pdfBytes, docSHA, docSize)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement PDF réglementaire")
				return
			}
		}

		_, err = tx.Exec(r.Context(), `
			INSERT INTO regulatory_watch_items (
				organization_id, title_fr, legal_reference, joradp_number,
				published_date, effective_date, category, impact_level,
				summary_fr, impact_analysis, compliance_status,
				document_filename, document_sha256, document_size_bytes
			) VALUES (
				NULL, $1, $2, $3,
				$4::date, $4::date, $5, $6,
				$7, $8, 'en_vigueur',
				NULLIF($9, ''), NULLIF($10, ''), $11
			)
			ON CONFLICT (legal_reference) WHERE organization_id IS NULL DO UPDATE SET
				title_fr = EXCLUDED.title_fr,
				joradp_number = EXCLUDED.joradp_number,
				published_date = EXCLUDED.published_date,
				category = EXCLUDED.category,
				impact_level = EXCLUDED.impact_level,
				summary_fr = EXCLUDED.summary_fr,
				impact_analysis = EXCLUDED.impact_analysis,
				document_filename = COALESCE(EXCLUDED.document_filename, regulatory_watch_items.document_filename),
				document_sha256 = COALESCE(EXCLUDED.document_sha256, regulatory_watch_items.document_sha256),
				document_size_bytes = CASE WHEN EXCLUDED.document_size_bytes > 0 THEN EXCLUDED.document_size_bytes ELSE regulatory_watch_items.document_size_bytes END
		`, rw.TitleFR, ref, joradp, pubDate, cat, imp, rw.SummaryFR, rw.ImpactAnalysis, docFilename, docSHA, docSize)
		if err != nil {
			log.Printf("[ERROR] ApplyPackage watch upsert (%s): %v", ref, err)
			writeJSONError(w, http.StatusInternalServerError, "Erreur mise à jour de la veille réglementaire")
			return
		}
		watchAppliedCount++
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Échec validation transactionnelle du déploiement .pkg")
		return
	}

	// Rechargement à chaud en mémoire sans redémarrage serveur
	_ = h.reloadActiveOverrides(r.Context())

	// Réindexation à chaud asynchrone de Sanad Assistant si de nouveaux textes réglementaires ont été déployés
	if watchAppliedCount > 0 && h.onAppliedHook != nil {
		go func() {
			bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			h.onAppliedHook(bgCtx)
		}()
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionRegPackageApplied,
			EntityType:     "regulatory_update_package",
			EntityID:       pkg.Payload.PackageID,
			Details: map[string]any{
				"version":        pkg.Payload.PackageVersion,
				"payload_sha256": pkg.PayloadSHA256,
				"added_count":    report.AddedCount,
				"modified_count": report.ModifiedCount,
				"hot_reload":     true,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "applied_hot_reload",
		"package_id":     pkg.Payload.PackageID,
		"version":        pkg.Payload.PackageVersion,
		"payload_sha256": pkg.PayloadSHA256,
		"added_count":    report.AddedCount,
		"modified_count": report.ModifiedCount,
	})
}

// GenerateSampleSignedPackage génère un paquet .pkg officiellement signé Ed25519 pour test/démonstration hors-ligne
func (h *RegPackageHandler) GenerateSampleSignedPackage(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isRegPackageAdmin(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Privilège administrateur ou PDT requis")
		return
	}
	if len(h.signingPriv) != ed25519.PrivateKeySize {
		writeJSONError(w, http.StatusForbidden, "Cette instance est en mode vérification seule (clé de signature éditeur absente)")
		return
	}

	payload := domain.RegulatoryPackagePayload{
		PackageID:      fmt.Sprintf("ANPP-UPDATE-%s", time.Now().UTC().Format("2006-01")),
		PackageVersion: "2026.2",
		Title:          "Mise à jour Modèles ANPP 2026 — Notes Circulaires & Variations LD-DEPP07",
		IssuedBy:       "SANAD PHARMA Authority (Aligné ANPP Algérie)",
		IssuedAt:       time.Now().UTC().Truncate(time.Second),
		ReleaseNotes:   "Ajout de l'attestation de conformité environnementale ICPE (Note 13/MIPP/2026) et mise à jour de la rubrique variation B.II.b.1.",
		ChecklistTemplates: []domain.ChecklistTemplateUpdate{
			{
				ProcedureCode:    "NF",
				ModuleNumber:     1,
				SubModule:        "1.A",
				ItemCode:         "1.A.11",
				TitleFR:          "Attestation de conformité environnementale ICPE (Note 13/MIPP/2026)",
				DescriptionFR:    "Pièce exigée pour les sites de fabrication locale conformément au Décret 24-196.",
				RequirementLevel: "E",
			},
		},
		VariationRubriques: []domain.VariationRubriqueUpdate{
			{
				Code:             "B.II.b.1",
				Category:         "B.II",
				TitleFR:          "Remplacement ou ajout d'un site de fabrication du produit fini (LD-DEPP07 v2026)",
				DescriptionFR:    "Mise à jour incluant le contrôle de transfert analytique local (Note ANPP 60-2026).",
				VariationType:    "Mmod",
				RequiredDocsNote: "Agrément MIPH + Rapport de transfert analytique signé PDT",
			},
		},
		RegulatoryWatchItems: []domain.RegulatoryWatchUpdate{
			{
				LegalReference:   "Note-ANPP-2026-DEMO-PKG",
				TitleFR:          "Note Circulaire ANPP 2026 — Mise à jour Démonstration Hors-Ligne (.pkg)",
				JORADPNumber:     "Circulaire ANPP 2026",
				PublishedDate:    time.Now().UTC().Format("2006-01-02"),
				Category:         "enregistrement",
				ImpactLevel:      "majeur",
				SummaryFR:        "Exemple de texte réglementaire officiellement diffusé et signé Ed25519 via paquet hors-ligne .pkg, indexé automatiquement dans Sanad Assistant.",
				ImpactAnalysis:   "Pris en compte automatiquement dans la Veille Juridique et Sanad Assistant sans redémarrage.",
				DocumentFilename: "note_anpp_2026_demo_pkg.pdf",
				PDFBase64:        base64.StdEncoding.EncodeToString([]byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n")),
			},
		},
	}

	signed, err := domain.SignRegulatoryPackage(payload, h.signingPriv)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur de signature Ed25519")
		return
	}
	raw, _ := json.MarshalIndent(signed, "", "  ")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pkg"`, payload.PackageID))
	w.Header().Set("X-Content-SHA256", signed.PayloadSHA256)
	_, _ = w.Write(raw)
}
