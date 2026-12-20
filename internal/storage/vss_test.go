package storage

import (
	"bytes"
	"strings"
	"testing"
)

func TestVSSSplitVerifyAndCombine2Of3(t *testing.T) {
	// Clé de test incluant des octets extrêmes (0x00 au début et 0xFF à la fin)
	secret := make([]byte, 32)
	secret[0] = 0x00
	secret[1] = 0x00
	for i := 2; i < 31; i++ {
		secret[i] = byte(i * 7)
	}
	secret[31] = 0xFF

	bundle, err := SplitMasterKeyVSS2Of3(secret)
	if err != nil {
		t.Fatalf("SplitMasterKeyVSS2Of3 failed: %v", err)
	}
	if len(bundle.Shares) != 3 {
		t.Fatalf("expected 3 shares, got %d", len(bundle.Shares))
	}
	if bundle.Commitments.Curve != "P-384" || bundle.Commitments.C0 == "" || bundle.Commitments.C1 == "" {
		t.Fatalf("invalid commitments: %+v", bundle.Commitments)
	}

	// 1. Vérification individuelle autonome de chacune des 3 parts (sans révéler le secret)
	for i, sh := range bundle.Shares {
		if !strings.HasPrefix(sh, vssSharePrefix) {
			t.Fatalf("share %d missing V2 prefix: %s", i+1, sh)
		}
		ok, err := VerifyVSSShare2Of3(sh, bundle.Commitments)
		if err != nil || !ok {
			t.Fatalf("VerifyVSSShare2Of3 failed for share %d: ok=%v err=%v", i+1, ok, err)
		}
	}

	// 2. Détection d'une part altérée (1 caractère modifié)
	tampered := bundle.Shares[0][:len(bundle.Shares[0])-1]
	if strings.HasSuffix(bundle.Shares[0], "A") {
		tampered += "B"
	} else {
		tampered += "A"
	}
	if ok, err := VerifyVSSShare2Of3(tampered, bundle.Commitments); err == nil && ok {
		t.Fatal("expected tampered share to fail VSS verification")
	}

	// 3. Reconstruction 2-sur-3 pour toutes les paires (1+2, 1+3, 2+3)
	pairs := [][2]int{{0, 1}, {0, 2}, {1, 2}}
	for _, p := range pairs {
		rebuilt, err := CombineMasterKey2Of3(bundle.Shares[p[0]], bundle.Shares[p[1]])
		if err != nil {
			t.Fatalf("CombineMasterKey2Of3(%d,%d) failed: %v", p[0]+1, p[1]+1, err)
		}
		if !bytes.Equal(rebuilt, secret) {
			t.Fatalf("CombineMasterKey2Of3(%d,%d) mismatch: got %x want %x", p[0]+1, p[1]+1, rebuilt, secret)
		}
	}

	// 4. Vérification que ComputeMasterKeyCommitmentC0 correspond exactement à bundle.Commitments.C0
	c0, err := ComputeMasterKeyCommitmentC0(secret)
	if err != nil || c0 != bundle.Commitments.C0 {
		t.Fatalf("ComputeMasterKeyCommitmentC0 mismatch: got %s want %s (err=%v)", c0, bundle.Commitments.C0, err)
	}
}
