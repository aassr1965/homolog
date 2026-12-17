package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalCASStorage_SaveAndDeduplicate(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "cas_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	cas, err := NewLocalCASStorage(tempDir)
	if err != nil {
		t.Fatalf("NewLocalCASStorage failed: %v", err)
	}

	content := []byte("ANPP_PARACETAMOL_500MG_CERTIFICAT_BPF_CONFORME_2026")
	expectedHashBytes := sha256.Sum256(content)
	expectedHash := hex.EncodeToString(expectedHashBytes[:])

	ctx := context.Background()

	// Premier enregistrement
	hash1, size1, path1, err := cas.Save(ctx, bytes.NewReader(content))
	if err != nil {
		t.Fatalf("First Save failed: %v", err)
	}

	if hash1 != expectedHash {
		t.Errorf("Expected hash %s, got %s", expectedHash, hash1)
	}
	if size1 != int64(len(content)) {
		t.Errorf("Expected size %d, got %d", len(content), size1)
	}

	// Vérification de lecture
	rc, err := cas.Open(ctx, path1)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer rc.Close()

	readBytes, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(readBytes, content) {
		t.Errorf("Read content does not match original")
	}

	// Deuxième enregistrement du même contenu (Test de DÉDUPLICATION)
	hash2, size2, path2, err := cas.Save(ctx, bytes.NewReader(content))
	if err != nil {
		t.Fatalf("Second Save failed: %v", err)
	}

	if hash2 != hash1 || path2 != path1 || size2 != size1 {
		t.Errorf("Deduplication failed: got different hash or path for identical content")
	}
}

func TestLocalCASStorage_TenantIsolation(t *testing.T) {
	tempDir := t.TempDir()
	cas, err := NewLocalCASStorage(tempDir)
	if err != nil {
		t.Fatalf("NewLocalCASStorage failed: %v", err)
	}

	ctx := context.Background()
	content := []byte("Identical pharmaceutical document across two competing labs")

	hA, _, pA, err := cas.SaveForTenant(ctx, "org-alpha-111", bytes.NewReader(content))
	if err != nil {
		t.Fatalf("SaveForTenant org-alpha failed: %v", err)
	}
	hB, _, pB, err := cas.SaveForTenant(ctx, "org-beta-222", bytes.NewReader(content))
	if err != nil {
		t.Fatalf("SaveForTenant org-beta failed: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(pA, 0660)
		_ = os.Chmod(pB, 0660)
	})

	if hA != hB {
		t.Errorf("Expected identical SHA-256 hashes, got %s vs %s", hA, hB)
	}
	if pA == pB {
		t.Fatalf("ISOLATION FAILURE: identical storage path %s across two tenants", pA)
	}
	if !bytes.Contains([]byte(pA), []byte("org-alpha-111")) || !bytes.Contains([]byte(pB), []byte("org-beta-222")) {
		t.Errorf("Expected tenant-scoped paths, got %s and %s", pA, pB)
	}
}

func TestLocalCASStorage_RejectsPathTraversal(t *testing.T) {
	tempDir := t.TempDir()
	cas, err := NewLocalCASStorage(tempDir)
	if err != nil {
		t.Fatalf("NewLocalCASStorage failed: %v", err)
	}
	ctx := context.Background()
	outside := filepath.Join(filepath.Dir(tempDir), "outside-secret.env")
	if _, err := cas.Open(ctx, outside); err == nil {
		t.Fatalf("Open(%q) aurait dû rejeter un chemin hors baseDir", outside)
	}
	if _, _, err := cas.Stat(ctx, outside); err == nil {
		t.Fatalf("Stat(%q) aurait dû rejeter un chemin hors baseDir", outside)
	}
	if err := cas.Delete(ctx, outside); err == nil {
		t.Fatalf("Delete(%q) aurait dû rejeter un chemin hors baseDir", outside)
	}
}
