package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/config"
	"homolog/internal/domain"
	"homolog/internal/repository"
)

// StockHandler gère le module optionnel Sanad WMS/ERP Pharmaceutique GxP (Jalon 3.8).
type StockHandler struct {
	pool         *pgxpool.Pool
	saasRepo     *repository.SaaSRepository
	auditService *audit.Service
	cfg          *config.Config
}

// NewStockHandler instancie le gestionnaire WMS/ERP.
func NewStockHandler(pool *pgxpool.Pool, saasRepo *repository.SaaSRepository, auditService *audit.Service, cfg *config.Config) *StockHandler {
	return &StockHandler{
		pool:         pool,
		saasRepo:     saasRepo,
		auditService: auditService,
		cfg:          cfg,
	}
}

func (h *StockHandler) isStockEnabled(ctx context.Context, orgID uuid.UUID) bool {
	if h.saasRepo != nil {
		_, features, _, err := h.saasRepo.GetTenantStatusAndFeatures(ctx, orgID)
		if err == nil {
			return features.StockEnabled
		}
	}
	if h.cfg != nil && h.cfg.EnableStockModule {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(os.Getenv("ENABLE_STOCK_MODULE")), "true")
}

func (h *StockHandler) requireStockEnabled(w http.ResponseWriter, r *http.Request, user *auth.SessionUser) bool {
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return false
	}
	if !h.isStockEnabled(r.Context(), user.OrganizationID) {
		writeJSONError(w, http.StatusForbidden, "L'option commerciale Sanad WMS/ERP (Gestion des Stocks & eBMR) n'est pas activée pour votre organisation.")
		return false
	}
	return true
}

func canViewStockFinancials(role string) bool {
	switch domain.UserRole(role) {
	case domain.RoleConsultantExterne, domain.RoleAuditeurInspecteur, domain.RolePartenaireFournisseurAPI:
		return false
	default:
		return true
	}
}

// GetOverview retourne la synthèse KPI du module WMS/ERP (et valorisation CUMP si autorisé).
func (h *StockHandler) GetOverview(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	var warehousesCount, locationsCount, itemsCount, lotsCount int
	var quarantineCount, releasedCount, blockedCount int
	var totalValDZD float64

	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM stock_warehouses WHERE organization_id = $1 AND is_active = TRUE`, user.OrganizationID).Scan(&warehousesCount)
	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM stock_locations WHERE organization_id = $1 AND is_active = TRUE`, user.OrganizationID).Scan(&locationsCount)
	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM stock_items WHERE organization_id = $1 AND is_active = TRUE`, user.OrganizationID).Scan(&itemsCount)
	_ = h.pool.QueryRow(r.Context(), `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE status IN ('QUARANTAINE', 'QUARANTAINE_RETOUR')),
			COUNT(*) FILTER (WHERE status = 'LIBERE'),
			COUNT(*) FILTER (WHERE status IN ('BLOQUE_EXCURSION', 'BLOQUE_RAPPEL', 'REJETE', 'EXPIRE')),
			COALESCE(SUM(l.quantity_on_hand * COALESCE(NULLIF(i.cump_dzd, 0), l.unit_cost_dzd)), 0)
		FROM stock_lots l
		JOIN stock_items i ON i.id = l.item_id
		WHERE l.organization_id = $1
	`, user.OrganizationID).Scan(&lotsCount, &quarantineCount, &releasedCount, &blockedCount, &totalValDZD)

	resp := map[string]any{
		"stock_enabled":    true,
		"warehouses_count": warehousesCount,
		"locations_count":  locationsCount,
		"items_count":      itemsCount,
		"lots_count":       lotsCount,
		"quarantine_lots":  quarantineCount,
		"released_lots":    releasedCount,
		"blocked_lots":     blockedCount,
	}
	if canViewStockFinancials(user.Role) {
		resp["total_valuation_cump_dzd"] = domain.StockCentsToDZD(domain.StockDZDToCents(totalValDZD))
	}
	writeJSON(w, http.StatusOK, resp)
}

// ListWilayas retourne le référentiel des 69 wilayas d'Algérie.
func (h *StockHandler) ListWilayas(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	rows, err := h.pool.Query(r.Context(), `SELECT code, name_fr, name_ar FROM dz_wilayas ORDER BY code ASC`)
	if err != nil {
		log.Printf("[Stock] Erreur lecture wilayas : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur chargement référentiel wilayas")
		return
	}
	defer rows.Close()

	wilayas := make([]domain.WilayaDZ, 0, 69)
	for rows.Next() {
		var item domain.WilayaDZ
		if err := rows.Scan(&item.Code, &item.NameFR, &item.NameAR); err == nil {
			wilayas = append(wilayas, item)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"wilayas": wilayas,
		"count":   len(wilayas),
	})
}

// InitDefaultZones crée de manière idempotente l'entrepôt principal et les 6 zones types BPF uniquement.
func (h *StockHandler) InitDefaultZones(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	var warehouseID uuid.UUID
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO stock_warehouses (organization_id, code, name_fr, name_ar, wilaya_code, warehouse_type, created_by)
		VALUES ($1, 'ENT-PRINCIPAL', 'Entrepôt Pharmaceutique Principal', 'المستودع الصيدلاني الرئيسي', '16', 'principal', $2)
		ON CONFLICT (organization_id, code) DO UPDATE SET updated_at = NOW()
		RETURNING id
	`, user.OrganizationID, user.UserID).Scan(&warehouseID)
	if err != nil {
		log.Printf("[Stock] Erreur init entrepôt principal : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur initialisation entrepôt principal")
		return
	}

	defaultZones := []struct {
		code       string
		nameFR     string
		nameAR     string
		zoneType   string
		minT, maxT float64
		restricted bool
	}{
		{"Z-AMB-15-25", "Zone Ambiante (15–25 °C)", "منطقة حرارة عادية (15–25°م)", domain.StockZoneAmbient15_25, 15.0, 25.0, false},
		{"Z-FROID-2-8", "Chambre Froide (2–8 °C)", "غرفة التبريد (2–8°م)", domain.StockZoneCold2_8, 2.0, 8.0, false},
		{"Z-QUARANTAINE", "Zone Quarantaine", "منطقة الحجر الصحي", domain.StockZoneQuarantine, 15.0, 25.0, false},
		{"Z-REJETS", "Zone Rejets & Non-Conformes", "منطقة الرفض وعدم المطابقة", domain.StockZoneRejected, 15.0, 25.0, true},
		{"Z-ECHANT-CQ", "Échantillothèque CQ", "مكتبة عينات مراقبة الجودة", domain.StockZoneQCSample, 15.0, 25.0, true},
		{"Z-PSYCHOTROPES", "Coffre Psychotropes (Décret 19-379)", "خزنة المؤثرات العقلية (مرسوم 19-379)", domain.StockZonePsychotropicSafe, 15.0, 25.0, true},
	}

	createdCount := 0
	for _, z := range defaultZones {
		tag, err := h.pool.Exec(r.Context(), `
			INSERT INTO stock_locations (organization_id, warehouse_id, code, name_fr, name_ar, zone_type, min_temp_c, max_temp_c, is_restricted)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (organization_id, warehouse_id, code) DO NOTHING
		`, user.OrganizationID, warehouseID, z.code, z.nameFR, z.nameAR, z.zoneType, z.minT, z.maxT, z.restricted)
		if err == nil && tag.RowsAffected() > 0 {
			createdCount++
		}
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STOCK_DEFAULT_ZONES_INITIALIZED",
			EntityType:     "stock_warehouse",
			EntityID:       warehouseID.String(),
			Details: map[string]any{
				"warehouse_code": "ENT-PRINCIPAL",
				"zones_created":  createdCount,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"warehouse_id":  warehouseID,
		"zones_created": createdCount,
		"message":       "Entrepôt principal et 6 zones types BPF initialisés",
	})
}

// ListWarehouses retourne les entrepôts actifs de l'organisation.
func (h *StockHandler) ListWarehouses(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id, organization_id, code, name_fr, COALESCE(name_ar,''), COALESCE(wilaya_code,''), COALESCE(address,''), warehouse_type, is_active, created_at
		FROM stock_warehouses
		WHERE organization_id = $1
		ORDER BY created_at ASC
		LIMIT 100
	`, user.OrganizationID)
	if err != nil {
		log.Printf("[Stock] Erreur liste entrepôts : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur chargement entrepôts")
		return
	}
	defer rows.Close()

	items := make([]domain.StockWarehouse, 0)
	for rows.Next() {
		var wh domain.StockWarehouse
		if err := rows.Scan(&wh.ID, &wh.OrganizationID, &wh.Code, &wh.NameFR, &wh.NameAR, &wh.WilayaCode, &wh.Address, &wh.WarehouseType, &wh.IsActive, &wh.CreatedAt); err == nil {
			items = append(items, wh)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"warehouses": items, "count": len(items)})
}

// CreateWarehouse crée un nouvel entrepôt pharmaceutique.
func (h *StockHandler) CreateWarehouse(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	var req struct {
		Code          string `json:"code"`
		NameFR        string `json:"name_fr"`
		NameAR        string `json:"name_ar"`
		WilayaCode    string `json:"wilaya_code"`
		Address       string `json:"address"`
		WarehouseType string `json:"warehouse_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	req.NameFR = strings.TrimSpace(req.NameFR)
	if req.Code == "" || req.NameFR == "" {
		writeJSONError(w, http.StatusBadRequest, "Le code et le nom de l'entrepôt sont obligatoires")
		return
	}
	if req.WarehouseType == "" {
		req.WarehouseType = "principal"
	}
	var wilayaPtr *string
	if wc := strings.TrimSpace(req.WilayaCode); wc != "" {
		wilayaPtr = &wc
	}

	var wh domain.StockWarehouse
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO stock_warehouses (organization_id, code, name_fr, name_ar, wilaya_code, address, warehouse_type, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, organization_id, code, name_fr, COALESCE(name_ar,''), COALESCE(wilaya_code,''), COALESCE(address,''), warehouse_type, is_active, created_at
	`, user.OrganizationID, req.Code, req.NameFR, strings.TrimSpace(req.NameAR), wilayaPtr, strings.TrimSpace(req.Address), req.WarehouseType, user.UserID).Scan(
		&wh.ID, &wh.OrganizationID, &wh.Code, &wh.NameFR, &wh.NameAR, &wh.WilayaCode, &wh.Address, &wh.WarehouseType, &wh.IsActive, &wh.CreatedAt,
	)
	if err != nil {
		log.Printf("[Stock] Erreur création entrepôt : %v", err)
		writeJSONError(w, http.StatusConflict, "Impossible de créer l'entrepôt (code déjà existant ou wilaya invalide)")
		return
	}
	writeJSON(w, http.StatusCreated, wh)
}

// ListLocations retourne les zones/emplacements de stockage de l'organisation.
func (h *StockHandler) ListLocations(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	warehouseID := strings.TrimSpace(r.URL.Query().Get("warehouse_id"))
	var (
		rows interface {
			Next() bool
			Scan(dest ...any) error
			Close()
		}
		err error
	)
	if warehouseID != "" {
		if whUUID, parseErr := uuid.Parse(warehouseID); parseErr == nil {
			rows, err = h.pool.Query(r.Context(), `
				SELECT id, organization_id, warehouse_id, code, name_fr, COALESCE(name_ar,''), zone_type, min_temp_c, max_temp_c, is_restricted, is_active, created_at
				FROM stock_locations
				WHERE organization_id = $1 AND warehouse_id = $2
				ORDER BY code ASC
				LIMIT 500
			`, user.OrganizationID, whUUID)
		} else {
			writeJSONError(w, http.StatusBadRequest, "warehouse_id invalide")
			return
		}
	} else {
		rows, err = h.pool.Query(r.Context(), `
			SELECT id, organization_id, warehouse_id, code, name_fr, COALESCE(name_ar,''), zone_type, min_temp_c, max_temp_c, is_restricted, is_active, created_at
			FROM stock_locations
			WHERE organization_id = $1
			ORDER BY code ASC
			LIMIT 500
		`, user.OrganizationID)
	}
	if err != nil {
		log.Printf("[Stock] Erreur liste emplacements : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur chargement emplacements")
		return
	}
	defer rows.Close()

	locs := make([]domain.StockLocation, 0)
	for rows.Next() {
		var l domain.StockLocation
		if err := rows.Scan(&l.ID, &l.OrganizationID, &l.WarehouseID, &l.Code, &l.NameFR, &l.NameAR, &l.ZoneType, &l.MinTempC, &l.MaxTempC, &l.IsRestricted, &l.IsActive, &l.CreatedAt); err == nil {
			locs = append(locs, l)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"locations": locs, "count": len(locs)})
}

// CreateLocation crée une zone ou un emplacement de stockage dans un entrepôt du tenant.
func (h *StockHandler) CreateLocation(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	var req struct {
		WarehouseID  string   `json:"warehouse_id"`
		Code         string   `json:"code"`
		NameFR       string   `json:"name_fr"`
		NameAR       string   `json:"name_ar"`
		ZoneType     string   `json:"zone_type"`
		MinTempC     *float64 `json:"min_temp_c"`
		MaxTempC     *float64 `json:"max_temp_c"`
		IsRestricted bool     `json:"is_restricted"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	whID, err := uuid.Parse(strings.TrimSpace(req.WarehouseID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "warehouse_id invalide")
		return
	}
	// Vérifier que l'entrepôt appartient bien au tenant
	var exists bool
	_ = h.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM stock_warehouses WHERE id = $1 AND organization_id = $2)`, whID, user.OrganizationID).Scan(&exists)
	if !exists {
		writeJSONError(w, http.StatusNotFound, "Entrepôt introuvable dans cette organisation")
		return
	}

	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	req.NameFR = strings.TrimSpace(req.NameFR)
	req.ZoneType = strings.TrimSpace(req.ZoneType)
	if req.Code == "" || req.NameFR == "" || req.ZoneType == "" {
		writeJSONError(w, http.StatusBadRequest, "code, name_fr et zone_type sont obligatoires")
		return
	}

	var loc domain.StockLocation
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO stock_locations (organization_id, warehouse_id, code, name_fr, name_ar, zone_type, min_temp_c, max_temp_c, is_restricted)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, organization_id, warehouse_id, code, name_fr, COALESCE(name_ar,''), zone_type, min_temp_c, max_temp_c, is_restricted, is_active, created_at
	`, user.OrganizationID, whID, req.Code, req.NameFR, strings.TrimSpace(req.NameAR), req.ZoneType, req.MinTempC, req.MaxTempC, req.IsRestricted).Scan(
		&loc.ID, &loc.OrganizationID, &loc.WarehouseID, &loc.Code, &loc.NameFR, &loc.NameAR, &loc.ZoneType, &loc.MinTempC, &loc.MaxTempC, &loc.IsRestricted, &loc.IsActive, &loc.CreatedAt,
	)
	if err != nil {
		log.Printf("[Stock] Erreur création emplacement : %v", err)
		writeJSONError(w, http.StatusConflict, "Impossible de créer l'emplacement (code déjà utilisé)")
		return
	}
	writeJSON(w, http.StatusCreated, loc)
}

// ListItems retourne le catalogue des articles WMS/ERP (avec masquage CUMP aux tiers externes).
func (h *StockHandler) ListItems(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	showFin := canViewStockFinancials(user.Role)

	rows, err := h.pool.Query(r.Context(), `
		SELECT id, organization_id, item_code, name_fr, COALESCE(name_ar,''), category,
		       medicine_id, medical_device_id, COALESCE(gtin,''), unit_of_measure, cump_dzd,
		       min_temp_c, max_temp_c, is_psychotropic, requires_sscc, requires_serialization,
		       shelf_life_days, min_client_shelf_life_days, retest_period_days, is_active, created_at
		FROM stock_items
		WHERE organization_id = $1
		ORDER BY item_code ASC
		LIMIT 500
	`, user.OrganizationID)
	if err != nil {
		log.Printf("[Stock] Erreur liste articles : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur chargement catalogue articles")
		return
	}
	defer rows.Close()

	items := make([]domain.StockItem, 0)
	for rows.Next() {
		var it domain.StockItem
		var cump float64
		if err := rows.Scan(
			&it.ID, &it.OrganizationID, &it.ItemCode, &it.NameFR, &it.NameAR, &it.Category,
			&it.MedicineID, &it.MedicalDeviceID, &it.GTIN, &it.UnitOfMeasure, &cump,
			&it.MinTempC, &it.MaxTempC, &it.IsPsychotropic, &it.RequiresSSCC, &it.RequiresSerialization,
			&it.ShelfLifeDays, &it.MinClientShelfLifeDays, &it.RetestPeriodDays, &it.IsActive, &it.CreatedAt,
		); err == nil {
			if showFin {
				v := domain.StockCentsToDZD(domain.StockDZDToCents(cump))
				it.CUMPDZD = &v
			}
			items = append(items, it)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

// CreateItem crée un nouvel article (intrant MP/AC/SF ou produit fini lié à medicines/medical_devices).
func (h *StockHandler) CreateItem(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	var req struct {
		ItemCode               string   `json:"item_code"`
		NameFR                 string   `json:"name_fr"`
		NameAR                 string   `json:"name_ar"`
		Category               string   `json:"category"`
		MedicineID             string   `json:"medicine_id"`
		MedicalDeviceID        string   `json:"medical_device_id"`
		GTIN                   string   `json:"gtin"`
		UnitOfMeasure          string   `json:"unit_of_measure"`
		InitialCUMPDZD         float64  `json:"cump_dzd"`
		MinTempC               *float64 `json:"min_temp_c"`
		MaxTempC               *float64 `json:"max_temp_c"`
		IsPsychotropic         bool     `json:"is_psychotropic"`
		RequiresSSCC           bool     `json:"requires_sscc"`
		RequiresSerialization  bool     `json:"requires_serialization"`
		ShelfLifeDays          int      `json:"shelf_life_days"`
		MinClientShelfLifeDays int      `json:"min_client_shelf_life_days"`
		RetestPeriodDays       int      `json:"retest_period_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	req.ItemCode = strings.ToUpper(strings.TrimSpace(req.ItemCode))
	req.NameFR = strings.TrimSpace(req.NameFR)
	req.Category = strings.ToUpper(strings.TrimSpace(req.Category))
	if req.ItemCode == "" || req.NameFR == "" || req.Category == "" {
		writeJSONError(w, http.StatusBadRequest, "item_code, name_fr et category sont obligatoires")
		return
	}
	if req.UnitOfMeasure == "" {
		req.UnitOfMeasure = "unite"
	}
	if req.MinClientShelfLifeDays <= 0 {
		req.MinClientShelfLifeDays = 180
	}
	// Contenants SSCC obligatoires pour MP, AC et Psychotropes (Jalon 3.8.2)
	if req.IsPsychotropic || req.Category == domain.StockCatMPAPI || req.Category == domain.StockCatMPExcipient ||
		req.Category == domain.StockCatACPrimaire || req.Category == domain.StockCatACSecond {
		req.RequiresSSCC = true
	}

	var medID, dmID *uuid.UUID
	if s := strings.TrimSpace(req.MedicineID); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			medID = &id
		}
	}
	if s := strings.TrimSpace(req.MedicalDeviceID); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			dmID = &id
		}
	}

	cumpExact := domain.StockCentsToDZD(domain.StockDZDToCents(req.InitialCUMPDZD))

	var it domain.StockItem
	var cump float64
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO stock_items (
			organization_id, item_code, name_fr, name_ar, category,
			medicine_id, medical_device_id, gtin, unit_of_measure, cump_dzd,
			min_temp_c, max_temp_c, is_psychotropic, requires_sscc, requires_serialization,
			shelf_life_days, min_client_shelf_life_days, retest_period_days, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		RETURNING id, organization_id, item_code, name_fr, COALESCE(name_ar,''), category,
		          medicine_id, medical_device_id, COALESCE(gtin,''), unit_of_measure, cump_dzd,
		          min_temp_c, max_temp_c, is_psychotropic, requires_sscc, requires_serialization,
		          shelf_life_days, min_client_shelf_life_days, retest_period_days, is_active, created_at
	`, user.OrganizationID, req.ItemCode, req.NameFR, strings.TrimSpace(req.NameAR), req.Category,
		medID, dmID, strings.TrimSpace(req.GTIN), req.UnitOfMeasure, cumpExact,
		req.MinTempC, req.MaxTempC, req.IsPsychotropic, req.RequiresSSCC, req.RequiresSerialization,
		req.ShelfLifeDays, req.MinClientShelfLifeDays, req.RetestPeriodDays, user.UserID,
	).Scan(
		&it.ID, &it.OrganizationID, &it.ItemCode, &it.NameFR, &it.NameAR, &it.Category,
		&it.MedicineID, &it.MedicalDeviceID, &it.GTIN, &it.UnitOfMeasure, &cump,
		&it.MinTempC, &it.MaxTempC, &it.IsPsychotropic, &it.RequiresSSCC, &it.RequiresSerialization,
		&it.ShelfLifeDays, &it.MinClientShelfLifeDays, &it.RetestPeriodDays, &it.IsActive, &it.CreatedAt,
	)
	if err != nil {
		log.Printf("[Stock] Erreur création article : %v", err)
		writeJSONError(w, http.StatusConflict, "Impossible de créer l'article (code déjà existant ou référence invalide)")
		return
	}
	if canViewStockFinancials(user.Role) {
		it.CUMPDZD = &cump
	}
	writeJSON(w, http.StatusCreated, it)
}

// ListLots retourne les lots en stock de l'organisation (filtrables par status).
func (h *StockHandler) ListLots(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	showFin := canViewStockFinancials(user.Role)
	statusFilter := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status")))

	rows, err := h.pool.Query(r.Context(), `
		SELECT l.id, l.organization_id, l.item_id, i.item_code, i.name_fr,
		       l.location_id, COALESCE(loc.code, ''), l.lot_number, COALESCE(l.supplier_lot_number,''),
		       l.status, l.quantity_on_hand, l.quantity_reserved, l.unit_cost_dzd, l.currency,
		       l.manufacture_date, l.expiry_date, l.retest_date, l.potency_pct, l.moisture_pct,
		       COALESCE(l.block_reason,''), l.created_at
		FROM stock_lots l
		JOIN stock_items i ON i.id = l.item_id
		LEFT JOIN stock_locations loc ON loc.id = l.location_id
		WHERE l.organization_id = $1
		  AND ($2 = '' OR l.status = $2)
		ORDER BY l.expiry_date ASC NULLS LAST, l.created_at DESC
		LIMIT 200
	`, user.OrganizationID, statusFilter)
	if err != nil {
		log.Printf("[Stock] Erreur liste lots : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur chargement des lots")
		return
	}
	defer rows.Close()

	lots := make([]domain.StockLot, 0)
	for rows.Next() {
		var l domain.StockLot
		var unitCost float64
		if err := rows.Scan(
			&l.ID, &l.OrganizationID, &l.ItemID, &l.ItemCode, &l.ItemNameFR,
			&l.LocationID, &l.LocationCode, &l.LotNumber, &l.SupplierLotNumber,
			&l.Status, &l.QuantityOnHand, &l.QuantityReserved, &unitCost, &l.Currency,
			&l.ManufactureDate, &l.ExpiryDate, &l.RetestDate, &l.PotencyPct, &l.MoisturePct,
			&l.BlockReason, &l.CreatedAt,
		); err == nil {
			if showFin {
				v := domain.StockCentsToDZD(domain.StockDZDToCents(unitCost))
				l.UnitCostDZD = &v
			}
			lots = append(lots, l)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"lots": lots, "count": len(lots)})
}
