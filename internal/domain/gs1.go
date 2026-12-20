package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// GS1ParsedCode représente le résultat structuré d'un scan GS1 DataMatrix ou GS1-128.
type GS1ParsedCode struct {
	Raw          string `json:"raw"`
	SSCC         string `json:"sscc,omitempty"`          // AI (00) — 18 chiffres
	GTIN         string `json:"gtin,omitempty"`          // AI (01) — 14 chiffres
	BatchLot     string `json:"batch_lot,omitempty"`     // AI (10) — variable (1..20)
	ExpiryYYMMDD string `json:"expiry_yymmdd,omitempty"` // AI (17) — 6 chiffres
	ExpiryDate   string `json:"expiry_date,omitempty"`   // YYYY-MM-DD normalisé
	SerialNumber string `json:"serial_number,omitempty"` // AI (21) — variable (1..20)
}

var gs1ParenRe = regexp.MustCompile(`\((\d{2,4})\)([^()]+)`)

// ParseGS1DataMatrix décode une chaîne GS1 DataMatrix / GS1-128 :
//   - Format lisible : (01)06131234567890(17)281231(10)LOT2026A(21)SN001
//   - Format brut scanner (avec préfixe ]d2 / ]C1 et séparateur FNC1 \x1d)
func ParseGS1DataMatrix(raw string) (*GS1ParsedCode, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errors.New("code GS1 vide")
	}

	// Retirer les préfixes symbologie ISO/IEC 15424 courants (]d2 DataMatrix, ]C1 GS1-128)
	for _, pfx := range []string{"]d2", "]C1", "]Q3"} {
		if strings.HasPrefix(s, pfx) {
			s = strings.TrimPrefix(s, pfx)
			break
		}
	}

	res := &GS1ParsedCode{Raw: raw}
	foundAny := false

	// 1. Format humain avec parenthèses : (01)...(10)...
	if strings.Contains(s, "(") && strings.Contains(s, ")") {
		matches := gs1ParenRe.FindAllStringSubmatch(s, -1)
		for _, m := range matches {
			ai, val := m[1], strings.TrimSpace(m[2])
			if err := applyGS1AI(res, ai, val); err != nil {
				return nil, err
			}
			foundAny = true
		}
		if !foundAny {
			return nil, errors.New("aucun identifiant GS1 valide reconnu")
		}
		return res, nil
	}

	// 2. Format brut scanner (FNC1 = ASCII 29 / \x1d)
	const fnc1 = '\x1d'
	i := 0
	for i < len(s) {
		if s[i] == fnc1 {
			i++
			continue
		}
		if i+2 > len(s) {
			return nil, fmt.Errorf("identifiant GS1 tronqué à l'offset %d", i)
		}
		ai := s[i : i+2]
		i += 2
		switch ai {
		case "00": // SSCC fixe 18 chiffres
			if i+18 > len(s) {
				return nil, errors.New("AI (00) SSCC incomplet (18 chiffres requis)")
			}
			if err := applyGS1AI(res, ai, s[i:i+18]); err != nil {
				return nil, err
			}
			i += 18
			foundAny = true
		case "01": // GTIN fixe 14 chiffres
			if i+14 > len(s) {
				return nil, errors.New("AI (01) GTIN incomplet (14 chiffres requis)")
			}
			if err := applyGS1AI(res, ai, s[i:i+14]); err != nil {
				return nil, err
			}
			i += 14
			foundAny = true
		case "17": // Date de péremption fixe 6 chiffres YYMMDD
			if i+6 > len(s) {
				return nil, errors.New("AI (17) date péremption incomplète (YYMMDD requis)")
			}
			if err := applyGS1AI(res, ai, s[i:i+6]); err != nil {
				return nil, err
			}
			i += 6
			foundAny = true
		case "10", "21": // Longueur variable terminée par FNC1 (\x1d) ou fin de chaîne
			end := strings.IndexByte(s[i:], fnc1)
			var val string
			if end == -1 {
				val = s[i:]
				i = len(s)
			} else {
				val = s[i : i+end]
				i += end + 1
			}
			if err := applyGS1AI(res, ai, val); err != nil {
				return nil, err
			}
			foundAny = true
		default:
			return nil, fmt.Errorf("identifiant GS1 non supporté : (%s)", ai)
		}
	}

	if !foundAny {
		return nil, errors.New("aucun identifiant GS1 valide reconnu")
	}
	return res, nil
}

func applyGS1AI(res *GS1ParsedCode, ai, val string) error {
	switch ai {
	case "00":
		if len(val) != 18 || !isAllDigits(val) {
			return errors.New("AI (00) SSCC invalide (18 chiffres attendus)")
		}
		res.SSCC = val
	case "01":
		if len(val) != 14 || !isAllDigits(val) {
			return errors.New("AI (01) GTIN invalide (14 chiffres attendus)")
		}
		res.GTIN = val
	case "10":
		if val == "" || len(val) > 20 {
			return errors.New("AI (10) numéro de lot invalide (1..20 caractères)")
		}
		res.BatchLot = val
	case "17":
		iso, err := parseGS1DateYYMMDD(val)
		if err != nil {
			return err
		}
		res.ExpiryYYMMDD = val
		res.ExpiryDate = iso
	case "21":
		if val == "" || len(val) > 20 {
			return errors.New("AI (21) numéro de série invalide (1..20 caractères)")
		}
		res.SerialNumber = val
	default:
		return fmt.Errorf("identifiant GS1 non supporté : (%s)", ai)
	}
	return nil
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

// parseGS1DateYYMMDD convertit YYMMDD en YYYY-MM-DD (en GS1, DD=00 signifie le dernier jour du mois).
func parseGS1DateYYMMDD(yymmdd string) (string, error) {
	if len(yymmdd) != 6 || !isAllDigits(yymmdd) {
		return "", errors.New("AI (17) date GS1 invalide (YYMMDD attendu)")
	}
	yy, _ := strconv.Atoi(yymmdd[0:2])
	mm, _ := strconv.Atoi(yymmdd[2:4])
	dd, _ := strconv.Atoi(yymmdd[4:6])
	if mm < 1 || mm > 12 {
		return "", errors.New("AI (17) mois invalide")
	}
	year := 2000 + yy
	if dd == 0 {
		// Dernier jour du mois mm
		t := time.Date(year, time.Month(mm+1), 0, 0, 0, 0, 0, time.UTC)
		return t.Format("2006-01-02"), nil
	}
	t := time.Date(year, time.Month(mm), dd, 0, 0, 0, 0, time.UTC)
	if int(t.Month()) != mm || t.Day() != dd {
		return "", errors.New("AI (17) jour invalide")
	}
	return t.Format("2006-01-02"), nil
}
