package api

import (
	"context"
	"log"
	"time"

	"homolog/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SeedDMQMSData injecte les données de démonstration ISO 13485:2016 (MDF, Matériovigilance, Réclamations, CAPA VOE)
func SeedDMQMSData(ctx context.Context, pool *pgxpool.Pool) {
	if pool == nil {
		return
	}

	var orgID uuid.UUID
	err := pool.QueryRow(ctx, `SELECT id FROM organizations ORDER BY created_at ASC LIMIT 1`).Scan(&orgID)
	if err != nil {
		return
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM dm_medical_device_files WHERE organization_id = $1`, orgID).Scan(&count); err == nil && count > 0 {
		return
	}

	// Récupérer jusqu'à 2 dispositifs médicaux existants
	rows, err := pool.Query(ctx, `SELECT id, commercial_name_fr FROM medical_devices WHERE organization_id = $1 ORDER BY created_at ASC LIMIT 2`, orgID)
	if err != nil {
		return
	}
	var deviceIDs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err == nil {
			deviceIDs = append(deviceIDs, id)
		}
	}
	rows.Close()

	if len(deviceIDs) == 0 {
		return
	}
	dev1 := deviceIDs[0]
	dev2 := dev1
	if len(deviceIDs) > 1 {
		dev2 = deviceIDs[1]
	}

	now := time.Now().UTC()

	// 1. Seed MDF (Medical Device File - Clauses 4.2.3 & 7.3.8)
	_, err = pool.Exec(ctx, `
		INSERT INTO dm_medical_device_files (
			organization_id, medical_device_id, mdf_code, version, status,
			intended_use, technical_specs_summary, manufacturing_sterilization_specs,
			storage_distribution_specs, qc_release_criteria, dhf_reference, iso_14971_risk_file_ref, seal_hash
		) VALUES
		($1, $2, 'MDF-DM-2026-001', 'v2.1', 'en_vigueur',
		 'Accès veineux périphérique de courte durée pour perfusion médicamenteuse et prélèvement sanguin.',
		 'Canule FEP radio-opaque 18G (1.3x45mm), débit 96 ml/min, embase Luer-Lock codée couleur vert.',
		 'Salle propre ISO 7, conditionnement Tyvek/PEBD (ISO 11607), stérilisation Oxyde d''Éthylène (ISO 11135, SAL 10^-6).',
		 'Température ambiante +15°C à +25°C, à l''abri de l''humidité, validité 5 ans.',
		 'Tests étanchéité, force de traction embase >= 15N, résidus ETO < 4mg/dispositif, endotoxines < 20 UE.',
		 'DHF-2025-CAT-01', 'RMF-ISO14971-2025-001', '8f3a1c2d4e5b6a7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c'),
		($1, $3, 'MDF-DM-2026-002', 'v1.0', 'brouillon',
		 'Dispositif médical stérile à usage unique destiné aux soins hospitaliers critiques.',
		 'Spécifications dimensionnelles conformes NF EN ISO 10555-1 & ISO 10993-1 (Biocompatibilité).',
		 'Assemblage automatisé sous flux laminaire ISO 5, stérilisation par irradiation Gamma 25 kGy (ISO 11137).',
		 'Stockage sec +10°C à +30°C, cartons double cannelure scellés.',
		 'Contrôle intégrité scellage Peel-Test, contrôle particulaire, certificat stérilité lot par lot.',
		 'DHF-2026-DM-002', 'RMF-ISO14971-2026-002', '')
		ON CONFLICT (organization_id, mdf_code) DO NOTHING
	`, orgID, dev1, dev2)
	if err != nil {
		log.Printf("[Seed ISO 13485] Erreur MDF: %v", err)
	}

	// 2. Seed Matériovigilance (Clause 8.2.3 & Décret 20-324)
	dl48 := domain.ComputeMateriovigilanceDeadline(now.Add(-12*time.Hour), domain.MVSeverityMenaceGrave48h)
	dl30 := domain.ComputeMateriovigilanceDeadline(now.Add(-5*24*time.Hour), domain.MVSeverityAutre30j)
	mvID1 := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO dm_materiovigilance_incidents (
			id, organization_id, medical_device_id, incident_code, lot_number, udi_code,
			reporter_name, reporter_facility, incident_date, detected_date, severity, legal_deadline_at,
			description, patient_outcome, fsca_required, fsca_reference, fsn_summary, status,
			notified_at, anpp_cnpm_ref, seal_hash
		) VALUES
		($1, $2, $3, 'MV-2026-001', 'LOT-2609-A4', '(01)06130000123457(10)2609A4',
		 'Dr. S. Mansouri (Chef Service Réanimation)', 'CHU Mustapha Pacha — Alger', $4, $5, 'menace_grave_48h', $6,
		 'Rupture suspectée de l''embase Luer-Lock lors de la mise en pression sur pompe à perfusion.',
		 'Aucune séquelle patient — retrait immédiat de la boîte en salle de soins.',
		 TRUE, 'FSCA-2026-DZ-01', 'Alerte de quarantaine préventive sur le lot LOT-2609-A4 auprès des CHU destinataires.',
		 'en_investigation', NULL, '', ''),
		($7, $2, $8, 'MV-2026-002', 'LOT-2604-B2', '(01)06130000998877(10)2604B2',
		 'Pharmacie Centrale Hospitalière', 'EPH Kouba — Alger', $9, $9, 'autre_incident_30j', $10,
		 'Défaut de lisibilité du numéro de lot imprimé sur 3 blisters secondaires.',
		 'Aucun impact clinique — signalé avant ouverture du blister.',
		 FALSE, '', '', 'notifie_anpp_cnpm', $11, 'ANPP/DDM/MV/2026/089',
		 'c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5')
		ON CONFLICT (organization_id, incident_code) DO NOTHING
	`, mvID1, orgID, dev1, now.Add(-14*time.Hour), now.Add(-12*time.Hour), dl48,
		uuid.New(), dev2, now.Add(-5*24*time.Hour), dl30, now.Add(-3*24*time.Hour))
	if err != nil {
		log.Printf("[Seed ISO 13485] Erreur Matériovigilance: %v", err)
	}

	// 3. Seed Réclamations DM (Clause 8.2.2)
	_, err = pool.Exec(ctx, `
		INSERT INTO dm_complaints (
			organization_id, medical_device_id, complaint_code, lot_number, udi_code,
			complainant_type, complainant_name, received_date, description,
			requires_materiovigilance, linked_incident_id, root_cause_analysis, investigation_conclusion, status
		) VALUES
		($1, $2, 'REC-DM-2026-011', 'LOT-2609-A4', '(01)06130000123457(10)2609A4',
		 'hopital_pch', 'CHU Mustapha Pacha (Service Réanimation)', $3,
		 'Signalement de fissuration sur embase Luer-Lock lot LOT-2609-A4 — basculé en urgence Matériovigilance.',
		 TRUE, $4, 'En cours d''analyse par LCQ et ingénierie polymères.', '', 'bascule_materiovigilance'),
		($1, $5, 'REC-DM-2026-012', 'LOT-2610-C1', '(01)06130000998877(10)2610C1',
		 'grossiste', 'SPA Distribution Médicale Est — Constantine', $6,
		 'Carton extérieur légèrement écrasé durant le transport frigorifique, blisters intacts.',
		 FALSE, NULL, 'Défaut de calage palette lors du chargement camion.', 'Aucune altération de la barrière stérile ISO 11607. Remplacement carton secondaire.', 'cloturee')
		ON CONFLICT (organization_id, complaint_code) DO NOTHING
	`, orgID, dev1, now.Add(-12*time.Hour), mvID1, dev2, now.Add(-4*24*time.Hour))
	if err != nil {
		log.Printf("[Seed ISO 13485] Erreur Réclamations DM: %v", err)
	}

	// 4. Seed NC & CAPA DM avec VOE (Clauses 8.3 & 8.5)
	targetDate1 := now.Add(20 * 24 * time.Hour)
	targetDate2 := now.Add(-10 * 24 * time.Hour)
	_, err = pool.Exec(ctx, `
		INSERT INTO dm_nc_capas (
			organization_id, medical_device_id, capa_code, source_type, source_reference,
			lot_number, nc_description, quarantine_decision, root_cause_method,
			root_cause_summary, action_plan, responsible_name, target_date,
			voe_required, voe_observation_period, voe_result, voe_notes, status, seal_hash
		) VALUES
		($1, $2, 'CAPA-DM-2026-004', 'materiovigilance', 'MV-2026-001',
		 'LOT-2609-A4', 'Suspicions de fragilité mécanique sur embase Luer-Lock après stérilisation ETO.',
		 'quarantaine', 'ishikawa',
		 'Variation de température du moule d''injection polypropylène sur la cavité n°4.',
		 '1. Recalibration thermique moule n°4. 2. Renforcement contrôle traction 100% sur cavité 4.',
		 'Ing. R. Benaïssa (Resp. Production DM)', $3,
		 TRUE, '3 mois / 3 lots consécutifs', 'en_attente', '', 'attente_voe', ''),
		($1, $4, 'CAPA-DM-2026-003', 'audit_iso13485', 'AUD-ISO-2026-01',
		 'LOT-2605-D8', 'Écart mineur de température de soudure sur scelleuse Tyvek ligne 2.',
		 'reprise_validee', '5_pourquoi',
		 'Dérive du thermocouple de la barre de soudure supérieure.',
		 'Remplacement thermocouple certifié + qualification opérationnelle (QO) scellage ISO 11607.',
		 'Dr. N. Khelifi (Assurance Qualité)', $5,
		 TRUE, '3 mois / 3 lots consécutifs', 'efficace',
		 'Vérification d''efficacité validée : 0 défaut de pelabilité sur les lots L2606, L2607 et L2608 (Peel-test conforme > 1.5 N/15mm).',
		 'cloture_validee', 'a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2')
		ON CONFLICT (organization_id, capa_code) DO NOTHING
	`, orgID, dev1, targetDate1, dev2, targetDate2)
	if err != nil {
		log.Printf("[Seed ISO 13485] Erreur CAPA DM: %v", err)
	}

	log.Println("[Seed ISO 13485] Données SMQ Dispositifs Médicaux (MDF, Matériovigilance, Réclamations, CAPA VOE) initialisées.")
}
