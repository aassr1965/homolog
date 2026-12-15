package domain

import (
	"time"

	"github.com/google/uuid"
)

// ImportLotRelease représente une demande / bordereau de libération de lot importé (DM ou PP - DCE ANPP)
type ImportLotRelease struct {
	ID                       uuid.UUID  `json:"id"`
	OrganizationID           uuid.UUID  `json:"organization_id"`
	ProductKind              string     `json:"product_kind"` // "dm" ou "pp"
	MedicalDeviceID          *uuid.UUID `json:"medical_device_id,omitempty"`
	MedicineID               *uuid.UUID `json:"medicine_id,omitempty"`
	CommercialName           string     `json:"commercial_name"`
	Designation              string     `json:"designation"`
	FormAspect               string     `json:"form_aspect"`
	LotNumber                string     `json:"lot_number"`
	SerialNumber             string     `json:"serial_number"`
	DDF                      *time.Time `json:"ddf,omitempty"`
	DDP                      *time.Time `json:"ddp,omitempty"`
	SalesUnits               string     `json:"sales_units"`
	HomologationOrDERef      string     `json:"homologation_or_de_ref"`
	DMClass                  string     `json:"dm_class"`
	HolderOrExploiter        string     `json:"holder_or_exploiter"`
	ImportProgramAttached    bool       `json:"import_program_attached"`
	ProductionSite           string     `json:"production_site"`
	QCSite                   string     `json:"qc_site"`
	ReleaseSite              string     `json:"release_site"`
	CustomsDeclNumber        string     `json:"customs_decl_number"`
	InvoiceNumber            string     `json:"invoice_number"`
	OriginCertAttached       bool       `json:"origin_cert_attached"`
	TechFormAttached         bool       `json:"tech_form_attached"`
	SamplingPlanAttached     bool       `json:"sampling_plan_attached"`
	IsRelianceLab            bool       `json:"is_reliance_lab"`
	RelianceLabAuthority     string     `json:"reliance_lab_authority,omitempty"`
	RelianceLabReference     string     `json:"reliance_lab_reference,omitempty"`
	IsFirstMarketedLot       bool       `json:"is_first_marketed_lot"`
	LCQValidationNumber      string     `json:"lcq_validation_number,omitempty"`
	LCQValidationDate        *time.Time `json:"lcq_validation_date,omitempty"`
	GalenicRoute             string     `json:"galenic_route,omitempty"`
	LotSize                  int        `json:"lot_size"`
	CalculatedSamplesSummary string     `json:"calculated_samples_summary,omitempty"`
	ColdChainRequired        bool       `json:"cold_chain_required"`
	SealNumber               string     `json:"seal_number,omitempty"`
	DataloggerRef            string     `json:"datalogger_ref,omitempty"`
	TempMinC                 *float64   `json:"temp_min_c,omitempty"`
	TempMaxC                 *float64   `json:"temp_max_c,omitempty"`
	TempExcursion            bool       `json:"temp_excursion"`
	LNCPPReceiptRef          string     `json:"lncpp_receipt_ref,omitempty"`
	LNCPPReceivedAt          *time.Time `json:"lncpp_received_at,omitempty"`
	CustomsArrivalDate       *time.Time `json:"customs_arrival_date,omitempty"`
	ShelfLifeRatioPct        *float64   `json:"shelf_life_ratio_pct,omitempty"`
	MeetsTwoThirdsRule       bool       `json:"meets_two_thirds_rule"`
	Status                   string     `json:"status"`
	CreatedBy                *uuid.UUID `json:"created_by,omitempty"`
	SignedByPDTID            *uuid.UUID `json:"signed_by_pdt_id,omitempty"`
	SignedAt                 *time.Time `json:"signed_at,omitempty"`
	CreatedAt                time.Time  `json:"created_at"`
	UpdatedAt                time.Time  `json:"updated_at"`
}

// CreateImportLotReleaseRequest payload de création d'un dossier de libération de lot importé
type CreateImportLotReleaseRequest struct {
	ProductKind              string     `json:"product_kind"`
	MedicalDeviceID          *uuid.UUID `json:"medical_device_id,omitempty"`
	MedicineID               *uuid.UUID `json:"medicine_id,omitempty"`
	CommercialName           string     `json:"commercial_name"`
	Designation              string     `json:"designation"`
	FormAspect               string     `json:"form_aspect"`
	LotNumber                string     `json:"lot_number"`
	SerialNumber             string     `json:"serial_number"`
	DDF                      string     `json:"ddf"`
	DDP                      string     `json:"ddp"`
	CustomsArrivalDate       string     `json:"customs_arrival_date,omitempty"`
	SalesUnits               string     `json:"sales_units"`
	HomologationOrDERef      string     `json:"homologation_or_de_ref"`
	DMClass                  string     `json:"dm_class"`
	HolderOrExploiter        string     `json:"holder_or_exploiter"`
	ImportProgramAttached    bool       `json:"import_program_attached"`
	ProductionSite           string     `json:"production_site"`
	QCSite                   string     `json:"qc_site"`
	ReleaseSite              string     `json:"release_site"`
	CustomsDeclNumber        string     `json:"customs_decl_number"`
	InvoiceNumber            string     `json:"invoice_number"`
	OriginCertAttached       bool       `json:"origin_cert_attached"`
	TechFormAttached         bool       `json:"tech_form_attached"`
	SamplingPlanAttached     bool       `json:"sampling_plan_attached"`
	IsRelianceLab            bool       `json:"is_reliance_lab"`
	RelianceLabAuthority     string     `json:"reliance_lab_authority,omitempty"`
	RelianceLabReference     string     `json:"reliance_lab_reference,omitempty"`
	IsFirstMarketedLot       bool       `json:"is_first_marketed_lot"`
	LCQValidationNumber      string     `json:"lcq_validation_number,omitempty"`
	LCQValidationDate        string     `json:"lcq_validation_date,omitempty"`
	GalenicRoute             string     `json:"galenic_route,omitempty"`
	LotSize                  int        `json:"lot_size"`
	CalculatedSamplesSummary string     `json:"calculated_samples_summary,omitempty"`
	ColdChainRequired        bool       `json:"cold_chain_required"`
	SealNumber               string     `json:"seal_number,omitempty"`
	DataloggerRef            string     `json:"datalogger_ref,omitempty"`
	TempMinC                 *float64   `json:"temp_min_c,omitempty"`
	TempMaxC                 *float64   `json:"temp_max_c,omitempty"`
	TempExcursion            bool       `json:"temp_excursion"`
	LNCPPReceiptRef          string     `json:"lncpp_receipt_ref,omitempty"`
	PDTOverrideReason        string     `json:"pdt_override_reason,omitempty"`
}

// EvaluateImportTwoThirdsRule vérifie la règle impérative de l'Arrêté du 14 février 2021 :
// à la date d'entrée/dédouanement en Algérie, la durée de validité résiduelle doit être >= 2/3 (66,67 %) de la durée totale.
func EvaluateImportTwoThirdsRule(ddf, ddp, arrival time.Time) (ratioPct float64, meets bool, message string) {
	totalDays := ddp.Sub(ddf).Hours() / 24.0
	if totalDays <= 0 {
		return 0, false, "La date de péremption (DDP) doit être postérieure à la date de fabrication (DDF)."
	}
	remainingDays := ddp.Sub(arrival).Hours() / 24.0
	ratioPct = (remainingDays / totalDays) * 100.0
	if ratioPct < 0 {
		ratioPct = 0
	}
	if ratioPct > 100 {
		ratioPct = 100
	}
	// Arrondi à 1 décimale pour la lisibilité
	ratioPct = float64(int(ratioPct*10+0.5)) / 10.0
	meets = remainingDays/totalDays >= (2.0 / 3.0)
	if meets {
		return ratioPct, true, "Conforme à l'Arrêté du 14 février 2021 (validité résiduelle ≥ 2/3 au dédouanement)."
	}
	return ratioPct, false, "Non conforme à l'Arrêté du 14 février 2021 : la durée de validité résiduelle à l'entrée sur le territoire national est inférieure aux deux tiers (66,7 %)."
}
