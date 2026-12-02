package copier

import "reflect"

// Some default converter types for a nicer syntax
const (
	String  string  = ""
	Bool    bool    = false
	Int     int     = 0
	Float32 float32 = 0
	Float64 float64 = 0
)

// Option sets copy options
type Option struct {
	// setting this value to true will ignore copying zero values of all the fields, including bools, as well as a
	// struct having all it's fields set to their zero values respectively (see IsZero() in reflect/value.go)
	IgnoreEmpty   bool
	CaseSensitive bool
	DeepCopy      bool
	Converters    []TypeConverter
	// Custom field name mappings to copy values with different names in `fromValue` and `toValue` types.
	// Examples can be found in `copier_field_name_mapping_test.go`.
	FieldNameMapping []FieldNameMapping
	// When set to true, all fields will be treated as if they have the "must" tag
	Must bool
	// When set to true, all fields will be treated as if they have the "nopanic" tag, so a
	// field that must be copied (through Must or a "must" tag) returns an error instead of panicking.
	NoPanic bool
}

type TypeConverter struct {
	SrcType any
	DstType any
	Fn      func(src any) (dst any, err error)
}

type FieldNameMapping struct {
	SrcType any
	DstType any
	Mapping map[string]string
}

type converterPair struct {
	SrcType reflect.Type
	DstType reflect.Type
}

func (opt Option) converters() map[converterPair]TypeConverter {
	if len(opt.Converters) == 0 {
		return nil
	}
	converters := make(map[converterPair]TypeConverter, len(opt.Converters))
	for _, c := range opt.Converters {
		converters[converterPair{SrcType: reflect.TypeOf(c.SrcType), DstType: reflect.TypeOf(c.DstType)}] = c
	}
	return converters
}

func (opt Option) fieldNameMapping() map[converterPair]map[string]string {
	if len(opt.FieldNameMapping) == 0 {
		return nil
	}
	mapping := make(map[converterPair]map[string]string, len(opt.FieldNameMapping))
	for _, m := range opt.FieldNameMapping {
		mapping[converterPair{SrcType: reflect.TypeOf(m.SrcType), DstType: reflect.TypeOf(m.DstType)}] = m.Mapping
	}
	return mapping
}
