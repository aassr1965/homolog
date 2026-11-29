package repository

import (
	"context"
	"fmt"
	"time"

	"homolog/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DMQMSRepository gère la persistance PostgreSQL du SMQ Dispositifs Médicaux ISO 13485:2016
type DMQMSRepository struct {
	pool *pgxpool.Pool
}

func NewDMQMSRepository(pool *pgxpool.Pool) *DMQMSRepository {
	return &DMQMSRepository{pool: pool}
}

func (r *DMQMSRepository) GetQMSOverview(ctx context.Context, orgID uuid.UUID) (*domain.DMQMSOverview, error) {
	ov := &domain.DMQMSOverview{}
	err := r.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM dm_medical_device_files WHERE organization_id = $1),
			(SELECT COUNT(*) FROM dm_medical_device_files WHERE organization_id = $1 AND status = 'en_vigueur'),
			(SELECT COUNT(*) FROM dm_materiovigilance_incidents WHERE organization_id = $1 AND status NOT IN ('notifie_anpp_cnpm', 'cloture')),
			(SELECT COUNT(*) FROM dm_materiovigilance_incidents WHERE organization_id = $1 AND status NOT IN ('notifie_anpp_cnpm', 'cloture') AND severity = 'menace_grave_48h'),
			(SELECT COUNT(*) FROM dm_complaints WHERE organization_id = $1 AND status != 'cloturee'),
			(SELECT COUNT(*) FROM dm_complaints WHERE organization_id = $1 AND requires_materiovigilance = TRUE),
			(SELECT COUNT(*) FROM dm_nc_capas WHERE organization_id = $1 AND status != 'cloture_validee'),
			(SELECT COUNT(*) FROM dm_nc_capas WHERE organization_id = $1 AND status != 'cloture_validee' AND voe_result = 'en_attente')
	`, orgID).Scan(
		&ov.TotalMDFs, &ov.ActiveMDFs,
		&ov.OpenIncidents, &ov.Critical48hIncidents,
		&ov.OpenComplaints, &ov.EscalatedComplaints,
		&ov.OpenCAPAs, &ov.PendingVOECAPAs,
	)
	if err != nil {
		return nil, fmt.Errorf("erreur agrégation overview ISO 13485: %w", err)
	}
	return ov, nil
}

// --- 1. Medical Device File (MDF / DMR / DHF) ---

func (r *DMQMSRepository) ListMDFs(ctx context.Context, orgID uuid.UUID) ([]domain.DMMedicalDeviceFile, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT m.id, m.organization_id, m.medical_device_id,
		       COALESCE(d.commercial_name_fr, ''), COALESCE(d.dm_class, ''),
		       m.mdf_code, m.version, m.status, m.intended_use,
		       m.technical_specs_summary, m.manufacturing_sterilization_specs,
		       m.storage_distribution_specs, m.qc_release_criteria,
		       m.dhf_reference, m.iso_14971_risk_file_ref, m.ged_document_id,
		       m.pdt_signed_by, m.pdt_signed_at, m.seal_hash, m.created_by, m.created_at, m.updated_at
		FROM dm_medical_device_files m
		JOIN medical_devices d ON d.id = m.medical_device_id
		WHERE m.organization_id = $1
		ORDER BY m.created_at DESC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.DMMedicalDeviceFile
	for rows.Next() {
		var item domain.DMMedicalDeviceFile
		if err := rows.Scan(
			&item.ID, &item.OrganizationID, &item.MedicalDeviceID,
			&item.DeviceName, &item.DeviceClass,
			&item.MDFCode, &item.Version, &item.Status, &item.IntendedUse,
			&item.TechnicalSpecsSummary, &item.ManufacturingSterilization,
			&item.StorageDistributionSpecs, &item.QCReleaseCriteria,
			&item.DHFReference, &item.ISO14971RiskFileRef, &item.GEDDocumentID,
			&item.PDTSignedBy, &item.PDTSignedAt, &item.SealHash, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *DMQMSRepository) CreateMDF(ctx context.Context, m *domain.DMMedicalDeviceFile) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	if m.Version == "" {
		m.Version = "v1.0"
	}
	if m.Status == "" {
		m.Status = "brouillon"
	}
	return r.pool.QueryRow(ctx, `
		INSERT INTO dm_medical_device_files (
			id, organization_id, medical_device_id, mdf_code, version, status,
			intended_use, technical_specs_summary, manufacturing_sterilization_specs,
			storage_distribution_specs, qc_release_criteria, dhf_reference,
			iso_14971_risk_file_ref, ged_document_id, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		RETURNING created_at, updated_at
	`, m.ID, m.OrganizationID, m.MedicalDeviceID, m.MDFCode, m.Version, m.Status,
		m.IntendedUse, m.TechnicalSpecsSummary, m.ManufacturingSterilization,
		m.StorageDistributionSpecs, m.QCReleaseCriteria, m.DHFReference,
		m.ISO14971RiskFileRef, m.GEDDocumentID, m.CreatedBy,
	).Scan(&m.CreatedAt, &m.UpdatedAt)
}

func (r *DMQMSRepository) SealMDF(ctx context.Context, orgID, id, pdtID uuid.UUID, sealHash string) error {
	now := time.Now().UTC()
	tag, err := r.pool.Exec(ctx, `
		UPDATE dm_medical_device_files
		SET status = 'en_vigueur', pdt_signed_by = $1, pdt_signed_at = $2, seal_hash = $3, updated_at = $2
		WHERE id = $4 AND organization_id = $5
	`, pdtID, now, sealHash, id, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("dossier MDF introuvable")
	}
	return nil
}

// --- 2. Matériovigilance (Clause 8.2.3 & Décret 20-324) ---

func (r *DMQMSRepository) ListMVIncidents(ctx context.Context, orgID uuid.UUID) ([]domain.DMMateriovigilanceIncident, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT v.id, v.organization_id, v.medical_device_id,
		       COALESCE(d.commercial_name_fr, ''), COALESCE(d.manufacturer_reference, ''),
		       v.incident_code, v.lot_number, v.udi_code, v.reporter_name, v.reporter_facility,
		       v.incident_date, v.detected_date, v.severity, v.legal_deadline_at,
		       v.description, v.patient_outcome, v.fsca_required, v.fsca_reference, v.fsn_summary,
		       v.status, v.notified_at, v.anpp_cnpm_ref, v.pdt_signed_by, v.pdt_signed_at, v.seal_hash,
		       v.created_by, v.created_at, v.updated_at
		FROM dm_materiovigilance_incidents v
		JOIN medical_devices d ON d.id = v.medical_device_id
		WHERE v.organization_id = $1
		ORDER BY v.legal_deadline_at ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now().UTC()
	var list []domain.DMMateriovigilanceIncident
	for rows.Next() {
		var item domain.DMMateriovigilanceIncident
		if err := rows.Scan(
			&item.ID, &item.OrganizationID, &item.MedicalDeviceID,
			&item.DeviceName, &item.DeviceRef,
			&item.IncidentCode, &item.LotNumber, &item.UDICode, &item.ReporterName, &item.ReporterFacility,
			&item.IncidentDate, &item.DetectedDate, &item.Severity, &item.LegalDeadlineAt,
			&item.Description, &item.PatientOutcome, &item.FSCARequired, &item.FSCAReference, &item.FSNSummary,
			&item.Status, &item.NotifiedAt, &item.ANPPCNPMRef, &item.PDTSignedBy, &item.PDTSignedAt, &item.SealHash,
			&item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		item.EnrichSLA(now)
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *DMQMSRepository) GetMVIncident(ctx context.Context, orgID, id uuid.UUID) (*domain.DMMateriovigilanceIncident, error) {
	var item domain.DMMateriovigilanceIncident
	err := r.pool.QueryRow(ctx, `
		SELECT v.id, v.organization_id, v.medical_device_id,
		       COALESCE(d.commercial_name_fr, ''), COALESCE(d.manufacturer_reference, ''),
		       v.incident_code, v.lot_number, v.udi_code, v.reporter_name, v.reporter_facility,
		       v.incident_date, v.detected_date, v.severity, v.legal_deadline_at,
		       v.description, v.patient_outcome, v.fsca_required, v.fsca_reference, v.fsn_summary,
		       v.status, v.notified_at, v.anpp_cnpm_ref, v.pdt_signed_by, v.pdt_signed_at, v.seal_hash,
		       v.created_by, v.created_at, v.updated_at
		FROM dm_materiovigilance_incidents v
		JOIN medical_devices d ON d.id = v.medical_device_id
		WHERE v.id = $1 AND v.organization_id = $2
	`, id, orgID).Scan(
		&item.ID, &item.OrganizationID, &item.MedicalDeviceID,
		&item.DeviceName, &item.DeviceRef,
		&item.IncidentCode, &item.LotNumber, &item.UDICode, &item.ReporterName, &item.ReporterFacility,
		&item.IncidentDate, &item.DetectedDate, &item.Severity, &item.LegalDeadlineAt,
		&item.Description, &item.PatientOutcome, &item.FSCARequired, &item.FSCAReference, &item.FSNSummary,
		&item.Status, &item.NotifiedAt, &item.ANPPCNPMRef, &item.PDTSignedBy, &item.PDTSignedAt, &item.SealHash,
		&item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	item.EnrichSLA(time.Now().UTC())
	return &item, nil
}

func (r *DMQMSRepository) CreateMVIncident(ctx context.Context, inc *domain.DMMateriovigilanceIncident) error {
	if inc.ID == uuid.Nil {
		inc.ID = uuid.New()
	}
	if inc.DetectedDate.IsZero() {
		inc.DetectedDate = time.Now().UTC()
	}
	if inc.IncidentDate.IsZero() {
		inc.IncidentDate = inc.DetectedDate
	}
	inc.LegalDeadlineAt = domain.ComputeMateriovigilanceDeadline(inc.DetectedDate, inc.Severity)
	if inc.Status == "" {
		inc.Status = "ouvert"
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO dm_materiovigilance_incidents (
			id, organization_id, medical_device_id, incident_code, lot_number, udi_code,
			reporter_name, reporter_facility, incident_date, detected_date, severity, legal_deadline_at,
			description, patient_outcome, fsca_required, fsca_reference, fsn_summary, status, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		RETURNING created_at, updated_at
	`, inc.ID, inc.OrganizationID, inc.MedicalDeviceID, inc.IncidentCode, inc.LotNumber, inc.UDICode,
		inc.ReporterName, inc.ReporterFacility, inc.IncidentDate, inc.DetectedDate, inc.Severity, inc.LegalDeadlineAt,
		inc.Description, inc.PatientOutcome, inc.FSCARequired, inc.FSCAReference, inc.FSNSummary, inc.Status, inc.CreatedBy,
	).Scan(&inc.CreatedAt, &inc.UpdatedAt)
	if err != nil {
		return err
	}
	inc.EnrichSLA(time.Now().UTC())
	return nil
}

func (r *DMQMSRepository) NotifyMVIncident(ctx context.Context, orgID, id uuid.UUID, anppRef string, fscaReq bool, fscaRef, fsnSummary string, pdtID uuid.UUID, sealHash string) error {
	now := time.Now().UTC()
	status := "notifie_anpp_cnpm"
	if fscaReq {
		status = "fsca_en_cours"
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE dm_materiovigilance_incidents
		SET status = $1, notified_at = $2, anpp_cnpm_ref = $3,
		    fsca_required = $4, fsca_reference = $5, fsn_summary = $6,
		    pdt_signed_by = $7, pdt_signed_at = $2, seal_hash = $8, updated_at = $2
		WHERE id = $9 AND organization_id = $10
	`, status, now, anppRef, fscaReq, fscaRef, fsnSummary, pdtID, sealHash, id, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("incident de matériovigilance introuvable")
	}
	return nil
}

// --- 3. Réclamations Spécifiques DM (Clause 8.2.2 ISO 13485) ---

func (r *DMQMSRepository) ListComplaints(ctx context.Context, orgID uuid.UUID) ([]domain.DMComplaint, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.organization_id, c.medical_device_id, COALESCE(d.commercial_name_fr, ''),
		       c.complaint_code, c.lot_number, c.udi_code, c.complainant_type, c.complainant_name,
		       c.received_date, c.description, c.requires_materiovigilance, c.linked_incident_id,
		       c.root_cause_analysis, c.investigation_conclusion, c.status, c.reviewed_by, c.reviewed_at,
		       c.created_by, c.created_at, c.updated_at
		FROM dm_complaints c
		JOIN medical_devices d ON d.id = c.medical_device_id
		WHERE c.organization_id = $1
		ORDER BY c.received_date DESC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.DMComplaint
	for rows.Next() {
		var item domain.DMComplaint
		if err := rows.Scan(
			&item.ID, &item.OrganizationID, &item.MedicalDeviceID, &item.DeviceName,
			&item.ComplaintCode, &item.LotNumber, &item.UDICode, &item.ComplainantType, &item.ComplainantName,
			&item.ReceivedDate, &item.Description, &item.RequiresMateriovigilance, &item.LinkedIncidentID,
			&item.RootCauseAnalysis, &item.InvestigationConclusion, &item.Status, &item.ReviewedBy, &item.ReviewedAt,
			&item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *DMQMSRepository) GetComplaint(ctx context.Context, orgID, id uuid.UUID) (*domain.DMComplaint, error) {
	var item domain.DMComplaint
	err := r.pool.QueryRow(ctx, `
		SELECT c.id, c.organization_id, c.medical_device_id, COALESCE(d.commercial_name_fr, ''),
		       c.complaint_code, c.lot_number, c.udi_code, c.complainant_type, c.complainant_name,
		       c.received_date, c.description, c.requires_materiovigilance, c.linked_incident_id,
		       c.root_cause_analysis, c.investigation_conclusion, c.status, c.reviewed_by, c.reviewed_at,
		       c.created_by, c.created_at, c.updated_at
		FROM dm_complaints c
		JOIN medical_devices d ON d.id = c.medical_device_id
		WHERE c.id = $1 AND c.organization_id = $2
	`, id, orgID).Scan(
		&item.ID, &item.OrganizationID, &item.MedicalDeviceID, &item.DeviceName,
		&item.ComplaintCode, &item.LotNumber, &item.UDICode, &item.ComplainantType, &item.ComplainantName,
		&item.ReceivedDate, &item.Description, &item.RequiresMateriovigilance, &item.LinkedIncidentID,
		&item.RootCauseAnalysis, &item.InvestigationConclusion, &item.Status, &item.ReviewedBy, &item.ReviewedAt,
		&item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *DMQMSRepository) CreateComplaint(ctx context.Context, c *domain.DMComplaint) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	if c.ReceivedDate.IsZero() {
		c.ReceivedDate = time.Now().UTC()
	}
	if c.Status == "" {
		c.Status = "recue"
	}
	return r.pool.QueryRow(ctx, `
		INSERT INTO dm_complaints (
			id, organization_id, medical_device_id, complaint_code, lot_number, udi_code,
			complainant_type, complainant_name, received_date, description,
			requires_materiovigilance, status, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING created_at, updated_at
	`, c.ID, c.OrganizationID, c.MedicalDeviceID, c.ComplaintCode, c.LotNumber, c.UDICode,
		c.ComplainantType, c.ComplainantName, c.ReceivedDate, c.Description,
		c.RequiresMateriovigilance, c.Status, c.CreatedBy,
	).Scan(&c.CreatedAt, &c.UpdatedAt)
}

func (r *DMQMSRepository) EscalateComplaintToMV(ctx context.Context, orgID, complaintID uuid.UUID, inc *domain.DMMateriovigilanceIncident, reviewerID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if inc.ID == uuid.Nil {
		inc.ID = uuid.New()
	}
	now := time.Now().UTC()
	if inc.DetectedDate.IsZero() {
		inc.DetectedDate = now
	}
	if inc.IncidentDate.IsZero() {
		inc.IncidentDate = now
	}
	inc.LegalDeadlineAt = domain.ComputeMateriovigilanceDeadline(inc.DetectedDate, inc.Severity)
	if inc.Status == "" {
		inc.Status = "ouvert"
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO dm_materiovigilance_incidents (
			id, organization_id, medical_device_id, incident_code, lot_number, udi_code,
			reporter_name, reporter_facility, incident_date, detected_date, severity, legal_deadline_at,
			description, patient_outcome, fsca_required, status, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		RETURNING created_at, updated_at
	`, inc.ID, orgID, inc.MedicalDeviceID, inc.IncidentCode, inc.LotNumber, inc.UDICode,
		inc.ReporterName, inc.ReporterFacility, inc.IncidentDate, inc.DetectedDate, inc.Severity, inc.LegalDeadlineAt,
		inc.Description, inc.PatientOutcome, inc.FSCARequired, inc.Status, reviewerID,
	).Scan(&inc.CreatedAt, &inc.UpdatedAt)
	if err != nil {
		return fmt.Errorf("création incident matériovigilance impossible: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE dm_complaints
		SET requires_materiovigilance = TRUE, linked_incident_id = $1,
		    status = 'bascule_materiovigilance', reviewed_by = $2, reviewed_at = $3, updated_at = $3
		WHERE id = $4 AND organization_id = $5
	`, inc.ID, reviewerID, now, complaintID, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("réclamation DM introuvable")
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	inc.EnrichSLA(now)
	return nil
}

func (r *DMQMSRepository) UpdateComplaintConclusion(ctx context.Context, orgID, id uuid.UUID, rca, conclusion, status string, reviewerID uuid.UUID) error {
	now := time.Now().UTC()
	tag, err := r.pool.Exec(ctx, `
		UPDATE dm_complaints
		SET root_cause_analysis = $1, investigation_conclusion = $2, status = $3,
		    reviewed_by = $4, reviewed_at = $5, updated_at = $5
		WHERE id = $6 AND organization_id = $7
	`, rca, conclusion, status, reviewerID, now, id, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("réclamation DM introuvable")
	}
	return nil
}

// --- 4. Non-Conformités & CAPA DM avec VOE (Clauses 8.3 & 8.5) ---

func (r *DMQMSRepository) ListNCCAPAs(ctx context.Context, orgID uuid.UUID) ([]domain.DMNonConformityCAPA, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT k.id, k.organization_id, k.medical_device_id, COALESCE(d.commercial_name_fr, ''),
		       k.capa_code, k.source_type, k.source_reference, k.lot_number, k.nc_description,
		       k.quarantine_decision, k.root_cause_method, k.root_cause_summary, k.action_plan,
		       k.responsible_name, k.target_date, k.voe_required, k.voe_observation_period,
		       k.voe_result, k.voe_notes, k.voe_verified_by, k.voe_verified_at, k.status,
		       k.pdt_signed_by, k.pdt_signed_at, k.seal_hash, k.created_by, k.created_at, k.updated_at
		FROM dm_nc_capas k
		JOIN medical_devices d ON d.id = k.medical_device_id
		WHERE k.organization_id = $1
		ORDER BY k.created_at DESC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.DMNonConformityCAPA
	for rows.Next() {
		var item domain.DMNonConformityCAPA
		if err := rows.Scan(
			&item.ID, &item.OrganizationID, &item.MedicalDeviceID, &item.DeviceName,
			&item.CAPACode, &item.SourceType, &item.SourceReference, &item.LotNumber, &item.NCDescription,
			&item.QuarantineDecision, &item.RootCauseMethod, &item.RootCauseSummary, &item.ActionPlan,
			&item.ResponsibleName, &item.TargetDate, &item.VOERequired, &item.VOEObservationPeriod,
			&item.VOEResult, &item.VOENotes, &item.VOEVerifiedBy, &item.VOEVerifiedAt, &item.Status,
			&item.PDTSignedBy, &item.PDTSignedAt, &item.SealHash, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *DMQMSRepository) GetNCCAPA(ctx context.Context, orgID, id uuid.UUID) (*domain.DMNonConformityCAPA, error) {
	var item domain.DMNonConformityCAPA
	err := r.pool.QueryRow(ctx, `
		SELECT k.id, k.organization_id, k.medical_device_id, COALESCE(d.commercial_name_fr, ''),
		       k.capa_code, k.source_type, k.source_reference, k.lot_number, k.nc_description,
		       k.quarantine_decision, k.root_cause_method, k.root_cause_summary, k.action_plan,
		       k.responsible_name, k.target_date, k.voe_required, k.voe_observation_period,
		       k.voe_result, k.voe_notes, k.voe_verified_by, k.voe_verified_at, k.status,
		       k.pdt_signed_by, k.pdt_signed_at, k.seal_hash, k.created_by, k.created_at, k.updated_at
		FROM dm_nc_capas k
		JOIN medical_devices d ON d.id = k.medical_device_id
		WHERE k.id = $1 AND k.organization_id = $2
	`, id, orgID).Scan(
		&item.ID, &item.OrganizationID, &item.MedicalDeviceID, &item.DeviceName,
		&item.CAPACode, &item.SourceType, &item.SourceReference, &item.LotNumber, &item.NCDescription,
		&item.QuarantineDecision, &item.RootCauseMethod, &item.RootCauseSummary, &item.ActionPlan,
		&item.ResponsibleName, &item.TargetDate, &item.VOERequired, &item.VOEObservationPeriod,
		&item.VOEResult, &item.VOENotes, &item.VOEVerifiedBy, &item.VOEVerifiedAt, &item.Status,
		&item.PDTSignedBy, &item.PDTSignedAt, &item.SealHash, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *DMQMSRepository) CreateNCCAPA(ctx context.Context, k *domain.DMNonConformityCAPA) error {
	if k.ID == uuid.Nil {
		k.ID = uuid.New()
	}
	if k.Status == "" {
		k.Status = domain.CAPAStatusOuvert
	}
	if k.VOEResult == "" {
		k.VOEResult = domain.VOEResultEnAttente
	}
	if k.VOEObservationPeriod == "" {
		k.VOEObservationPeriod = "3 mois / 3 lots consécutifs"
	}
	return r.pool.QueryRow(ctx, `
		INSERT INTO dm_nc_capas (
			id, organization_id, medical_device_id, capa_code, source_type, source_reference,
			lot_number, nc_description, quarantine_decision, root_cause_method,
			root_cause_summary, action_plan, responsible_name, target_date,
			voe_required, voe_observation_period, voe_result, status, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		RETURNING created_at, updated_at
	`, k.ID, k.OrganizationID, k.MedicalDeviceID, k.CAPACode, k.SourceType, k.SourceReference,
		k.LotNumber, k.NCDescription, k.QuarantineDecision, k.RootCauseMethod,
		k.RootCauseSummary, k.ActionPlan, k.ResponsibleName, k.TargetDate,
		k.VOERequired, k.VOEObservationPeriod, k.VOEResult, k.Status, k.CreatedBy,
	).Scan(&k.CreatedAt, &k.UpdatedAt)
}

func (r *DMQMSRepository) VerifyCAPAVOE(ctx context.Context, orgID, id uuid.UUID, voeResult, voeNotes string, verifierID uuid.UUID) error {
	now := time.Now().UTC()
	nextStatus := domain.CAPAStatusAttenteVOE
	if voeResult == domain.VOEResultNonEfficace {
		nextStatus = domain.CAPAStatusActionsEnCours
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE dm_nc_capas
		SET voe_result = $1, voe_notes = $2, voe_verified_by = $3, voe_verified_at = $4,
		    status = $5, updated_at = $4
		WHERE id = $6 AND organization_id = $7
	`, voeResult, voeNotes, verifierID, now, nextStatus, id, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("CAPA DM introuvable")
	}
	return nil
}

func (r *DMQMSRepository) CloseNCCAPA(ctx context.Context, orgID, id, pdtID uuid.UUID, sealHash string) error {
	now := time.Now().UTC()
	tag, err := r.pool.Exec(ctx, `
		UPDATE dm_nc_capas
		SET status = $1, pdt_signed_by = $2, pdt_signed_at = $3, seal_hash = $4, updated_at = $3
		WHERE id = $5 AND organization_id = $6
	`, domain.CAPAStatusClotureValidee, pdtID, now, sealHash, id, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("CAPA DM introuvable")
	}
	return nil
}
