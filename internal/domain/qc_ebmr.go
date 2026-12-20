package domain

import "math"

// ComputeQCSampleContainers applique la règle BPF internationale d'échantillonnage : ceil(sqrt(n)) + 1.
// Si n <= 1, retourne 1 ; sinon retourne min(n, ceil(sqrt(n)) + 1).
func ComputeQCSampleContainers(totalContainers int) int {
	if totalContainers <= 1 {
		return 1
	}
	s := int(math.Ceil(math.Sqrt(float64(totalContainers)))) + 1
	if s > totalContainers {
		return totalContainers
	}
	return s
}

// ComputeCorrectedCharge calcule la masse corrigée d'un principe actif selon son titre analytique (potencyPct)
// et sa perte à la dessiccation / humidité (moisturePct) :
//
//	Q_corrigée = Q_théorique * 100 / (potencyPct * (1 - moisturePct/100))
func ComputeCorrectedCharge(theoreticalQty, potencyPct, moisturePct float64) float64 {
	if theoreticalQty <= 0 {
		return 0
	}
	if potencyPct <= 0 {
		potencyPct = 100.0
	}
	if moisturePct < 0 || moisturePct >= 100 {
		moisturePct = 0
	}
	dryFactor := 1.0 - (moisturePct / 100.0)
	effectivePct := potencyPct * dryFactor
	if effectivePct <= 0 {
		return MicrosToQty(QtyToMicros(theoreticalQty))
	}
	corrected := theoreticalQty * (100.0 / effectivePct)
	return MicrosToQty(QtyToMicros(corrected))
}

// IsWithinWeighingTolerance vérifie si le poids net pesé respecte la tolérance +/- tolerancePct % autour de la cible.
func IsWithinWeighingTolerance(targetQty, actualNetQty, tolerancePct float64) bool {
	if targetQty <= 0 || actualNetQty <= 0 {
		return false
	}
	if tolerancePct < 0 {
		tolerancePct = 0
	}
	diff := math.Abs(actualNetQty - targetQty)
	allowed := targetQty * (tolerancePct / 100.0)
	// Marge epsilon 1e-9 pour la comparaison flottante exacte sur les bornes
	return diff <= allowed+1e-9
}
