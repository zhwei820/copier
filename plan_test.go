package copier

import "testing"

func TestBitset(t *testing.T) {
	var b bitset
	ids := []int{0, 63, 64, 127, 128, 300}
	for _, i := range ids {
		if b.has(i) {
			t.Fatalf("%d set before add", i)
		}
		b.add(i)
	}
	for _, i := range ids {
		if !b.has(i) {
			t.Fatalf("%d missing after add", i)
		}
	}
	for _, i := range []int{1, 62, 65, 129, 299, 301, 10000} {
		if b.has(i) {
			t.Fatalf("%d unexpectedly set", i)
		}
	}
}
