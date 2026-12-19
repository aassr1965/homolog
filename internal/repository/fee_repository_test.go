package repository

import "testing"

func TestP2_DZDCentsExactArithmetic(t *testing.T) {
	// En float64 brut, 0.1 + 0.2 == 0.30000000000000004 ; en centimes int64, la somme est exacte.
	sumCents := dzdToCents(0.1) + dzdToCents(0.2)
	if sumCents != 30 {
		t.Fatalf("expected 30 cents, got %d", sumCents)
	}
	if got := centsToDZD(sumCents); got != 0.30 {
		t.Fatalf("expected 0.30 DZD, got %.17f", got)
	}

	// 100 additions de 15000.15 DZD doivent produire exactement 1500015.00 DZD sans dérive flottante
	var acc int64
	for i := 0; i < 100; i++ {
		acc += dzdToCents(15000.15)
	}
	if acc != 150001500 {
		t.Fatalf("expected 150001500 cents, got %d", acc)
	}
	if got := centsToDZD(acc); got != 1500015.00 {
		t.Fatalf("expected 1500015.00 DZD, got %.17f", got)
	}
}
