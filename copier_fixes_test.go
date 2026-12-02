package copier_test

import (
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jinzhu/copier"
)

type unexportedEmbedded struct{ Z int }

func TestUnsettableEmbeddedPointerDoesNotSkipLaterFields(t *testing.T) {
	type Src struct{ A, Z, B int }
	type Dst struct {
		A int
		*unexportedEmbedded
		B int
	}
	var to Dst
	if err := copier.Copy(&to, &Src{A: 1, Z: 2, B: 3}); err != nil {
		t.Fatal(err)
	}
	if to.A != 1 || to.B != 3 || to.unexportedEmbedded != nil {
		t.Fatalf("got %+v", to)
	}
}

func TestEmptyTagSegment(t *testing.T) {
	type Src struct{ A int }
	type Dst struct {
		A int `copier:"must,"`
	}
	var to Dst
	if err := copier.Copy(&to, &Src{A: 1}); err != nil || to.A != 1 {
		t.Fatalf("err=%v to=%+v", err, to)
	}
}

func TestCopyIntoNilInterface(t *testing.T) {
	type S struct {
		A int
		L []int
	}
	src := &S{A: 1, L: []int{1}}
	var to any
	if err := copier.CopyWithOption(&to, src, copier.Option{DeepCopy: true}); err != nil {
		t.Fatal(err)
	}
	got, ok := to.(S)
	if !ok || !reflect.DeepEqual(got, *src) {
		t.Fatalf("got %#v", to)
	}
	src.L[0] = 9
	if got.L[0] != 1 {
		t.Fatal("deep copy into interface shares memory")
	}

	var reader interface{ Read() }
	if err := copier.Copy(&reader, src); !errors.Is(err, copier.ErrNotSupported) {
		t.Fatalf("want ErrNotSupported for unassignable interface, got %v", err)
	}
}

func TestSliceElementErrorsPropagate(t *testing.T) {
	type Src struct{ A int64 }
	type Dst struct {
		A int `copier:"lower"`
	}
	var to []Dst
	if err := copier.Copy(&to, []Src{{1}}); !errors.Is(err, copier.ErrFieldNameTagStartNotUpperCase) {
		t.Fatalf("want tag error, got %v", err)
	}

	// nil elements are still skipped rather than treated as an error
	type D2 struct{ A int64 }
	var to2 []D2
	if err := copier.Copy(&to2, []*Src{{1}, nil, {3}}); err != nil {
		t.Fatal(err)
	}
}

func TestSliceMustErrorFromAnyElement(t *testing.T) {
	// int64 -> int keeps the element types non-convertible, so tags are honoured
	type Src struct{ A int64 }
	type Dst struct {
		A int `copier:"must,nopanic"`
	}
	var to []Dst
	err := copier.CopyWithOption(&to, []Src{{A: 0}, {A: 1}}, copier.Option{IgnoreEmpty: true})
	if err == nil {
		t.Fatal("must error from the first element was lost")
	}
	if len(to) != 2 || to[1].A != 1 {
		t.Fatalf("remaining elements should still be copied: %+v", to)
	}
}

func TestConverterStructToSlice(t *testing.T) {
	type S struct{ A int }
	type D struct{ A int }
	conv := copier.TypeConverter{SrcType: S{}, DstType: D{}, Fn: func(s any) (any, error) {
		return D{A: s.(S).A * 10}, nil
	}}
	var to []D
	if err := copier.CopyWithOption(&to, &S{1}, copier.Option{Converters: []copier.TypeConverter{conv}}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(to, []D{{10}}) {
		t.Fatalf("got %+v", to)
	}

	var ptrs []*D
	if err := copier.CopyWithOption(&ptrs, []S{{1}, {2}}, copier.Option{Converters: []copier.TypeConverter{conv}}); err != nil {
		t.Fatal(err)
	}
	if len(ptrs) != 2 || ptrs[0].A != 10 || ptrs[1].A != 20 {
		t.Fatalf("got %+v", ptrs)
	}
}

func TestConverterForNonConvertibleSliceElements(t *testing.T) {
	var to []int
	opt := copier.Option{Converters: []copier.TypeConverter{stringToIntConverter(false)}}
	if err := copier.CopyWithOption(&to, []string{"1", "22"}, opt); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(to, []int{1, 22}) {
		t.Fatalf("got %v", to)
	}
}

type methodSrc struct{ A int }

func (m methodSrc) Double() (int, error) { return m.A * 2, nil }

func (m methodSrc) Name() string { return "n" }

func TestMethodToFieldConverterError(t *testing.T) {
	type Dst struct{ Name int }
	opt := copier.Option{Converters: []copier.TypeConverter{stringToIntConverter(true)}}
	if err := copier.CopyWithOption(&Dst{}, methodSrc{}, opt); !errors.Is(err, errBoom) {
		t.Fatalf("want converter error, got %v", err)
	}
}

func TestMethodToFieldSatisfiesMust(t *testing.T) {
	type Dst struct {
		Name string `copier:"must"`
	}
	var to Dst
	if err := copier.Copy(&to, methodSrc{}); err != nil || to.Name != "n" {
		t.Fatalf("err=%v to=%+v", err, to)
	}
}

func TestMustWithRenamedField(t *testing.T) {
	type Src struct{ Identification int }
	type Dst struct {
		ID int `copier:"must,Identification"`
	}
	var to Dst
	if err := copier.Copy(&to, &Src{Identification: 7}); err != nil || to.ID != 7 {
		t.Fatalf("err=%v to=%+v", err, to)
	}
}

func TestIgnoreAppliesToRenamedTarget(t *testing.T) {
	type Src struct {
		X int `copier:"Y"`
	}
	type Dst struct {
		Y int `copier:"-"`
	}
	to := Dst{Y: 5}
	if err := copier.Copy(&to, &Src{X: 1}); err != nil || to.Y != 5 {
		t.Fatalf("ignored field was written: err=%v to=%+v", err, to)
	}
}

type failingValuer struct{}

var errValuer = errors.New("valuer failed")

func (failingValuer) Value() (driver.Value, error) { return nil, errValuer }

func TestValuerErrorPropagates(t *testing.T) {
	type Src struct{ A failingValuer }
	type Dst struct{ A *string }
	if err := copier.Copy(&Dst{}, &Src{}); !errors.Is(err, errValuer) {
		t.Fatalf("want valuer error, got %v", err)
	}
}

func TestMustErrorIsDeterministic(t *testing.T) {
	type Dst struct {
		A int `copier:"must,nopanic"`
		B int `copier:"must,nopanic"`
		C int `copier:"must,nopanic"`
	}
	for range 50 {
		err := copier.Copy(&Dst{}, &struct{}{})
		if err == nil || !strings.Contains(err.Error(), "field A ") {
			t.Fatalf("want error on first field A, got %v", err)
		}
	}
}

func TestManyToOneDoesNotMutateSource(t *testing.T) {
	type E1 struct{ A, B int }
	type E2 struct{ A int64 }
	type Src struct {
		L  []E1
		L2 []E2 `copier:"L"`
	}
	type Dst struct{ L []E1 }
	src := Src{L: []E1{{A: 1, B: 2}}, L2: []E2{{A: 9}}}
	var to Dst
	if err := copier.Copy(&to, &src); err != nil {
		t.Fatal(err)
	}
	if src.L[0] != (E1{A: 1, B: 2}) {
		t.Fatalf("source mutated: %+v", src.L)
	}
}

// Two source fields (promoted Emb.S and S) resolve to the same dest field.
func TestShadowedEmbeddedFieldIntoPointer(t *testing.T) {
	type Emb struct{ S string }
	type Src struct {
		*Emb
		S []string
	}
	type Dst struct{ S *string }
	var to Dst
	if err := copier.CopyWithOption(&to, &Src{Emb: &Emb{S: "x"}}, copier.Option{DeepCopy: true}); err != nil {
		t.Fatal(err)
	}
}
