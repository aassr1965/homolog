package domain

import "testing"

func TestParseGS1DataMatrix(t *testing.T) {
	t.Run("Human readable parentheses format", func(t *testing.T) {
		got, err := ParseGS1DataMatrix("(01)06131234567890(17)280200(10)LOT2026A(21)SN998877")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.GTIN != "06131234567890" || got.BatchLot != "LOT2026A" || got.SerialNumber != "SN998877" {
			t.Fatalf("unexpected parsed fields: %+v", got)
		}
		// 2028 est bissextile : DD=00 sur février -> 2028-02-29
		if got.ExpiryDate != "2028-02-29" {
			t.Fatalf("expected leap-year end-of-month 2028-02-29, got %s", got.ExpiryDate)
		}
	})

	t.Run("Raw scanner format with ]d2 prefix and FNC1", func(t *testing.T) {
		raw := "]d201061399988877761727123110AMOX500\x1d21SER12345"
		got, err := ParseGS1DataMatrix(raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.GTIN != "06139998887776" || got.ExpiryDate != "2027-12-31" || got.BatchLot != "AMOX500" || got.SerialNumber != "SER12345" {
			t.Fatalf("unexpected raw parsed fields: %+v", got)
		}
	})

	t.Run("SSCC AI (00)", func(t *testing.T) {
		got, err := ParseGS1DataMatrix("(00)361312345678901234")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.SSCC != "361312345678901234" {
			t.Fatalf("expected SSCC, got %+v", got)
		}
	})

	t.Run("Unsupported parenthesized AI is rejected", func(t *testing.T) {
		if _, err := ParseGS1DataMatrix("(99)12345"); err == nil {
			t.Fatal("expected error on unsupported GS1 AI (99)")
		}
	})
}
