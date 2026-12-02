package copier_test

import (
	"database/sql"
	"fmt"
	"math/rand"
	"reflect"
	"time"

	"github.com/jinzhu/copier"
)

// GenEmbedA / GenEmbedB are named so that reflect.StructOf can embed them.
type GenEmbedA struct {
	A int
	S string
}

type GenEmbedB struct {
	B int64
	P *int
}

var (
	genFieldNames = []string{"A", "B", "C", "D", "Name", "NAME", "Id", "ID", "S", "P"}
	genTags       = []string{"", "", "", "", "-", "override", "must,nopanic", "A", "B", "Name"}
	genLeafTypes  = []reflect.Type{
		reflect.TypeFor[int](),
		reflect.TypeFor[int64](),
		reflect.TypeFor[int32](),
		reflect.TypeFor[string](),
		reflect.TypeOf(false),
		reflect.TypeFor[float64](),
		reflect.TypeFor[*int](),
		reflect.TypeFor[*string](),
		reflect.TypeFor[[]int](),
		reflect.TypeFor[[]string](),
		reflect.TypeFor[[]*int](),
		reflect.TypeFor[map[string]int](),
		reflect.TypeFor[map[int]*string](),
		reflect.TypeFor[sql.NullString](),
		reflect.TypeFor[sql.NullInt64](),
		reflect.TypeFor[time.Time](),
		reflect.TypeFor[*time.Time](),
		reflect.TypeFor[any](),
	}
)

type typeGen struct{ r *rand.Rand }

func (g typeGen) leaf() reflect.Type { return genLeafTypes[g.r.Intn(len(genLeafTypes))] }

func (g typeGen) fieldType(depth int) reflect.Type {
	if depth <= 0 || g.r.Intn(4) != 0 {
		return g.leaf()
	}
	inner := g.structType(depth - 1)
	switch g.r.Intn(4) {
	case 0:
		return inner
	case 1:
		return reflect.PointerTo(inner)
	case 2:
		return reflect.SliceOf(inner)
	default:
		return reflect.SliceOf(reflect.PointerTo(inner))
	}
}

func (g typeGen) structType(depth int) reflect.Type {
	var fields []reflect.StructField
	used := map[string]bool{}
	if g.r.Intn(4) == 0 {
		t := reflect.TypeFor[GenEmbedA]()
		if g.r.Intn(2) == 0 {
			t = reflect.PointerTo(t)
		}
		fields = append(fields, reflect.StructField{Name: "GenEmbedA", Type: t, Anonymous: true})
		used["GenEmbedA"] = true
	}
	for i, n := 0, 1+g.r.Intn(5); i < n; i++ {
		name := genFieldNames[g.r.Intn(len(genFieldNames))]
		if used[name] {
			continue
		}
		used[name] = true
		f := reflect.StructField{Name: name, Type: g.fieldType(depth)}
		if tag := genTags[g.r.Intn(len(genTags))]; tag != "" {
			f.Tag = reflect.StructTag(fmt.Sprintf(`copier:"%s"`, tag))
		}
		fields = append(fields, f)
	}
	return reflect.StructOf(fields)
}

// derive returns a type that shares a good part of t's field names, so copies
// between the two actually exercise field matching.
func (g typeGen) derive(t reflect.Type, depth int) reflect.Type {
	if t.Kind() != reflect.Struct {
		if g.r.Intn(3) == 0 {
			return g.fieldType(depth)
		}
		return t
	}
	var fields []reflect.StructField
	used := map[string]bool{}
	for f := range t.Fields() {
		if g.r.Intn(6) == 0 {
			continue
		}
		if !f.Anonymous {
			switch g.r.Intn(6) {
			case 0:
				f.Type = g.fieldType(depth)
			case 1:
				f.Tag = reflect.StructTag(fmt.Sprintf(`copier:"%s"`, genTags[g.r.Intn(len(genTags))]))
			case 2:
				if f.Type.Kind() == reflect.Struct {
					f.Type = g.derive(f.Type, depth-1)
				}
			}
		}
		if used[f.Name] {
			continue
		}
		used[f.Name] = true
		fields = append(fields, f)
	}
	if g.r.Intn(3) == 0 && !used["GenEmbedB"] {
		fields = append(fields, reflect.StructField{Name: "GenEmbedB", Type: reflect.TypeFor[GenEmbedB](), Anonymous: true})
	}
	return reflect.StructOf(fields)
}

func (g typeGen) value(t reflect.Type, depth int) reflect.Value {
	v := reflect.New(t).Elem()
	if g.r.Intn(5) == 0 {
		return v
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int32, reflect.Int64:
		v.SetInt(int64(g.r.Intn(5)))
	case reflect.Float64:
		v.SetFloat(float64(g.r.Intn(5)) / 2)
	case reflect.String:
		v.SetString([]string{"", "x", "yz"}[g.r.Intn(3)])
	case reflect.Bool:
		v.SetBool(g.r.Intn(2) == 0)
	case reflect.Pointer:
		if depth > 0 {
			v.Set(g.value(t.Elem(), depth-1).Addr())
		}
	case reflect.Slice:
		if depth > 0 {
			n := g.r.Intn(3)
			s := reflect.MakeSlice(t, n, n)
			for i := range n {
				s.Index(i).Set(g.value(t.Elem(), depth-1))
			}
			v.Set(s)
		}
	case reflect.Map:
		if depth > 0 {
			m := reflect.MakeMap(t)
			for i, n := 0, g.r.Intn(3); i < n; i++ {
				m.SetMapIndex(g.value(t.Key(), depth-1), g.value(t.Elem(), depth-1))
			}
			v.Set(m)
		}
	case reflect.Interface:
		v.Set(reflect.ValueOf(g.r.Intn(3)))
	case reflect.Struct:
		switch t {
		case reflect.TypeFor[time.Time]():
			v.Set(reflect.ValueOf(time.Unix(int64(g.r.Intn(1000)), 0).UTC()))
		case reflect.TypeFor[sql.NullString]():
			v.Set(reflect.ValueOf(sql.NullString{String: "n", Valid: g.r.Intn(2) == 0}))
		case reflect.TypeFor[sql.NullInt64]():
			v.Set(reflect.ValueOf(sql.NullInt64{Int64: 3, Valid: g.r.Intn(2) == 0}))
		default:
			for i := 0; i < t.NumField(); i++ {
				if t.Field(i).IsExported() || t.Field(i).Anonymous {
					v.Field(i).Set(g.value(t.Field(i).Type, depth-1))
				}
			}
		}
	}
	return v
}

type copyCase struct {
	from, to reflect.Value // from is a value, to is a pointer
	opt      copier.Option
}

func genCopyCase(seed int64) copyCase {
	g := typeGen{rand.New(rand.NewSource(seed))}
	srcT := g.structType(2)
	dstT := g.derive(srcT, 2)
	switch g.r.Intn(6) {
	case 0:
		srcT, dstT = reflect.SliceOf(srcT), reflect.SliceOf(dstT)
	case 1:
		srcT, dstT = reflect.SliceOf(reflect.PointerTo(srcT)), reflect.SliceOf(dstT)
	case 2:
		dstT = reflect.SliceOf(reflect.PointerTo(dstT))
	case 3:
		srcT, dstT = reflect.MapOf(reflect.TypeFor[string](), srcT), reflect.MapOf(reflect.TypeFor[string](), reflect.PointerTo(dstT))
	}
	c := copyCase{from: g.value(srcT, 4), to: reflect.New(dstT)}
	if g.r.Intn(3) == 0 {
		c.to.Elem().Set(g.value(dstT, 4))
	}
	c.opt = copier.Option{
		IgnoreEmpty:   g.r.Intn(3) == 0,
		CaseSensitive: g.r.Intn(3) == 0,
		DeepCopy:      g.r.Intn(2) == 0,
	}
	if g.r.Intn(5) == 0 {
		c.opt.Must, c.opt.NoPanic = true, true
	}
	return c
}

// runCopyCase runs one generated case, recovering a panic so callers can compare outcomes.
func runCopyCase(c copyCase, from any) (panicked any, err error) {
	defer func() { panicked = recover() }()
	return nil, copier.CopyWithOption(c.to.Interface(), from, c.opt)
}
