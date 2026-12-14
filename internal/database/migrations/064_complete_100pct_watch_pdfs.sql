-- ============================================================================
-- Migration 064 : Complétion 100 % des PDF de la Base Juridique Globale (46/46)
-- Rattache les 2 dernières fiches du seed initial aux décrets A4 embarqués
-- ============================================================================

UPDATE regulatory_watch_items
SET document_filename = 'joradp_decret_21_551_redevances_anpp.pdf',
    joradp_number = 'JORADP N° 02 du 09/01/2022 (Décret n° 21-551)'
WHERE legal_reference = 'Arrêté Interministériel Finances / MIPH'
  AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_decret_22_247_bpf.pdf',
    joradp_number = 'JORADP N° 46 du 06/07/2022 (Décret n° 22-247)'
WHERE legal_reference = 'Arrêté Ministériel du 16 Février 2021'
  AND (document_filename IS NULL OR document_filename = '');
