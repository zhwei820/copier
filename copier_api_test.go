package copier_test

import (
	"errors"
	"testing"

	"github.com/jinzhu/copier"
)

func TestFieldErrorPath(t *testing.T) {
	type Addr struct{ City string }
	type Order struct{ Addr Addr }
	type DstAddr struct{ City int }
	type DstOrder struct{ Addr DstAddr }
	type Src struct{ Orders []Order }
	type Dst struct{ Orders []DstOrder }

	opt := copier.Option{Converters: []copier.TypeConverter{stringToIntConverter(true)}}
	src := Src{Orders: []Order{{}, {Addr: Addr{City: "x"}}}}
	err := copier.CopyWithOption(&Dst{}, &src, opt)

	var fe *copier.FieldError
	if !errors.As(err, &fe) || fe.Path != "Orders[0].Addr.City" {
		t.Fatalf("want path Orders[0].Addr.City, got %v", err)
	}
	if !errors.Is(err, errBoom) || err.Error() != "Orders[0].Addr.City: boom" {
		t.Fatalf("unexpected error %q", err)
	}
}

func TestFieldErrorPathMapAndMust(t *testing.T) {
	type In struct {
		A int `copier:"must,nopanic"`
	}
	type Src struct{ M map[string]struct{ B int } }
	type Dst struct{ M map[string]In }
	err := copier.Copy(&Dst{}, &Src{M: map[string]struct{ B int }{"k": {}}})
	var fe *copier.FieldError
	if !errors.As(err, &fe) || fe.Path != "M[k]" {
		t.Fatalf("want path M[k], got %v", err)
	}
}

func TestTopLevelErrorsAreNotWrapped(t *testing.T) {
	if err := copier.Copy(&struct{}{}, nil); err != copier.ErrInvalidCopyFrom {
		t.Fatalf("top-level sentinel should be returned as is, got %#v", err)
	}
}

func TestNoPanicOptionAppliesToMustTags(t *testing.T) {
	type Dst struct {
		A int `copier:"must"`
	}
	err := copier.CopyWithOption(&Dst{}, &struct{}{}, copier.Option{NoPanic: true})
	if err == nil {
		t.Fatal("want error instead of panic")
	}
}

func TestCopyTo(t *testing.T) {
	type Src struct{ A int }
	type Dst struct{ A int64 }

	v, err := copier.CopyTo[Dst](&Src{A: 1})
	if err != nil || v.A != 1 {
		t.Fatalf("got %+v, %v", v, err)
	}

	p, err := copier.CopyTo[*Dst](Src{A: 2})
	if err != nil || p == nil || p.A != 2 {
		t.Fatalf("got %+v, %v", p, err)
	}

	s, err := copier.CopyToWithOption[[]Dst]([]Src{{1}, {0}}, copier.Option{IgnoreEmpty: true})
	if err != nil || len(s) != 2 || s[0].A != 1 {
		t.Fatalf("got %+v, %v", s, err)
	}

	if _, err := copier.CopyTo[Dst](nil); !errors.Is(err, copier.ErrInvalidCopyFrom) {
		t.Fatalf("want ErrInvalidCopyFrom, got %v", err)
	}
}
