package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"strings"
	"testing"
)

func TestShamirSplitAndCombine2Of3(t *testing.T) {
	masterKey, err := GenerateMasterKey()
	if err != nil {
		t.Fatalf("GenerateMasterKey: %v", err)
	}
	shares, err := SplitMasterKey2Of3(masterKey)
	if err != nil {
		t.Fatalf("SplitMasterKey2Of3: %v", err)
	}
	if len(shares) != 3 {
		t.Fatalf("attendu 3 parts, obtenu %d", len(shares))
	}

	// Toutes les paires (1+2, 1+3, 2+3) doivent reconstruire exactement la même clé
	pairs := [][2]int{{0, 1}, {0, 2}, {1, 2}, {2, 0}}
	for _, p := range pairs {
		rebuilt, err := CombineMasterKey2Of3(shares[p[0]], shares[p[1]])
		if err != nil {
			t.Fatalf("Combine (%d,%d): %v", p[0], p[1], err)
		}
		if !bytes.Equal(rebuilt, masterKey) {
			t.Fatalf("clé reconstruite différente pour paire (%d,%d)", p[0], p[1])
		}
	}

	// Deux fois la même part doit échouer
	if _, err := CombineMasterKey2Of3(shares[0], shares[0]); err == nil {
		t.Fatal("attendu erreur pour deux parts identiques")
	}
}

func TestEncryptedCASStorageRoundTripAndBackwardCompat(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()
	local, err := NewLocalCASStorage(baseDir)
	if err != nil {
		t.Fatalf("NewLocalCASStorage: %v", err)
	}
	masterKey, _ := GenerateMasterKey()
	resolver, err := NewStaticKeyResolver(masterKey)
	if err != nil {
		t.Fatalf("NewStaticKeyResolver: %v", err)
	}
	enc := NewEncryptedCASStorage(local, resolver)

	// 1. Dépôt chiffré pour un tenant
	secretDoc := []byte("CONFIDENTIEL ANPP — Formule galénique Amoxicilline 500mg Zone IVb")
	expectedHashArr := sha256.Sum256(secretDoc)
	expectedHash := hex.EncodeToString(expectedHashArr[:])

	hash, size, path, err := enc.SaveForTenant(ctx, "tenant-alpha", bytes.NewReader(secretDoc))
	if err != nil {
		t.Fatalf("SaveForTenant: %v", err)
	}
	if hash != expectedHash || size != int64(len(secretDoc)) {
		t.Fatalf("hash/size inattendus: got (%s, %d), want (%s, %d)", hash, size, expectedHash, len(secretDoc))
	}

	// Le contenu sur disque doit être opaque (en-tête SNDC01 et texte clair absent)
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile disque: %v", err)
	}
	if !bytes.HasPrefix(onDisk, MagicHeader[:]) {
		t.Fatalf("en-tête SNDC01 absent sur disque")
	}
	if bytes.Contains(onDisk, []byte("Amoxicilline")) {
		t.Fatalf("texte clair détecté sur disque !")
	}

	// Open() doit déchiffrer exactement le document
	rc, err := enc.Open(ctx, path)
	if err != nil {
		t.Fatalf("Open chiffré: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(got, secretDoc) {
		t.Fatalf("contenu déchiffré différent: %q", string(got))
	}

	// Altération d'un seul octet sur disque -> échec authentification GCM
	_ = os.Chmod(path, 0640)
	tampered := append([]byte(nil), onDisk...)
	tampered[len(tampered)-1] ^= 0xFF
	_ = os.WriteFile(path, tampered, 0640)
	if _, err := enc.Open(ctx, path); err == nil {
		t.Fatal("attendu erreur GCM sur fichier altéré")
	}
	// Restaurer le fichier valide
	_ = os.WriteFile(path, onDisk, 0440)

	// 2. Rétrocompatibilité : un ancien fichier déposé en clair via LocalCASStorage reste lisible + migrable à chaud
	legacyDoc := []byte("Ancien document PDF déposé avant activation du chiffrement")
	_, _, legacyPath, err := local.SaveForTenant(ctx, "tenant-alpha", bytes.NewReader(legacyDoc))
	if err != nil {
		t.Fatalf("local.SaveForTenant: %v", err)
	}
	rcLegacy, err := enc.Open(ctx, legacyPath)
	if err != nil {
		t.Fatalf("Open legacy plaintext: %v", err)
	}
	gotLegacy, _ := io.ReadAll(rcLegacy)
	_ = rcLegacy.Close()
	if !bytes.Equal(gotLegacy, legacyDoc) {
		t.Fatalf("lecture rétrocompatible échouée")
	}

	// Stats avant migration : 1 chiffré, 1 en clair
	stBefore, err := enc.InspectDiskStats("tenant-alpha")
	if err != nil {
		t.Fatalf("InspectDiskStats: %v", err)
	}
	if stBefore.TotalFiles != 2 || stBefore.EncryptedFiles != 1 || stBefore.PlaintextFiles != 1 {
		t.Fatalf("stats avant migration inattendues: %+v", stBefore)
	}

	// Migration rétroactive à chaud
	stMig, err := enc.EncryptExistingPlaintextFiles(ctx, "tenant-alpha")
	if err != nil {
		t.Fatalf("EncryptExistingPlaintextFiles: %v", err)
	}
	if stMig.NewlyEncrypted != 1 || stMig.EncryptedFiles != 2 || stMig.FailedFiles != 0 {
		t.Fatalf("stats migration inattendues: %+v", stMig)
	}

	// Vérifier que le fichier migré est opaque sur disque mais toujours lisible via Open()
	migratedDisk, _ := os.ReadFile(legacyPath)
	if !bytes.HasPrefix(migratedDisk, MagicHeader[:]) || strings.Contains(string(migratedDisk), "Ancien document") {
		t.Fatal("fichier migré non chiffré sur disque")
	}
	rcMigrated, err := enc.Open(ctx, legacyPath)
	if err != nil {
		t.Fatalf("Open après migration: %v", err)
	}
	gotMigrated, _ := io.ReadAll(rcMigrated)
	_ = rcMigrated.Close()
	if !bytes.Equal(gotMigrated, legacyDoc) {
		t.Fatal("contenu différent après migration rétroactive")
	}
}

func TestEncryptedCASStorage_Open_RejectsPathTraversal(t *testing.T) {
	baseDir := t.TempDir()
	local, err := NewLocalCASStorage(baseDir)
	if err != nil {
		t.Fatalf("NewLocalCASStorage: %v", err)
	}
	resolver, err := NewStaticKeyResolver(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("NewStaticKeyResolver: %v", err)
	}
	enc := NewEncryptedCASStorage(local, resolver)
	if _, err := enc.Open(context.Background(), "../../.env"); err == nil {
		t.Fatalf("SEC-02 : EncryptedCASStorage.Open aurait dû rejeter un chemin hors coffre CAS (../../.env)")
	}
}
