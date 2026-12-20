package domain

import "testing"

func TestQCSamplingAndChargeCorrection(t *testing.T) {
	cases := [][2]int{
		{1, 1},
		{2, 2},
		{4, 3},  // sqrt(4)+1 = 3
		{9, 4},  // sqrt(9)+1 = 4
		{10, 5}, // ceil(3.16)+1 = 5
		{25, 6}, // sqrt(25)+1 = 6
		{100, 11},
	}
	for _, tc := range cases {
		if got := ComputeQCSampleContainers(tc[0]); got != tc[1] {
			t.Fatalf("ComputeQCSampleContainers(%d) = %d, want %d", tc[0], got, tc[1])
		}
	}

	// 100 kg théoriques, titre 95%, humidité 0% => 100 * (100/95) = 105.2632 kg
	if got := ComputeCorrectedCharge(100.0, 95.0, 0.0); got != 105.2632 {
		t.Fatalf("expected 105.2632 kg, got %.4f", got)
	}
	// 100 kg théoriques, titre 98%, humidité 2% => 100 * 100 / (98 * 0.98) = 104.1233 kg
	if got := ComputeCorrectedCharge(100.0, 98.0, 2.0); got != 104.1233 {
		t.Fatalf("expected 104.1233 kg, got %.4f", got)
	}

	// Tolérance +/- 2% autour de 100 kg : 98.0 et 102.0 OK ; 102.5 rejeté
	if !IsWithinWeighingTolerance(100.0, 98.0, 2.0) || !IsWithinWeighingTolerance(100.0, 102.0, 2.0) {
		t.Fatal("expected boundary weights within 2% tolerance to pass")
	}
	if IsWithinWeighingTolerance(100.0, 102.5, 2.0) {
		t.Fatal("expected 102.5 kg to fail 2% tolerance on 100 kg target")
	}
}
