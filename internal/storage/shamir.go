package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const shamirSharePrefix = "SANAD-KEY-V1-"

// gfAdd additionne/soustrait dans GF(256) (XOR).
func gfAdd(a, b byte) byte {
	return a ^ b
}

// gfMul multiplie deux octets dans GF(256) avec le polynôme irréductible AES (x^8 + x^4 + x^3 + x + 1 = 0x11b).
func gfMul(a, b byte) byte {
	var p byte
	for i := 0; i < 8; i++ {
		if b&1 != 0 {
			p ^= a
		}
		hiBit := a & 0x80
		a <<= 1
		if hiBit != 0 {
			a ^= 0x1b
		}
		b >>= 1
	}
	return p
}

// gfInv calcule l'inverse multiplicatif dans GF(256) via a^254 (petit théorème de Fermat).
func gfInv(a byte) byte {
	if a == 0 {
		return 0
	}
	res := byte(1)
	base := a
	exp := 254
	for exp > 0 {
		if exp&1 != 0 {
			res = gfMul(res, base)
		}
		base = gfMul(base, base)
		exp >>= 1
	}
	return res
}

// SplitMasterKey2Of3 scinde une clé maîtresse (ex. 32 octets AES-256) en 3 parts Shamir
// selon le schéma à seuil 2-sur-3 (n'importe quelles 2 parts reconstruisent la clé ; 1 part seule ne révèle rien).
func SplitMasterKey2Of3(secret []byte) ([]string, error) {
	if len(secret) == 0 {
		return nil, errors.New("clé secrète vide")
	}
	coeffs := make([]byte, len(secret))
	if _, err := rand.Read(coeffs); err != nil {
		return nil, fmt.Errorf("génération aléatoire Shamir échouée: %w", err)
	}

	shares := make([]string, 3)
	for x := byte(1); x <= 3; x++ {
		buf := make([]byte, len(secret))
		for i := range secret {
			// Polynôme de degré 1 : f(x) = secret[i] + coeffs[i] * x dans GF(256)
			buf[i] = gfAdd(secret[i], gfMul(coeffs[i], x))
		}
		shares[x-1] = fmt.Sprintf("%s%d-%s", shamirSharePrefix, x, strings.ToUpper(hex.EncodeToString(buf)))
	}
	return shares, nil
}

func parseShamirShare(raw string) (byte, []byte, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, shamirSharePrefix) {
		return 0, nil, errors.New("format de part Shamir invalide (préfixe SANAD-KEY-V1- attendu)")
	}
	rest := strings.TrimPrefix(s, shamirSharePrefix)
	idxStr, hexData, ok := strings.Cut(rest, "-")
	if !ok {
		return 0, nil, errors.New("format de part Shamir invalide")
	}
	idx, err := strconv.Atoi(idxStr)
	if err != nil || idx < 1 || idx > 255 {
		return 0, nil, errors.New("index de part Shamir invalide")
	}
	data, err := hex.DecodeString(strings.TrimSpace(hexData))
	if err != nil || len(data) == 0 {
		return 0, nil, errors.New("charge hexadécimale de part Shamir invalide")
	}
	return byte(idx), data, nil
}

// CombineMasterKey2Of3 reconstruit la clé maîtresse exacte à partir de 2 parts distinctes (V2 Feldman VSS ou V1 GF(256) rétrocompatible).
func CombineMasterKey2Of3(shareA, shareB string) ([]byte, error) {
	if strings.HasPrefix(strings.TrimSpace(shareA), vssSharePrefix) || strings.HasPrefix(strings.TrimSpace(shareB), vssSharePrefix) {
		return CombineMasterKeyVSS2Of3(shareA, shareB)
	}
	x1, y1, err := parseShamirShare(shareA)
	if err != nil {
		return nil, fmt.Errorf("part 1 invalide: %w", err)
	}
	x2, y2, err := parseShamirShare(shareB)
	if err != nil {
		return nil, fmt.Errorf("part 2 invalide: %w", err)
	}
	if x1 == x2 {
		return nil, errors.New("les deux parts doivent être distinctes (ex. Part 1 et Part 2)")
	}
	if len(y1) != len(y2) {
		return nil, errors.New("longueurs de parts incompatibles")
	}

	// Interpolation de Lagrange en x=0 sur GF(256) :
	// L1(0) = x2 / (x1 + x2), L2(0) = x1 / (x1 + x2)
	denomInv := gfInv(gfAdd(x1, x2))
	l1 := gfMul(x2, denomInv)
	l2 := gfMul(x1, denomInv)

	secret := make([]byte, len(y1))
	for i := range y1 {
		secret[i] = gfAdd(gfMul(y1[i], l1), gfMul(y2[i], l2))
	}
	return secret, nil
}
