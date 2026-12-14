-- ============================================================================
-- Migration 063 : Promotion & Rattachement Garanti des 24 PDF JORADP A4
-- au Socle Global SaaS (organization_id IS NULL) visible par le Super-Admin
-- ============================================================================

-- 1. Rattacher les PDF A4 à toutes les fiches globales existantes (y compris 20-324, 20-325, 10 Mai 2021)
UPDATE regulatory_watch_items SET document_filename = 'joradp_loi_18_11_sante.pdf'
WHERE legal_reference = 'Loi n° 18-11' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_decret_19_190_anpp.pdf'
WHERE legal_reference = 'Décret Exécutif N° 19-190' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_decret_20_324_homologation_dm.pdf', joradp_number = 'JORADP N° 69 du 25/11/2020'
WHERE legal_reference = 'Décret Exécutif N° 20-324' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_decret_20_325_enregistrement_medicaments.pdf', joradp_number = 'JORADP N° 69 du 25/11/2020'
WHERE legal_reference = 'Décret Exécutif N° 20-325' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_decret_20_326_ceim_prix.pdf', joradp_number = 'JORADP N° 69 du 25/11/2020'
WHERE legal_reference = 'Décret Exécutif N° 20-326' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_decret_23_105_ceim_prix.pdf'
WHERE legal_reference = 'Décret Exécutif N° 20-326 / 23-105' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_arrete_27_12_2020_dossier_ctd.pdf', joradp_number = 'JORADP N° 78 du 27/12/2020'
WHERE legal_reference = 'Arrêté CTD du 27 Décembre 2020' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_decret_21_82_etablissements_pharma.pdf'
WHERE legal_reference = 'Décret Exécutif N° 21-82' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_arrete_10_05_2021_homologation_dm.pdf', joradp_number = 'JORADP N° 55 du 14/07/2021'
WHERE legal_reference IN ('Arrêté Ministériel du 10 Mai 2021', 'Arrêté DM du 10 Mai 2021') AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_arrete_23_06_2021_modif_dm.pdf'
WHERE legal_reference = 'Arrêté du 23 Juin 2021' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_arrete_05_10_2021_distribution_bpdg.pdf'
WHERE legal_reference = 'Arrêté du 5 Octobre 2021' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_arrete_20_12_2021_importation.pdf', joradp_number = 'JORADP N° 09 du 02/02/2022'
WHERE legal_reference = 'Arrêté du 20 Décembre 2021' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_decret_21_551_redevances_anpp.pdf'
WHERE legal_reference = 'Décret Exécutif N° 21-551' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_decret_22_247_bpf.pdf', joradp_number = 'JORADP N° 46 du 06/07/2022'
WHERE legal_reference = 'Décret Exécutif N° 22-247' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_decret_24_112_psychotropes.pdf', joradp_number = 'JORADP N° 19 du 18/03/2024'
WHERE legal_reference = 'Décret Exécutif N° 24-112 / 19-379' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_loi_15_04_signature_electronique.pdf'
WHERE legal_reference = 'Loi 15-04 / Loi 18-07 / 21 CFR Part 11' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_arrete_22_09_2025_fabrication.pdf', joradp_number = 'JORADP N° 18 du 10/03/2026'
WHERE legal_reference = 'Arrêté du 22 Septembre 2025' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items SET document_filename = 'joradp_arrete_01_10_2025_exploitation.pdf', joradp_number = 'JORADP N° 19 du 15/03/2026'
WHERE legal_reference = 'Arrêté du 1er Octobre 2025' AND (document_filename IS NULL OR document_filename = '');

-- 2. Promouvoir en socle global (organization_id = NULL) tous les textes officiels (created_by IS NULL) insérés au niveau tenant par 060/061/062
DO $$
DECLARE
    ref_rec RECORD;
    global_id UUID;
BEGIN
    FOR ref_rec IN
        SELECT DISTINCT legal_reference
        FROM regulatory_watch_items
        WHERE organization_id IS NOT NULL
          AND created_by IS NULL
          AND legal_reference IS NOT NULL
          AND legal_reference <> ''
    LOOP
        SELECT id INTO global_id
        FROM regulatory_watch_items
        WHERE organization_id IS NULL AND legal_reference = ref_rec.legal_reference
        LIMIT 1;

        IF global_id IS NULL THEN
            SELECT id INTO global_id
            FROM regulatory_watch_items
            WHERE organization_id IS NOT NULL
              AND created_by IS NULL
              AND legal_reference = ref_rec.legal_reference
            ORDER BY (COALESCE(document_filename, '') <> '') DESC, created_at ASC, id ASC
            LIMIT 1;

            IF global_id IS NOT NULL THEN
                UPDATE regulatory_watch_items SET organization_id = NULL WHERE id = global_id;
            END IF;
        END IF;

        IF global_id IS NOT NULL THEN
            DELETE FROM regulatory_watch_items
            WHERE organization_id IS NOT NULL
              AND created_by IS NULL
              AND legal_reference = ref_rec.legal_reference;
        END IF;
    END LOOP;
END $$;
