package copier

import (
	"reflect"
	"sort"
	"strings"
	"sync"
)

// structPlan is everything about copying one struct type into another that depends only on
// the two types and the options that affect name resolution, so it is computed once per pair.
type structPlan struct {
	srcErr, destErr error

	// flag template for dest fields, indexed by flagIdx; names[i] is the dest field name.
	flags   []uint8
	names   []string
	hasMust bool
	// flag indexes in name order, so the must-check reports deterministically.
	mustOrder []int

	copyUnexported bool
	fields         []fieldStep
	methods        []methodStep
	numDest        int
}

// fieldStep copies one source field into a dest field, or into a dest setter method.
type fieldStep struct {
	flagIdx  int // -1 when the dest field has no flags
	ignore   bool
	srcIndex []int // nil when the source field can't be resolved

	destIndex  []int // nil when no dest field matches; then the setter is tried
	destName   string
	destID     int
	ptrParents [][]int // embedded pointer parents of destIndex, outermost first

	setterPtr, setterVal int // method indexes on *Dest / Dest, -1 if unusable
}

// methodStep copies the result of a source getter method into a dest field.
type methodStep struct {
	flagIdx              int
	getterPtr, getterVal int // method indexes on *Src / Src, -1 if unusable
	destIndex            []int
	destName             string
}

type planKey struct {
	from, to                     reflect.Type
	caseSensitive, must, noPanic bool
}

var planCache sync.Map // planKey -> *structPlan

func getPlan(fromType, toType reflect.Type, opt Option, mapping map[string]string) *structPlan {
	if mapping != nil {
		// mappings are per call and rarely used; don't let them grow the cache
		return buildPlan(fromType, toType, opt, mapping)
	}
	key := planKey{fromType, toType, opt.CaseSensitive, opt.Must, opt.NoPanic}
	if p, ok := planCache.Load(key); ok {
		return p.(*structPlan)
	}
	p, _ := planCache.LoadOrStore(key, buildPlan(fromType, toType, opt, nil))
	return p.(*structPlan)
}

func buildPlan(fromType, toType reflect.Type, opt Option, mapping map[string]string) *structPlan {
	p := &structPlan{}
	flagIdx := map[string]int{}
	var srcNames, destNames tagNames

	toFields := deepFields(toType)
	for _, field := range toFields {
		idx, ok := flagIdx[field.Name]
		if !ok {
			idx = len(p.flags)
			flagIdx[field.Name] = idx
			p.flags = append(p.flags, 0)
			p.names = append(p.names, field.Name)
		}
		if tags := field.Tag.Get("copier"); tags != "" && p.destErr == nil {
			flg, name, err := parseTags(tags)
			if err != nil {
				p.destErr = err
			}
			p.flags[idx] = flg
			if name != "" {
				destNames.add(field.Name, name)
			}
		}
		if opt.Must {
			p.flags[idx] |= tagMust
		}
		if opt.NoPanic {
			p.flags[idx] |= tagNoPanic
		}
	}
	if p.destErr != nil {
		return p
	}

	fromFields := deepFields(fromType)
	for _, field := range fromFields {
		if tags := field.Tag.Get("copier"); tags != "" {
			_, name, err := parseTags(tags)
			if err != nil {
				p.srcErr = err
				break
			}
			if name != "" {
				srcNames.add(field.Name, name)
			}
		}
	}

	for i, f := range p.flags {
		if f&tagMust != 0 {
			p.hasMust = true
			p.mustOrder = append(p.mustOrder, i)
		}
	}
	sort.Slice(p.mustOrder, func(a, b int) bool { return p.names[p.mustOrder[a]] < p.names[p.mustOrder[b]] })

	p.copyUnexported = fromType.AssignableTo(toType) && hasUnexportedField(toType)

	destIDs := map[string]int{}
	destID := func(index []int) int {
		k := indexKey(index)
		id, ok := destIDs[k]
		if !ok {
			id = len(destIDs)
			destIDs[k] = id
		}
		return id
	}
	lookupFlag := func(name string) int {
		if i, ok := flagIdx[name]; ok {
			return i
		}
		return -1
	}

	ptrTo, ptrFrom := reflect.PointerTo(toType), reflect.PointerTo(fromType)
	for _, field := range fromFields {
		srcFieldName, destFieldName := resolveNames(field.Name, srcNames, destNames, mapping)
		dest, found := resolveField(toType, destFieldName, opt.CaseSensitive)
		flagName := destFieldName
		if found {
			flagName = dest.Name
		}
		st := fieldStep{flagIdx: lookupFlag(flagName), destID: -1, setterPtr: -1, setterVal: -1}
		if st.flagIdx >= 0 {
			st.ignore = p.flags[st.flagIdx]&tagIgnore != 0
		}
		src, ok := fromType.FieldByName(srcFieldName)
		if !ok {
			// the field can never be read, so the step would never do anything
			continue
		}
		st.srcIndex = src.Index
		if found {
			st.destIndex = dest.Index
			st.destName = dest.Name
			st.destID = destID(dest.Index)
			for n := 1; n < len(dest.Index); n++ {
				if toType.FieldByIndex(dest.Index[:n]).Type.Kind() == reflect.Pointer {
					st.ptrParents = append(st.ptrParents, dest.Index[:n])
				}
			}
		} else {
			st.setterPtr = setterIndex(ptrTo, destFieldName, src.Type)
			st.setterVal = setterIndex(toType, destFieldName, src.Type)
		}
		p.fields = append(p.fields, st)
	}

	for _, field := range toFields {
		srcFieldName, destFieldName := resolveNames(field.Name, srcNames, destNames, mapping)
		ms := methodStep{
			flagIdx:   lookupFlag(field.Name),
			getterPtr: getterIndex(ptrFrom, srcFieldName),
			getterVal: getterIndex(fromType, srcFieldName),
		}
		if ms.getterPtr < 0 && ms.getterVal < 0 {
			continue
		}
		dest, found := resolveField(toType, destFieldName, opt.CaseSensitive)
		if !found {
			continue
		}
		ms.destIndex = dest.Index
		ms.destName = dest.Name
		p.methods = append(p.methods, ms)
	}
	p.numDest = len(destIDs)
	return p
}

// resolveField finds the dest field a name refers to. Case-insensitive lookup prefers
// an exact match, then the first exported field that matches ignoring case.
func resolveField(t reflect.Type, name string, caseSensitive bool) (reflect.StructField, bool) {
	if f, ok := t.FieldByName(name); ok || caseSensitive {
		return f, ok
	}
	var first *reflect.StructField
	for _, f := range reflect.VisibleFields(t) {
		if !strings.EqualFold(f.Name, name) {
			continue
		}
		if f.IsExported() {
			return f, true
		}
		if first == nil {
			first = &f
		}
	}
	if first != nil {
		return *first, true
	}
	return reflect.StructField{}, false
}

// setterIndex returns the index of method name on t if it takes exactly one argument
// that arg is assignable to, else -1.
func setterIndex(t reflect.Type, name string, arg reflect.Type) int {
	m, ok := t.MethodByName(name)
	if !ok || m.Type.NumIn() != 2 || !arg.AssignableTo(m.Type.In(1)) {
		return -1
	}
	return m.Index
}

// getterIndex returns the index of method name on t if it takes no arguments and
// returns exactly one value, else -1.
func getterIndex(t reflect.Type, name string) int {
	m, ok := t.MethodByName(name)
	if !ok || m.Type.NumIn() != 1 || m.Type.NumOut() != 1 {
		return -1
	}
	return m.Index
}

func hasUnexportedField(t reflect.Type) bool {
	for field := range t.Fields() {
		if !field.IsExported() {
			return true
		}
	}
	return false
}

func indexKey(index []int) string {
	var b strings.Builder
	for _, i := range index {
		b.WriteByte(byte(i))
		b.WriteByte(byte(i >> 8))
	}
	return b.String()
}

// deepFields lists the exported fields of t, followed in place by the fields promoted
// from each exported embedded field.
func deepFields(t reflect.Type) []reflect.StructField {
	t, _ = indirectType(t)
	if t.Kind() != reflect.Struct {
		return nil
	}
	fields := make([]reflect.StructField, 0, t.NumField())
	for v := range t.Fields() {
		v := v
		if v.PkgPath == "" {
			fields = append(fields, v)
			if v.Anonymous {
				fields = append(fields, deepFields(v.Type)...)
			}
		}
	}
	return fields
}

// bitset is a set of small ints that avoids allocating for the first 64.
type bitset struct {
	small uint64
	big   []uint64
}

func (b *bitset) has(i int) bool {
	if i < 64 {
		return b.small&(1<<uint(i)) != 0
	}
	i -= 64
	return i/64 < len(b.big) && b.big[i/64]&(1<<uint(i%64)) != 0
}

func (b *bitset) add(i int) {
	if i < 64 {
		b.small |= 1 << uint(i)
		return
	}
	i -= 64
	for len(b.big) <= i/64 {
		b.big = append(b.big, 0)
	}
	b.big[i/64] |= 1 << uint(i%64)
}
