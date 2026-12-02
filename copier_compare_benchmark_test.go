package copier_test

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/jinzhu/copier"
)

// Destination types share field names with the sources so encoding/json can map them
// without tags; that keeps the comparison about copying, not about name resolution.

type cmpFlatSrc struct {
	ID       int64
	Name     string
	Email    string
	Age      int32
	Score    float64
	Active   bool
	Nickname *string
}

type cmpFlatDst struct {
	ID       int64
	Name     string
	Email    string
	Age      int64
	Score    float64
	Active   bool
	Nickname *string
}

type cmpOrderDst struct {
	ID        int64
	Customer  string
	Amount    float64
	Paid      bool
	Address   benchAddress
	Contact   *benchContact
	Tags      []string
	Meta      map[string]string
	CreatedBy string
}

func BenchmarkCompare(b *testing.B) {
	nick := "nick"
	flat := cmpFlatSrc{ID: 1, Name: "n", Email: "e@x", Age: 30, Score: 1.5, Active: true, Nickname: &nick}
	order := newBenchOrder(1)
	orders := make([]benchOrderSrc, 1000)
	for i := range orders {
		orders[i] = newBenchOrder(i)
	}
	addrs := make(map[string]benchAddress, 100)
	for i := range 100 {
		addrs[strconv.Itoa(i)] = benchAddress{City: "c", Zip: i}
	}

	scenarios := []struct {
		name string
		src  any
		dst  func() any
	}{
		{"flat", &flat, func() any { return &cmpFlatDst{} }},
		{"nested", &order, func() any { return &cmpOrderDst{} }},
		{"slice1000", &orders, func() any { return &[]cmpOrderDst{} }},
		{"map100", &addrs, func() any { return &map[string]benchAddress{} }},
	}

	impls := []struct {
		name string
		copy func(dst, src any) error
	}{
		{"copier", copier.Copy},
		{"copier-deep", func(dst, src any) error {
			return copier.CopyWithOption(dst, src, copier.Option{DeepCopy: true})
		}},
		{"json", func(dst, src any) error {
			data, err := json.Marshal(src)
			if err != nil {
				return err
			}
			return json.Unmarshal(data, dst)
		}},
	}

	for _, s := range scenarios {
		for _, impl := range impls {
			b.Run("scenario="+s.name+"/impl="+impl.name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if err := impl.copy(s.dst(), s.src); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
