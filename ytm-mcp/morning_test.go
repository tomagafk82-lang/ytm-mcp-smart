package main

import (
	"testing"
)

func TestFamilySafeFilter(t *testing.T) {
	if !isFamilySafe("Учёные открыли новую экзопланету") {
		t.Fatalf("expected safe science headline to pass")
	}
	if isFamilySafe("В моде снова купальники с вырезами на ягодицах") {
		t.Fatalf("expected adult/inappropriate headline to be blocked in family mode")
	}
	if isFamilySafe("Произошёл крупный взрыв на складе") {
		t.Fatalf("expected violence/disaster headline to be blocked in family mode")
	}
}

func TestPickFreshFromBankAntiRepeat(t *testing.T) {
	a := pickFreshFromBank("testfact", verifiedFacts)
	b := pickFreshFromBank("testfact", verifiedFacts)
	if a == "" || b == "" || a == b {
		t.Fatalf("expected distinct fresh facts, got %q and %q", a, b)
	}
}
