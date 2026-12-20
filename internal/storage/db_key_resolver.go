package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DBEnvelopeKeyResolver gère des clés de données (DEK) AES-256 distinctes par organisation,
// stockées chiffrées (wrapped_dek) dans PostgreSQL (tenant_encryption_keys) par la Master Key (KEK).
type DBEnvelopeKeyResolver struct {
	pool      *pgxpool.Pool
	masterKey []byte
	fallback  *StaticKeyResolver

	mu          sync.RWMutex
	activeCache map[string]cachedDEK
	verCache    map[string][]byte
}

type cachedDEK struct {
	version uint32
	dek     []byte
}

func NewDBEnvelopeKeyResolver(pool *pgxpool.Pool, masterKey []byte) (*DBEnvelopeKeyResolver, error) {
	fb, err := NewStaticKeyResolver(masterKey)
	if err != nil {
		return nil, err
	}
	cp := make([]byte, 32)
	copy(cp, masterKey)
	return &DBEnvelopeKeyResolver{
		pool:        pool,
		masterKey:   cp,
		fallback:    fb,
		activeCache: make(map[string]cachedDEK),
		verCache:    make(map[string][]byte),
	}, nil
}

// MasterKeyFingerprint retourne les 16 premiers caractères hex du SHA-256 de la Master Key (sans jamais exposer la clé).
func (r *DBEnvelopeKeyResolver) MasterKeyFingerprint() string {
	sum := sha256.Sum256(r.masterKey)
	return hex.EncodeToString(sum[:8])
}

// SplitCurrentMasterKey2Of3 génère 3 parts (seuil 2-sur-3) de la Master Key active (rétrocompatibilité).
func (r *DBEnvelopeKeyResolver) SplitCurrentMasterKey2Of3() ([]string, error) {
	bundle, err := SplitMasterKeyVSS2Of3(r.masterKey)
	if err != nil {
		return nil, err
	}
	return bundle.Shares, nil
}

// SplitCurrentMasterKeyVSS2Of3 génère 3 parts vérifiables (Feldman VSS P-384) et leurs engagements publics (C0, C1).
func (r *DBEnvelopeKeyResolver) SplitCurrentMasterKeyVSS2Of3() (*VSSSplitBundle, error) {
	return SplitMasterKeyVSS2Of3(r.masterKey)
}

// VerifySingleVSSShare2Of3 vérifie cryptographiquement qu'une seule part est valide vis-à-vis des engagements
// publics (C0, C1) ET que C0 correspond bien à la Master Key active de l'instance, sans exposer la clé.
func (r *DBEnvelopeKeyResolver) VerifySingleVSSShare2Of3(share string, commitments VSSCommitments) (bool, error) {
	expectedC0, err := ComputeMasterKeyCommitmentC0(r.masterKey)
	if err != nil {
		return false, err
	}
	if !strings.EqualFold(strings.TrimSpace(commitments.C0), expectedC0) {
		return false, nil
	}
	return VerifyVSSShare2Of3(share, commitments)
}

// VerifyShamirShares2Of3 vérifie si deux parts (V2 vérifiable ou V1 rétrocompatible) reconstruisent exactement la Master Key active.
func (r *DBEnvelopeKeyResolver) VerifyShamirShares2Of3(shareA, shareB string) (bool, error) {
	rebuilt, err := CombineMasterKey2Of3(shareA, shareB)
	if err != nil {
		return false, err
	}
	sumA := sha256.Sum256(rebuilt)
	sumB := sha256.Sum256(r.masterKey)
	return sumA == sumB, nil
}

func (r *DBEnvelopeKeyResolver) GetActiveDEK(ctx context.Context, tenantID string) (uint32, []byte, error) {
	orgID, err := uuid.Parse(tenantID)
	if err != nil || r.pool == nil {
		return r.fallback.GetActiveDEK(ctx, tenantID)
	}

	r.mu.RLock()
	if c, ok := r.activeCache[tenantID]; ok {
		r.mu.RUnlock()
		return c.version, c.dek, nil
	}
	r.mu.RUnlock()

	var (
		ver        int
		wrappedDEK string
	)
	err = r.pool.QueryRow(ctx, `
		SELECT key_version, wrapped_dek
		FROM tenant_encryption_keys
		WHERE organization_id = $1 AND is_active = TRUE
		ORDER BY key_version DESC
		LIMIT 1
	`, orgID).Scan(&ver, &wrappedDEK)
	if errors.Is(err, pgx.ErrNoRows) {
		return r.createInitialDEK(ctx, orgID, tenantID)
	}
	if err != nil {
		return 0, nil, fmt.Errorf("lecture DEK active tenant %s: %w", tenantID, err)
	}

	dek, err := UnwrapDEK(r.masterKey, wrappedDEK)
	if err != nil {
		return 0, nil, fmt.Errorf("déchiffrement DEK v%d tenant %s: %w", ver, tenantID, err)
	}
	r.putCache(tenantID, uint32(ver), dek, true)
	return uint32(ver), dek, nil
}

func (r *DBEnvelopeKeyResolver) createInitialDEK(ctx context.Context, orgID uuid.UUID, tenantID string) (uint32, []byte, error) {
	dek, err := GenerateMasterKey()
	if err != nil {
		return 0, nil, err
	}
	wrapped, err := WrapDEK(r.masterKey, dek)
	if err != nil {
		return 0, nil, err
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO tenant_encryption_keys (organization_id, key_version, wrapped_dek, is_active)
		VALUES ($1, 1, $2, TRUE)
		ON CONFLICT (organization_id, key_version) DO NOTHING
	`, orgID, wrapped)
	if err != nil {
		return 0, nil, err
	}
	// Relire pour gérer les conditions de concurrence
	var wrappedActual string
	if err := r.pool.QueryRow(ctx, `
		SELECT wrapped_dek FROM tenant_encryption_keys WHERE organization_id = $1 AND key_version = 1
	`, orgID).Scan(&wrappedActual); err != nil {
		return 0, nil, err
	}
	actualDEK, err := UnwrapDEK(r.masterKey, wrappedActual)
	if err != nil {
		return 0, nil, err
	}
	r.putCache(tenantID, 1, actualDEK, true)
	return 1, actualDEK, nil
}

func (r *DBEnvelopeKeyResolver) GetDEKByVersion(ctx context.Context, tenantID string, keyVersion uint32) ([]byte, error) {
	orgID, err := uuid.Parse(tenantID)
	if err != nil || r.pool == nil {
		return r.fallback.GetDEKByVersion(ctx, tenantID, keyVersion)
	}

	cacheKey := fmt.Sprintf("%s:%d", tenantID, keyVersion)
	r.mu.RLock()
	if dek, ok := r.verCache[cacheKey]; ok {
		r.mu.RUnlock()
		return dek, nil
	}
	r.mu.RUnlock()

	var wrappedDEK string
	err = r.pool.QueryRow(ctx, `
		SELECT wrapped_dek
		FROM tenant_encryption_keys
		WHERE organization_id = $1 AND key_version = $2
	`, orgID, int(keyVersion)).Scan(&wrappedDEK)
	if err != nil {
		return nil, fmt.Errorf("DEK v%d introuvable pour tenant %s: %w", keyVersion, tenantID, err)
	}
	dek, err := UnwrapDEK(r.masterKey, wrappedDEK)
	if err != nil {
		return nil, err
	}
	r.putCache(tenantID, keyVersion, dek, false)
	return dek, nil
}

// RotateTenantKey génère une nouvelle DEK (version N+1), la marque active et conserve les anciennes versions pour lecture historique.
func (r *DBEnvelopeKeyResolver) RotateTenantKey(ctx context.Context, orgID uuid.UUID, createdBy *uuid.UUID) (int, error) {
	if r.pool == nil {
		return 0, errors.New("base de données non disponible pour la rotation de clé")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var maxVer int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(key_version), 0) FROM tenant_encryption_keys WHERE organization_id = $1`, orgID).Scan(&maxVer); err != nil {
		return 0, err
	}
	nextVer := maxVer + 1
	dek, err := GenerateMasterKey()
	if err != nil {
		return 0, err
	}
	wrapped, err := WrapDEK(r.masterKey, dek)
	if err != nil {
		return 0, err
	}

	if _, err := tx.Exec(ctx, `UPDATE tenant_encryption_keys SET is_active = FALSE WHERE organization_id = $1`, orgID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO tenant_encryption_keys (organization_id, key_version, wrapped_dek, is_active, created_by)
		VALUES ($1, $2, $3, TRUE, $4)
	`, orgID, nextVer, wrapped, createdBy); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}

	r.putCache(orgID.String(), uint32(nextVer), dek, true)
	return nextVer, nil
}

func (r *DBEnvelopeKeyResolver) putCache(tenantID string, ver uint32, dek []byte, isActive bool) {
	cp := make([]byte, len(dek))
	copy(cp, dek)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.verCache[fmt.Sprintf("%s:%d", tenantID, ver)] = cp
	if isActive {
		r.activeCache[tenantID] = cachedDEK{version: ver, dek: cp}
	}
}
