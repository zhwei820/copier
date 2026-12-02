package copier_test

import (
	"database/sql"
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/jinzhu/copier"
)

func TestCopyFromNil(t *testing.T) {
	var to struct{ A int }
	if err := copier.Copy(&to, nil); !errors.Is(err, copier.ErrInvalidCopyFrom) {
		t.Fatalf("want ErrInvalidCopyFrom, got %v", err)
	}
	var nilPtr *struct{ A int }
	if err := copier.Copy(&to, nilPtr); !errors.Is(err, copier.ErrInvalidCopyFrom) {
		t.Fatalf("want ErrInvalidCopyFrom for nil pointer, got %v", err)
	}
}

func TestCopyToNonPointer(t *testing.T) {
	var to struct{ A int }
	if err := copier.Copy(to, struct{ A int }{1}); !errors.Is(err, copier.ErrInvalidCopyDestination) {
		t.Fatalf("want ErrInvalidCopyDestination, got %v", err)
	}
}

func TestCopyMapKeyNotConvertible(t *testing.T) {
	to := map[struct{}]int{}
	if err := copier.Copy(&to, map[string]int{"a": 1}); !errors.Is(err, copier.ErrMapKeyNotMatch) {
		t.Fatalf("want ErrMapKeyNotMatch, got %v", err)
	}
}

var errBoom = errors.New("boom")

func stringToIntConverter(fail bool) copier.TypeConverter {
	return copier.TypeConverter{
		SrcType: copier.String,
		DstType: copier.Int,
		Fn: func(src any) (any, error) {
			if fail {
				return nil, errBoom
			}
			return strconv.Atoi(src.(string))
		},
	}
}

func TestCopyMapConverterError(t *testing.T) {
	opt := copier.Option{Converters: []copier.TypeConverter{stringToIntConverter(true)}}

	keyOpt := copier.Option{Converters: []copier.TypeConverter{{
		SrcType: copier.Int,
		DstType: copier.String,
		Fn:      func(any) (any, error) { return nil, errBoom },
	}}}
	toKeys := map[string]int{}
	if err := copier.CopyWithOption(&toKeys, map[int]int{1: 1}, keyOpt); !errors.Is(err, errBoom) {
		t.Fatalf("key converter error should propagate, got %v", err)
	}

	toValues := map[int]int{}
	if err := copier.CopyWithOption(&toValues, map[int]string{1: "1"}, opt); !errors.Is(err, errBoom) {
		t.Fatalf("value converter error should propagate, got %v", err)
	}
}

func TestCopyMapValueStruct(t *testing.T) {
	type Src struct{ A int }
	type Dst struct{ A int64 }
	to := map[string]*Dst{}
	if err := copier.Copy(&to, map[string]Src{"x": {A: 3}}); err != nil {
		t.Fatal(err)
	}
	if to["x"] == nil || to["x"].A != 3 {
		t.Fatalf("unexpected %#v", to)
	}
}

func TestCopyConvertibleSliceTruncatesLongerDest(t *testing.T) {
	to := []int64{7, 8, 9}
	if err := copier.Copy(&to, []int32{1}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(to, []int64{1}) {
		t.Fatalf("got %v", to)
	}
}

func TestCopyConvertibleSliceConverterError(t *testing.T) {
	opt := copier.Option{Converters: []copier.TypeConverter{{
		SrcType: copier.Int,
		DstType: copier.String,
		Fn:      func(any) (any, error) { return nil, errBoom },
	}}}
	var to []string
	if err := copier.CopyWithOption(&to, []int{1}, opt); err == nil {
		t.Fatal("converter error should propagate")
	}
}

func TestCopyConverterReturnsNil(t *testing.T) {
	type Src struct{ A string }
	type Dst struct{ A *int }
	one := 1
	to := Dst{A: &one}
	opt := copier.Option{Converters: []copier.TypeConverter{{
		SrcType: copier.String,
		DstType: (*int)(nil),
		Fn:      func(any) (any, error) { return nil, nil },
	}}}
	if err := copier.CopyWithOption(&to, &Src{A: "x"}, opt); err != nil {
		t.Fatal(err)
	}
	if to.A != nil {
		t.Fatalf("nil converter result should zero the field, got %v", *to.A)
	}
}

func TestCopySourceTagError(t *testing.T) {
	type Src struct {
		A int `copier:"lower"`
	}
	type Dst struct{ A int }
	if err := copier.Copy(&Dst{}, &Src{}); !errors.Is(err, copier.ErrFieldNameTagStartNotUpperCase) {
		t.Fatalf("want ErrFieldNameTagStartNotUpperCase, got %v", err)
	}
	if err := copier.Copy(&Src{}, &Dst{}); !errors.Is(err, copier.ErrFieldNameTagStartNotUpperCase) {
		t.Fatalf("dest tag: want ErrFieldNameTagStartNotUpperCase, got %v", err)
	}
}

func TestCopyNestedErrorPropagates(t *testing.T) {
	type Inner struct {
		A int `copier:"lower"`
	}
	type Src struct{ In struct{ A int64 } }
	type Dst struct{ In Inner }
	if err := copier.Copy(&Dst{}, &Src{}); !errors.Is(err, copier.ErrFieldNameTagStartNotUpperCase) {
		t.Fatalf("nested error should propagate, got %v", err)
	}
}

func TestCopySliceIntoExistingElements(t *testing.T) {
	type Src struct{ A, B int }
	type Dst struct{ A, C int }

	ptrs := []*Dst{{A: 9, C: 5}}
	if err := copier.Copy(&ptrs, []Src{{A: 1}, {A: 2}}); err != nil {
		t.Fatal(err)
	}
	// existing elements are replaced, not merged
	if len(ptrs) != 2 || ptrs[0].A != 1 || ptrs[0].C != 0 || ptrs[1].A != 2 {
		t.Fatalf("got %+v %+v", ptrs[0], ptrs[1])
	}

	vals := []Dst{{A: 9, C: 5}}
	if err := copier.Copy(&vals, []Src{{A: 1}, {A: 2}}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(vals, []Dst{{A: 1}, {A: 2}}) {
		t.Fatalf("got %+v", vals)
	}
}

func TestCopyStructToInterfaceSlice(t *testing.T) {
	type Src struct{ A int }
	var to []any
	if err := copier.Copy(&to, &Src{A: 1}); err != nil {
		t.Fatal(err)
	}
}

func TestCopyIntoNonNilInterface(t *testing.T) {
	type S struct{ A, B int }
	var to any = S{B: 5}
	if err := copier.Copy(&to, &S{A: 1}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(to, S{A: 1}) {
		t.Fatalf("got %#v", to)
	}
}

func TestCopyNullStringToStringPtr(t *testing.T) {
	type Src struct{ A, B sql.NullString }
	type Dst struct{ A, B *string }
	var to Dst
	if err := copier.Copy(&to, &Src{A: sql.NullString{String: "x", Valid: true}}); err != nil {
		t.Fatal(err)
	}
	if to.A == nil || *to.A != "x" || to.B != nil {
		t.Fatalf("got %+v", to)
	}
}

func TestCopySameTypeKeepsUnexported(t *testing.T) {
	type S struct {
		A int
		b int
	}
	var to S
	if err := copier.Copy(&to, &S{A: 1, b: 2}); err != nil {
		t.Fatal(err)
	}
	if to != (S{A: 1, b: 2}) {
		t.Fatalf("got %+v", to)
	}
}

func TestCopyCaseInsensitiveByDefault(t *testing.T) {
	type Src struct{ USERNAME string }
	type Dst struct{ UserName string }
	var to Dst
	_ = copier.Copy(&to, &Src{USERNAME: "a"})
	if to.UserName != "a" {
		t.Fatalf("case-insensitive copy failed: %+v", to)
	}
	to = Dst{}
	_ = copier.CopyWithOption(&to, &Src{USERNAME: "a"}, copier.Option{CaseSensitive: true})
	if to.UserName != "" {
		t.Fatalf("case-sensitive copy should skip: %+v", to)
	}
}

func TestDeepCopyIndependence(t *testing.T) {
	type S struct {
		M map[string][]int
		P *int
		L []map[string]int
	}
	one := 1
	src := S{M: map[string][]int{"a": {1}}, P: &one, L: []map[string]int{{"x": 1}}}
	var to S
	if err := copier.CopyWithOption(&to, &src, copier.Option{DeepCopy: true}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(to, src) {
		t.Fatalf("got %+v", to)
	}
	src.M["a"][0] = 9
	*src.P = 9
	src.L[0]["x"] = 9
	if to.M["a"][0] != 1 || *to.P != 1 || to.L[0]["x"] != 1 {
		t.Fatalf("deep copy shares memory: %+v", to)
	}
}
