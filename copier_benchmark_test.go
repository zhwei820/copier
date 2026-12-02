package copier_test

import (
	"encoding/json"
	"testing"

	"github.com/jinzhu/copier"
)

func BenchmarkCopyStruct(b *testing.B) {
	var fakeAge int32 = 12
	user := User{Name: "Jinzhu", Nickname: "jinzhu", Age: 18, FakeAge: &fakeAge, Role: "Admin", Notes: []string{"hello world", "welcome"}, flags: []byte{'x'}}
	for x := 0; x < b.N; x++ {
		copier.Copy(&Employee{}, &user)
	}
}

func BenchmarkNamaCopy(b *testing.B) {
	var fakeAge int32 = 12
	user := User{Name: "Jinzhu", Nickname: "jinzhu", Age: 18, FakeAge: &fakeAge, Role: "Admin", Notes: []string{"hello world", "welcome"}, flags: []byte{'x'}}
	for x := 0; x < b.N; x++ {
		employee := &Employee{
			Name:      user.Name,
			NickName:  &user.Nickname,
			Age:       int64(user.Age),
			FakeAge:   int(*user.FakeAge),
			DoubleAge: user.DoubleAge(),
		}

		for _, note := range user.Notes {
			employee.Notes = append(employee.Notes, &note)
		}
		employee.Role(user.Role)
	}
}

func BenchmarkJsonMarshalCopy(b *testing.B) {
	var fakeAge int32 = 12
	user := User{Name: "Jinzhu", Nickname: "jinzhu", Age: 18, FakeAge: &fakeAge, Role: "Admin", Notes: []string{"hello world", "welcome"}, flags: []byte{'x'}}
	for x := 0; x < b.N; x++ {
		data, _ := json.Marshal(user)
		var employee Employee
		json.Unmarshal(data, &employee)

		employee.DoubleAge = user.DoubleAge()
		employee.Role(user.Role)
	}
}

type benchAddress struct {
	Street, City, Country string
	Zip                   int
}

type benchContact struct {
	Email  string
	Phones []string
}

type benchOrderSrc struct {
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

type benchOrderDst struct {
	ID        int64
	Customer  string
	Amount    float64
	Paid      bool
	Address   benchAddress
	Contact   *benchContact
	Tags      []string
	Meta      map[string]string
	Creator   string `copier:"CreatedBy"`
	Untouched string
}

func newBenchOrder(i int) benchOrderSrc {
	return benchOrderSrc{
		ID: int64(i), Customer: "c", Amount: 1.5, Paid: true,
		Address:   benchAddress{Street: "s", City: "c", Country: "x", Zip: 1},
		Contact:   &benchContact{Email: "e", Phones: []string{"1", "2"}},
		Tags:      []string{"a", "b"},
		Meta:      map[string]string{"k": "v"},
		CreatedBy: "u",
	}
}

func BenchmarkCopyNested(b *testing.B) {
	src := newBenchOrder(1)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var dst benchOrderDst
		if err := copier.Copy(&dst, &src); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCopyNestedDeep(b *testing.B) {
	src := newBenchOrder(1)
	opt := copier.Option{DeepCopy: true}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var dst benchOrderDst
		if err := copier.CopyWithOption(&dst, &src, opt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCopyNestedCaseSensitive(b *testing.B) {
	src := newBenchOrder(1)
	opt := copier.Option{CaseSensitive: true}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var dst benchOrderDst
		if err := copier.CopyWithOption(&dst, &src, opt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCopySlice1000(b *testing.B) {
	src := make([]benchOrderSrc, 1000)
	for i := range src {
		src[i] = newBenchOrder(i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var dst []benchOrderDst
		if err := copier.Copy(&dst, &src); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCopyMap(b *testing.B) {
	src := make(map[string]benchAddress, 100)
	for i := range 100 {
		src[string(rune('a'+i%26))+string(rune('a'+i/26))] = benchAddress{City: "c", Zip: i}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst := map[string]*benchAddress{}
		if err := copier.Copy(&dst, src); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCopyWithConverter(b *testing.B) {
	type src struct{ A, B, C string }
	type dst struct{ A, B, C int }
	opt := copier.Option{Converters: []copier.TypeConverter{{
		SrcType: copier.String,
		DstType: copier.Int,
		Fn:      func(s any) (any, error) { return len(s.(string)), nil },
	}}}
	s := src{"a", "bb", "ccc"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var d dst
		if err := copier.CopyWithOption(&d, &s, opt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCopyParallel(b *testing.B) {
	src := newBenchOrder(1)
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			var dst benchOrderDst
			if err := copier.Copy(&dst, &src); err != nil {
				b.Fatal(err)
			}
		}
	})
}
