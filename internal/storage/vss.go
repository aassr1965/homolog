package storage

import (
	"crypto/elliptic"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

const vssSharePrefix = "SANAD-KEY-V2-"

// VSSCommitments contient les engagements publics de la Clé Fragmentée Vérifiable 2-sur-3 (Feldman VSS sur P-384).
// C0 = secret * G et C1 = a1 * G (points compressés encodés en hexadécimal).
// Ces engagements sont publics : ils ne révèlent rien sur la clé maîtresse mais permettent à chaque
// détenteur de vérifier individuellement sa propre part via l'équation : y_i * G == C0 + i * C1.
type VSSCommitments struct {
	Curve string `json:"curve"`
	C0    string `json:"c0"`
	C1    string `json:"c1"`
}

// VSSSplitBundle regroupe les 3 parts individuelles vérifiables et leurs engagements publics associés.
type VSSSplitBundle struct {
	Shares      []string       `json:"shares"`
	Commitments VSSCommitments `json:"commitments"`
}

// SplitMasterKeyVSS2Of3 scinde une clé maîtresse AES-256 (32 octets) en 3 parts vérifiables (seuil 2-sur-3)
// selon le protocole Feldman VSS sur la courbe elliptique NIST P-384 (ordre q > 2^256).
func SplitMasterKeyVSS2Of3(secret []byte) (*VSSSplitBundle, error) {
	if len(secret) != 32 {
		return nil, fmt.Errorf("la clé maîtresse doit faire exactement 32 octets (reçu %d)", len(secret))
	}
	curve := elliptic.P384()
	q := curve.Params().N

	// s = entier non signé représentant la clé AES-256 (toujours < q sur P-384)
	s := new(big.Int).SetBytes(secret)

	// Coefficient aléatoire a1 dans [1, q-1]
	qMinusOne := new(big.Int).Sub(q, big.NewInt(1))
	a1, err := rand.Int(rand.Reader, qMinusOne)
	if err != nil {
		return nil, fmt.Errorf("génération aléatoire VSS échouée: %w", err)
	}
	a1.Add(a1, big.NewInt(1))

	// Engagements publics C0 = s*G et C1 = a1*G
	c0x, c0y := curve.ScalarBaseMult(s.Bytes())
	c1x, c1y := curve.ScalarBaseMult(a1.Bytes())

	c0Hex := strings.ToUpper(hex.EncodeToString(elliptic.MarshalCompressed(curve, c0x, c0y)))
	c1Hex := strings.ToUpper(hex.EncodeToString(elliptic.MarshalCompressed(curve, c1x, c1y)))

	// Génération des 3 parts y_i = (s + a1 * i) mod q pour i = 1, 2, 3
	scalarLen := (curve.Params().BitSize + 7) / 8 // 48 octets pour P-384
	shares := make([]string, 3)
	for i := int64(1); i <= 3; i++ {
		yi := new(big.Int).Mul(a1, big.NewInt(i))
		yi.Add(yi, s)
		yi.Mod(yi, q)

		buf := make([]byte, scalarLen)
		yi.FillBytes(buf)
		shares[i-1] = fmt.Sprintf("%s%d-%s", vssSharePrefix, i, strings.ToUpper(hex.EncodeToString(buf)))
	}

	return &VSSSplitBundle{
		Shares: shares,
		Commitments: VSSCommitments{
			Curve: "P-384",
			C0:    c0Hex,
			C1:    c1Hex,
		},
	}, nil
}

// ComputeMasterKeyCommitmentC0 calcule l'engagement public C0 = secret * G correspondant à la clé maîtresse active.
func ComputeMasterKeyCommitmentC0(secret []byte) (string, error) {
	if len(secret) != 32 {
		return "", errors.New("clé maîtresse invalide (32 octets attendus)")
	}
	curve := elliptic.P384()
	s := new(big.Int).SetBytes(secret)
	x, y := curve.ScalarBaseMult(s.Bytes())
	return strings.ToUpper(hex.EncodeToString(elliptic.MarshalCompressed(curve, x, y))), nil
}

func parseVSSShare(raw string) (int64, *big.Int, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, vssSharePrefix) {
		return 0, nil, errors.New("format de part vérifiable invalide (préfixe SANAD-KEY-V2- attendu)")
	}
	rest := strings.TrimPrefix(s, vssSharePrefix)
	idxStr, hexData, ok := strings.Cut(rest, "-")
	if !ok {
		return 0, nil, errors.New("format de part vérifiable invalide")
	}
	idx, err := strconv.Atoi(idxStr)
	if err != nil || idx < 1 || idx > 255 {
		return 0, nil, errors.New("index de part invalide")
	}
	rawBytes, err := hex.DecodeString(strings.TrimSpace(hexData))
	if err != nil || len(rawBytes) == 0 {
		return 0, nil, errors.New("charge hexadécimale de part invalide")
	}
	curve := elliptic.P384()
	val := new(big.Int).SetBytes(rawBytes)
	if val.Cmp(curve.Params().N) >= 0 {
		return 0, nil, errors.New("valeur scalaire hors bornes de la courbe P-384")
	}
	return int64(idx), val, nil
}

// VerifyVSSShare2Of3 permet à un détenteur unique de vérifier cryptographiquement que sa part
// correspond honnêtement aux engagements publics (C0, C1) sans révéler la clé maîtresse ni réunir le quorum.
func VerifyVSSShare2Of3(share string, commitments VSSCommitments) (bool, error) {
	idx, yi, err := parseVSSShare(share)
	if err != nil {
		return false, err
	}
	curve := elliptic.P384()

	c0Bytes, err := hex.DecodeString(strings.TrimSpace(commitments.C0))
	if err != nil {
		return false, errors.New("engagement public C0 mal formé")
	}
	c1Bytes, err := hex.DecodeString(strings.TrimSpace(commitments.C1))
	if err != nil {
		return false, errors.New("engagement public C1 mal formé")
	}

	c0x, c0y := elliptic.UnmarshalCompressed(curve, c0Bytes)
	if c0x == nil || c0y == nil {
		return false, errors.New("engagement public C0 invalide sur la courbe P-384")
	}
	c1x, c1y := elliptic.UnmarshalCompressed(curve, c1Bytes)
	if c1x == nil || c1y == nil {
		return false, errors.New("engagement public C1 invalide sur la courbe P-384")
	}

	// LHS = y_i * G
	lhsX, lhsY := curve.ScalarBaseMult(yi.Bytes())

	// RHS = C0 + i * C1
	idxScalar := big.NewInt(idx).Bytes()
	iC1x, iC1y := curve.ScalarMult(c1x, c1y, idxScalar)
	rhsX, rhsY := curve.Add(c0x, c0y, iC1x, iC1y)

	return lhsX.Cmp(rhsX) == 0 && lhsY.Cmp(rhsY) == 0, nil
}

// CombineMasterKeyVSS2Of3 reconstruit la clé maîtresse AES-256 exacte (32 octets) à partir de 2 parts V2 distinctes
// par interpolation de Lagrange en x=0 modulo q (P-384).
func CombineMasterKeyVSS2Of3(shareA, shareB string) ([]byte, error) {
	x1, y1, err := parseVSSShare(shareA)
	if err != nil {
		return nil, fmt.Errorf("part 1 invalide: %w", err)
	}
	x2, y2, err := parseVSSShare(shareB)
	if err != nil {
		return nil, fmt.Errorf("part 2 invalide: %w", err)
	}
	if x1 == x2 {
		return nil, errors.New("les deux parts doivent être distinctes (ex. Part 1 et Part 2)")
	}

	curve := elliptic.P384()
	q := curve.Params().N

	bx1 := big.NewInt(x1)
	bx2 := big.NewInt(x2)

	// L1(0) = x2 / (x2 - x1) mod q
	diff1 := new(big.Int).Sub(bx2, bx1)
	diff1.Mod(diff1, q)
	inv1 := new(big.Int).ModInverse(diff1, q)
	if inv1 == nil {
		return nil, errors.New("inversion modulaire impossible")
	}
	l1 := new(big.Int).Mul(bx2, inv1)
	l1.Mod(l1, q)

	// L2(0) = x1 / (x1 - x2) mod q
	diff2 := new(big.Int).Sub(bx1, bx2)
	diff2.Mod(diff2, q)
	inv2 := new(big.Int).ModInverse(diff2, q)
	if inv2 == nil {
		return nil, errors.New("inversion modulaire impossible")
	}
	l2 := new(big.Int).Mul(bx1, inv2)
	l2.Mod(l2, q)

	// s = (y1 * L1 + y2 * L2) mod q
	term1 := new(big.Int).Mul(y1, l1)
	term2 := new(big.Int).Mul(y2, l2)
	secret := new(big.Int).Add(term1, term2)
	secret.Mod(secret, q)

	if secret.BitLen() > 256 {
		return nil, errors.New("clé reconstruite invalide (parts incohérentes ou corrompues)")
	}
	out := make([]byte, 32)
	secret.FillBytes(out)
	return out, nil
}
