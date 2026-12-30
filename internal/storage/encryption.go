package storage

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// MagicHeader identifie un blob CAS chiffré en AES-256-GCM (format version 1).
var MagicHeader = [6]byte{'S', 'N', 'D', 'C', '0', '1'}

// KeyResolver fournit la clé de données (DEK) active ou historique pour un tenant donné.
type KeyResolver interface {
	GetActiveDEK(ctx context.Context, tenantID string) (keyVersion uint32, dek []byte, err error)
	GetDEKByVersion(ctx context.Context, tenantID string, keyVersion uint32) (dek []byte, err error)
}

// ParseMasterKey décode une clé maîtresse de 32 octets (64 caractères hex, base64, ou dérivée SHA-256).
func ParseMasterKey(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errors.New("STORAGE_MASTER_KEY vide")
	}
	if len(s) == 64 {
		if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	sum := sha256.Sum256([]byte("sanad-storage-master-v1:" + s))
	return sum[:], nil
}

// GenerateMasterKey génère une clé maîtresse aléatoire de 256 bits (32 octets).
func GenerateMasterKey() ([]byte, error) {
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	return k, nil
}

// WrapDEK chiffre une DEK (32 octets) avec la Master Key (KEK) en AES-256-GCM (retour base64).
func WrapDEK(masterKey, dek []byte) (string, error) {
	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, dek, []byte("sanad-dek-wrap-v1"))
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// UnwrapDEK déchiffre une DEK stockée en base64 avec la Master Key (KEK).
func UnwrapDEK(masterKey []byte, wrappedB64 string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(wrappedB64))
	if err != nil {
		return nil, fmt.Errorf("décodage base64 DEK invalide: %w", err)
	}
	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize()+gcm.Overhead() {
		return nil, errors.New("enveloppe DEK tronquée")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ct, []byte("sanad-dek-wrap-v1"))
}

// StaticKeyResolver dérive de manière déterministe une DEK 256 bits par (tenantID, keyVersion) à partir d'une Master Key.
// Utile en mode autonome, tests unitaires, ou secours sans table SQL.
type StaticKeyResolver struct {
	masterKey []byte
}

func NewStaticKeyResolver(masterKey []byte) (*StaticKeyResolver, error) {
	if len(masterKey) != 32 {
		return nil, errors.New("la clé maîtresse doit faire exactement 32 octets (AES-256)")
	}
	cp := make([]byte, 32)
	copy(cp, masterKey)
	return &StaticKeyResolver{masterKey: cp}, nil
}

func (r *StaticKeyResolver) derive(tenantID string, version uint32) []byte {
	h := sha256.New()
	h.Write(r.masterKey)
	h.Write([]byte("|tenant:"))
	h.Write([]byte(strings.TrimSpace(tenantID)))
	var vb [4]byte
	binary.BigEndian.PutUint32(vb[:], version)
	h.Write(vb[:])
	return h.Sum(nil)
}

func (r *StaticKeyResolver) GetActiveDEK(_ context.Context, tenantID string) (uint32, []byte, error) {
	return 1, r.derive(tenantID, 1), nil
}

func (r *StaticKeyResolver) GetDEKByVersion(_ context.Context, tenantID string, keyVersion uint32) ([]byte, error) {
	return r.derive(tenantID, keyVersion), nil
}

// EncryptedCASStorage enveloppe LocalCASStorage pour chiffrer au repos en AES-256-GCM
// tout en préservant les empreintes SHA-256 ALCOA+, le cloisonnement CAS par tenant et la rétrocompatibilité des anciens fichiers.
type EncryptedCASStorage struct {
	inner    *LocalCASStorage
	resolver KeyResolver
}

func NewEncryptedCASStorage(inner *LocalCASStorage, resolver KeyResolver) *EncryptedCASStorage {
	return &EncryptedCASStorage{inner: inner, resolver: resolver}
}

func sanitizeTenantKey(tenantID string) string {
	return strings.Map(func(c rune) rune {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			return c
		}
		return -1
	}, strings.TrimSpace(tenantID))
}

func (e *EncryptedCASStorage) Save(ctx context.Context, r io.Reader) (string, int64, string, error) {
	return e.saveEncrypted(ctx, e.inner.baseDir, "", r)
}

func (e *EncryptedCASStorage) SaveForTenant(ctx context.Context, tenantID string, r io.Reader) (string, int64, string, error) {
	cleanID := sanitizeTenantKey(tenantID)
	if cleanID == "" {
		return "", 0, "", fmt.Errorf("identifiant tenant invalide pour le cloisonnement CAS")
	}
	tenantRoot := filepath.Join(e.inner.baseDir, "tenants", cleanID)
	if err := os.MkdirAll(tenantRoot, 0750); err != nil {
		return "", 0, "", fmt.Errorf("création du répertoire tenant CAS échouée: %w", err)
	}
	return e.saveEncrypted(ctx, tenantRoot, cleanID, r)
}

func encryptPayload(plaintext []byte, tenantID string, keyVersion uint32, dek []byte) ([]byte, error) {
	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	tidBytes := []byte(tenantID)
	if len(tidBytes) > 65535 {
		return nil, errors.New("tenantID trop long")
	}
	header := make([]byte, 6+4+2+len(tidBytes))
	copy(header[0:6], MagicHeader[:])
	binary.BigEndian.PutUint32(header[6:10], keyVersion)
	binary.BigEndian.PutUint16(header[10:12], uint16(len(tidBytes)))
	copy(header[12:], tidBytes)

	ciphertext := gcm.Seal(nil, nonce, plaintext, header)

	out := make([]byte, 0, len(header)+len(nonce)+len(ciphertext))
	out = append(out, header...)
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out, nil
}

func (e *EncryptedCASStorage) saveEncrypted(ctx context.Context, rootDir, tenantID string, r io.Reader) (string, int64, string, error) {
	plaintext, err := io.ReadAll(r)
	if err != nil {
		return "", 0, "", fmt.Errorf("lecture flux entrant échouée: %w", err)
	}
	sum := sha256.Sum256(plaintext)
	hash := hex.EncodeToString(sum[:])
	plainSize := int64(len(plaintext))

	dir := filepath.Join(rootDir, hash[:2], hash[2:4])
	if err := os.MkdirAll(dir, 0750); err != nil {
		return "", 0, "", fmt.Errorf("création des répertoires de stockage échouée: %w", err)
	}
	finalPath := filepath.Join(dir, hash)

	// Déduplication intra-tenant : si le blob existe déjà sur disque, on préserve le fichier existant
	if _, err := os.Stat(finalPath); err == nil {
		return hash, plainSize, finalPath, nil
	}

	keyVersion, dek, err := e.resolver.GetActiveDEK(ctx, tenantID)
	if err != nil {
		return "", 0, "", fmt.Errorf("résolution DEK active échouée: %w", err)
	}
	encrypted, err := encryptPayload(plaintext, tenantID, keyVersion, dek)
	if err != nil {
		return "", 0, "", fmt.Errorf("chiffrement AES-256-GCM échoué: %w", err)
	}

	tmpFile, err := os.CreateTemp(dir, "enc_*.tmp")
	if err != nil {
		return "", 0, "", fmt.Errorf("création fichier temporaire chiffré échouée: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	if _, err := tmpFile.Write(encrypted); err != nil {
		return "", 0, "", fmt.Errorf("écriture blob chiffré échouée: %w", err)
	}
	_ = tmpFile.Close()

	if err := os.Rename(tmpPath, finalPath); err != nil {
		return "", 0, "", fmt.Errorf("déplacement atomique blob chiffré échoué: %w", err)
	}
	_ = os.Chmod(finalPath, 0440)
	return hash, plainSize, finalPath, nil
}

// Open déchiffre à la volée tout blob muni de l'en-tête SNDC01, et reste 100% rétrocompatible avec les anciens blobs en clair.
func (e *EncryptedCASStorage) Open(ctx context.Context, storagePath string) (io.ReadCloser, error) {
	safePath, err := e.inner.resolveSafePath(storagePath)
	if err != nil {
		return nil, fmt.Errorf("accès refusé hors du coffre CAS: %w", err)
	}
	raw, err := os.ReadFile(safePath)
	if err != nil {
		return nil, fmt.Errorf("ouverture du document échouée: %w", err)
	}
	if len(raw) < 6 || !bytes.Equal(raw[:6], MagicHeader[:]) {
		// Ancien fichier déposé avant l'activation du chiffrement : lecture transparente
		return io.NopCloser(bytes.NewReader(raw)), nil
	}
	if len(raw) < 12 {
		return nil, errors.New("en-tête chiffré SNDC01 corrompu")
	}
	keyVersion := binary.BigEndian.Uint32(raw[6:10])
	tidLen := int(binary.BigEndian.Uint16(raw[10:12]))
	headerEnd := 12 + tidLen
	if len(raw) < headerEnd+12+16 {
		return nil, errors.New("blob chiffré SNDC01 tronqué")
	}
	header := raw[:headerEnd]
	tenantID := string(raw[12:headerEnd])
	nonce := raw[headerEnd : headerEnd+12]
	ciphertext := raw[headerEnd+12:]

	dek, err := e.resolver.GetDEKByVersion(ctx, tenantID, keyVersion)
	if err != nil {
		return nil, fmt.Errorf("résolution DEK v%d échouée: %w", keyVersion, err)
	}
	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, header)
	if err != nil {
		return nil, fmt.Errorf("intégrité ou déchiffrement AES-256-GCM échoué: %w", err)
	}
	return io.NopCloser(bytes.NewReader(plaintext)), nil
}

func (e *EncryptedCASStorage) Stat(ctx context.Context, storagePath string) (int64, bool, error) {
	return e.inner.Stat(ctx, storagePath)
}

func (e *EncryptedCASStorage) Delete(ctx context.Context, storagePath string) error {
	return e.inner.Delete(ctx, storagePath)
}

// DiskEncryptionStats résume l'état du chiffrement sur disque pour un périmètre donné.
type DiskEncryptionStats struct {
	TotalFiles     int `json:"total_files"`
	EncryptedFiles int `json:"encrypted_files"`
	PlaintextFiles int `json:"plaintext_files"`
	NewlyEncrypted int `json:"newly_encrypted,omitempty"`
	FailedFiles    int `json:"failed_files,omitempty"`
}

func isEncryptedFile(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	var magic [6]byte
	n, err := io.ReadFull(f, magic[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, err
	}
	return n == 6 && bytes.Equal(magic[:], MagicHeader[:]), nil
}

func (e *EncryptedCASStorage) targetRoot(tenantID string) string {
	cleanID := sanitizeTenantKey(tenantID)
	if cleanID == "" {
		return e.inner.baseDir
	}
	return filepath.Join(e.inner.baseDir, "tenants", cleanID)
}

// InspectDiskStats compte les fichiers chiffrés vs en clair pour un tenant (ou globalement si tenantID == "").
func (e *EncryptedCASStorage) InspectDiskStats(tenantID string) (DiskEncryptionStats, error) {
	var stats DiskEncryptionStats
	root := e.targetRoot(tenantID)
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return stats, nil
	}
	err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil || info == nil || info.IsDir() {
			return nil
		}
		if strings.HasSuffix(info.Name(), ".tmp") {
			return nil
		}
		stats.TotalFiles++
		enc, err := isEncryptedFile(path)
		if err != nil {
			stats.FailedFiles++
			return nil
		}
		if enc {
			stats.EncryptedFiles++
		} else {
			stats.PlaintextFiles++
		}
		return nil
	})
	return stats, err
}

// EncryptExistingPlaintextFiles chiffre rétroactivement à chaud les anciens fichiers CAS en clair d'un tenant.
func (e *EncryptedCASStorage) EncryptExistingPlaintextFiles(ctx context.Context, tenantID string) (DiskEncryptionStats, error) {
	var stats DiskEncryptionStats
	cleanID := sanitizeTenantKey(tenantID)
	root := e.targetRoot(cleanID)
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return stats, nil
	}
	keyVersion, dek, err := e.resolver.GetActiveDEK(ctx, cleanID)
	if err != nil {
		return stats, fmt.Errorf("résolution DEK active échouée: %w", err)
	}

	walkErr := filepath.Walk(root, func(path string, info os.FileInfo, wErr error) error {
		if wErr != nil || info == nil || info.IsDir() || strings.HasSuffix(info.Name(), ".tmp") {
			return nil
		}
		stats.TotalFiles++
		enc, err := isEncryptedFile(path)
		if err != nil {
			stats.FailedFiles++
			return nil
		}
		if enc {
			stats.EncryptedFiles++
			return nil
		}

		plaintext, err := os.ReadFile(path)
		if err != nil {
			stats.FailedFiles++
			return nil
		}
		encrypted, err := encryptPayload(plaintext, cleanID, keyVersion, dek)
		if err != nil {
			stats.FailedFiles++
			return nil
		}

		tmpFile, err := os.CreateTemp(filepath.Dir(path), "migrate_*.tmp")
		if err != nil {
			stats.FailedFiles++
			return nil
		}
		tmpPath := tmpFile.Name()
		if _, err := tmpFile.Write(encrypted); err != nil {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
			stats.FailedFiles++
			return nil
		}
		_ = tmpFile.Close()

		// Sous Windows, un fichier en lecture seule (0440) doit être rendu modifiable avant remplacement
		_ = os.Chmod(path, 0640)
		if err := os.Rename(tmpPath, path); err != nil {
			_ = os.Remove(tmpPath)
			stats.FailedFiles++
			return nil
		}
		_ = os.Chmod(path, 0440)
		stats.NewlyEncrypted++
		stats.EncryptedFiles++
		return nil
	})
	return stats, walkErr
}
