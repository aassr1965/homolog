package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// LocalCASStorage implements Content-Addressable Storage on local filesystem with SHA-256 deduplication
type LocalCASStorage struct {
	baseDir string
}

// NewLocalCASStorage creates a new storage instance ensuring root directories exist
func NewLocalCASStorage(baseDir string) (*LocalCASStorage, error) {
	if err := os.MkdirAll(baseDir, 0750); err != nil {
		return nil, fmt.Errorf("impossible de créer le répertoire racine de stockage: %w", err)
	}
	return &LocalCASStorage{baseDir: baseDir}, nil
}

// Save streams content to a temporary file, calculates SHA-256, and moves to content-addressed path
func (s *LocalCASStorage) Save(ctx context.Context, r io.Reader) (string, int64, string, error) {
	return s.saveAtRoot(ctx, s.baseDir, r)
}

// SaveForTenant isole physiquement les blobs CAS par tenant : baseDir/tenants/<tenantID>/ab/cd/<sha256>.
func (s *LocalCASStorage) SaveForTenant(ctx context.Context, tenantID string, r io.Reader) (string, int64, string, error) {
	cleanID := strings.Map(func(c rune) rune {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			return c
		}
		return -1
	}, strings.TrimSpace(tenantID))
	if cleanID == "" {
		return "", 0, "", fmt.Errorf("identifiant tenant invalide pour le cloisonnement CAS")
	}
	tenantRoot := filepath.Join(s.baseDir, "tenants", cleanID)
	if err := os.MkdirAll(tenantRoot, 0750); err != nil {
		return "", 0, "", fmt.Errorf("création du répertoire tenant CAS échouée: %w", err)
	}
	return s.saveAtRoot(ctx, tenantRoot, r)
}

func (s *LocalCASStorage) saveAtRoot(_ context.Context, rootDir string, r io.Reader) (string, int64, string, error) {
	// Création d'un fichier temporaire dans le répertoire cible pour garantir un rename atomique
	tempFile, err := os.CreateTemp(rootDir, "upload_*.tmp")
	if err != nil {
		return "", 0, "", fmt.Errorf("création du fichier temporaire échouée: %w", err)
	}
	tempPath := tempFile.Name()
	defer func() {
		_ = tempFile.Close()
		_ = os.Remove(tempPath) // Nettoyé si non renommé
	}()

	hasher := sha256.New()
	tee := io.TeeReader(r, hasher)

	size, err := io.Copy(tempFile, tee)
	if err != nil {
		return "", 0, "", fmt.Errorf("erreur lors de l'écriture du flux: %w", err)
	}

	hash := hex.EncodeToString(hasher.Sum(nil))

	// Arborescence découpée par préfixe : rootDir/ab/cd/abcdef...
	dir := filepath.Join(rootDir, hash[:2], hash[2:4])
	if err := os.MkdirAll(dir, 0750); err != nil {
		return "", 0, "", fmt.Errorf("création des répertoires de stockage échouée: %w", err)
	}

	finalPath := filepath.Join(dir, hash)

	// Déduplication intra-tenant uniquement : si le fichier existe déjà avec ce hash exact, on ne fait que supprimer le tmp
	if _, err := os.Stat(finalPath); err == nil {
		return hash, size, finalPath, nil
	}

	// Déplacement atomique
	_ = tempFile.Close()
	if err := os.Rename(tempPath, finalPath); err != nil {
		return "", 0, "", fmt.Errorf("déplacement du fichier vers le stockage final échoué: %w", err)
	}

	// Rendre le fichier en lecture seule pour empêcher toute altération
	_ = os.Chmod(finalPath, 0440)

	return hash, size, finalPath, nil
}

// resolveSafePath vérifie que storagePath reste strictement confiné dans s.baseDir (anti Path Traversal de second ordre)
func (s *LocalCASStorage) resolveSafePath(storagePath string) (string, error) {
	if strings.TrimSpace(storagePath) == "" {
		return "", fmt.Errorf("chemin de stockage vide")
	}
	absBase, err := filepath.Abs(s.baseDir)
	if err != nil {
		return "", fmt.Errorf("baseDir invalide: %w", err)
	}
	absTarget, err := filepath.Abs(storagePath)
	if err != nil {
		return "", fmt.Errorf("chemin cible invalide: %w", err)
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("accès refusé : chemin hors du coffre-fort CAS")
	}
	return absTarget, nil
}

// Open opens the file from storage
func (s *LocalCASStorage) Open(ctx context.Context, storagePath string) (io.ReadCloser, error) {
	safePath, err := s.resolveSafePath(storagePath)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(safePath)
	if err != nil {
		return nil, fmt.Errorf("ouverture du document échouée: %w", err)
	}
	return file, nil
}

// Stat returns metadata about the file
func (s *LocalCASStorage) Stat(ctx context.Context, storagePath string) (int64, bool, error) {
	safePath, err := s.resolveSafePath(storagePath)
	if err != nil {
		return 0, false, err
	}
	fi, err := os.Stat(safePath)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return fi.Size(), true, nil
}

// Delete removes a file (utilisé uniquement pour nettoyages spécifiques)
func (s *LocalCASStorage) Delete(ctx context.Context, storagePath string) error {
	safePath, err := s.resolveSafePath(storagePath)
	if err != nil {
		return err
	}
	return os.Remove(safePath)
}
