package domain

import (
	"math"
	"time"

	"github.com/google/uuid"
)

// Statuts BPF des lots en stock (Jalon 3.8)
const (
	StockLotStatusQuarantine       = "QUARANTAINE"
	StockLotStatusReleased         = "LIBERE"
	StockLotStatusBlockedExcursion = "BLOQUE_EXCURSION"
	StockLotStatusBlockedRecall    = "BLOQUE_RAPPEL"
	StockLotStatusReturnQuarantine = "QUARANTAINE_RETOUR"
	StockLotStatusRejected         = "REJETE"
	StockLotStatusExpired          = "EXPIRE"
)

// Types de zones d'entrepôt pharmaceutique BPF
const (
	StockZoneAmbient15_25     = "ambient_15_25"
	StockZoneCold2_8          = "cold_2_8"
	StockZoneQuarantine       = "quarantine"
	StockZoneRejected         = "rejected"
	StockZoneQCSample         = "qc_sample"
	StockZonePsychotropicSafe = "psychotropic_vault"
)

// Catégories d'articles pharmaceutiques
const (
	StockCatMPAPI       = "MP_API"
	StockCatMPExcipient = "MP_EXCIPIENT"
	StockCatACPrimaire  = "AC_PRIMAIRE"
	StockCatACSecond    = "AC_SECONDAIRE"
	StockCatSFVrac      = "SF_VRAC"
	StockCatPF          = "PF"
	StockCatDM          = "DM"
	StockCatCQReactif   = "CQ_REACTIF"
)

// QtyToMicros convertit une quantité (NUMERIC 18,4) en dix-millièmes entiers (10^4) pour éliminer toute dérive float64.
func QtyToMicros(q float64) int64 {
	return int64(math.Round(q * 10000.0))
}

// MicrosToQty reconvertit un entier 10^4 en quantité exacte à 4 décimales.
func MicrosToQty(m int64) float64 {
	return float64(m) / 10000.0
}

// StockDZDToCents convertit un montant DZD en centimes entiers (int64).
func StockDZDToCents(v float64) int64 {
	return int64(math.Round(v * 100.0))
}

// StockCentsToDZD reconvertit des centimes entiers en montant DZD exact à 2 décimales.
func StockCentsToDZD(c int64) float64 {
	return float64(c) / 100.0
}

// ComputeNewCUMP calcule le Coût Unitaire Moyen Pondéré (SCF algérien) après chaque entrée,
// en arithmétique entière exacte (centimes + dix-millièmes) afin d'éviter toute dérive IEEE-754.
func ComputeNewCUMP(existingQty, existingCUMP, incomingQty, incomingUnitCost float64) float64 {
	exQ := QtyToMicros(existingQty)
	inQ := QtyToMicros(incomingQty)
	totalQ := exQ + inQ
	if totalQ <= 0 {
		return StockCentsToDZD(StockDZDToCents(incomingUnitCost))
	}
	exCostCents := StockDZDToCents(existingCUMP)
	inCostCents := StockDZDToCents(incomingUnitCost)
	// Somme pondérée en (centimes * 10^4), divisée par totalQ (en 10^4) -> centimes arrondis au plus proche
	num := exQ*exCostCents + inQ*inCostCents
	newCents := (num + totalQ/2) / totalQ
	return StockCentsToDZD(newCents)
}

// WilayaDZ représente une des 69 wilayas d'Algérie.
type WilayaDZ struct {
	Code   string `json:"code"`
	NameFR string `json:"name_fr"`
	NameAR string `json:"name_ar"`
}

// StockWarehouse représente un entrepôt pharmaceutique.
type StockWarehouse struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	Code           string    `json:"code"`
	NameFR         string    `json:"name_fr"`
	NameAR         string    `json:"name_ar,omitempty"`
	WilayaCode     string    `json:"wilaya_code,omitempty"`
	Address        string    `json:"address,omitempty"`
	WarehouseType  string    `json:"warehouse_type"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
}

// StockLocation représente une zone ou un emplacement de stockage BPF.
type StockLocation struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	WarehouseID    uuid.UUID `json:"warehouse_id"`
	Code           string    `json:"code"`
	NameFR         string    `json:"name_fr"`
	NameAR         string    `json:"name_ar,omitempty"`
	ZoneType       string    `json:"zone_type"`
	MinTempC       *float64  `json:"min_temp_c,omitempty"`
	MaxTempC       *float64  `json:"max_temp_c,omitempty"`
	IsRestricted   bool      `json:"is_restricted"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
}

// StockItem représente un article du catalogue WMS/ERP (MP, AC, SF, PF, DM).
type StockItem struct {
	ID                     uuid.UUID  `json:"id"`
	OrganizationID         uuid.UUID  `json:"organization_id"`
	ItemCode               string     `json:"item_code"`
	NameFR                 string     `json:"name_fr"`
	NameAR                 string     `json:"name_ar,omitempty"`
	Category               string     `json:"category"`
	MedicineID             *uuid.UUID `json:"medicine_id,omitempty"`
	MedicalDeviceID        *uuid.UUID `json:"medical_device_id,omitempty"`
	GTIN                   string     `json:"gtin,omitempty"`
	UnitOfMeasure          string     `json:"unit_of_measure"`
	CUMPDZD                *float64   `json:"cump_dzd,omitempty"` // masqué (nil) aux tiers externes
	MinTempC               *float64   `json:"min_temp_c,omitempty"`
	MaxTempC               *float64   `json:"max_temp_c,omitempty"`
	IsPsychotropic         bool       `json:"is_psychotropic"`
	RequiresSSCC           bool       `json:"requires_sscc"`
	RequiresSerialization  bool       `json:"requires_serialization"`
	ShelfLifeDays          int        `json:"shelf_life_days"`
	MinClientShelfLifeDays int        `json:"min_client_shelf_life_days"`
	RetestPeriodDays       int        `json:"retest_period_days"`
	IsActive               bool       `json:"is_active"`
	CreatedAt              time.Time  `json:"created_at"`
}

// StockLot représente un lot physique tracé en stock.
type StockLot struct {
	ID                uuid.UUID  `json:"id"`
	OrganizationID    uuid.UUID  `json:"organization_id"`
	ItemID            uuid.UUID  `json:"item_id"`
	ItemCode          string     `json:"item_code,omitempty"`
	ItemNameFR        string     `json:"item_name_fr,omitempty"`
	LocationID        *uuid.UUID `json:"location_id,omitempty"`
	LocationCode      string     `json:"location_code,omitempty"`
	LotNumber         string     `json:"lot_number"`
	SupplierLotNumber string     `json:"supplier_lot_number,omitempty"`
	Status            string     `json:"status"`
	QuantityOnHand    float64    `json:"quantity_on_hand"`
	QuantityReserved  float64    `json:"quantity_reserved"`
	UnitCostDZD       *float64   `json:"unit_cost_dzd,omitempty"` // masqué (nil) aux tiers externes
	Currency          string     `json:"currency"`
	ManufactureDate   *time.Time `json:"manufacture_date,omitempty"`
	ExpiryDate        *time.Time `json:"expiry_date,omitempty"`
	RetestDate        *time.Time `json:"retest_date,omitempty"`
	PotencyPct        float64    `json:"potency_pct"`
	MoisturePct       float64    `json:"moisture_pct"`
	BlockReason       string     `json:"block_reason,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}
