// Package copier copies values between structs, slices and maps, matching fields
// and getter/setter methods by name.
package copier

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
)

// Copy copy things
func Copy(toValue any, fromValue any) (err error) {
	return CopyWithOption(toValue, fromValue, Option{})
}

// CopyWithOption copy with option
func CopyWithOption(toValue any, fromValue any, opt Option) (err error) {
	c := copier{opt: opt, converters: opt.converters(), mappings: opt.fieldNameMapping()}
	return c.copy(toValue, fromValue)
}

// CopyTo copies from into a new value of type T. When T is a pointer type, the value
// it points to is allocated.
func CopyTo[T any](from any) (T, error) {
	return CopyToWithOption[T](from, Option{})
}

// CopyToWithOption is CopyTo with options.
func CopyToWithOption[T any](from any, opt Option) (T, error) {
	var to T
	target := any(&to)
	if t := reflect.TypeFor[T](); t.Kind() == reflect.Pointer {
		p := reflect.New(t.Elem())
		reflect.ValueOf(&to).Elem().Set(p)
		target = p.Interface()
	}
	err := CopyWithOption(target, from, opt)
	return to, err
}

// copier carries the per-call state derived from Option through nested copies.
type copier struct {
	opt        Option
	converters map[converterPair]TypeConverter
	mappings   map[converterPair]map[string]string
}

func (c *copier) set(to, from reflect.Value) (bool, error) {
	return set(to, from, c.opt.DeepCopy, c.converters)
}

func (c *copier) copy(toValue any, fromValue any) (err error) {
	from := indirect(reflect.ValueOf(fromValue))
	to := indirect(reflect.ValueOf(toValue))

	if !to.CanAddr() {
		return ErrInvalidCopyDestination
	}
	if !from.IsValid() {
		return ErrInvalidCopyFrom
	}

	fromType, _ := indirectType(from.Type())
	toType, _ := indirectType(to.Type())

	if fromType.Kind() == reflect.Interface {
		fromType = reflect.TypeOf(from.Interface())
	}

	if toType.Kind() == reflect.Interface {
		if to.Kind() == reflect.Interface && to.IsNil() {
			return c.copyIntoNilInterface(to, from)
		}
		// copy into a fresh value of the dynamic type, then store it back
		toType, _ = indirectType(reflect.TypeOf(to.Interface()))
		oldTo := to
		to = reflect.New(reflect.TypeOf(to.Interface())).Elem()
		defer func() {
			oldTo.Set(to)
		}()
	}

	// Just set it if possible to assign for normal types
	if from.Kind() != reflect.Slice && from.Kind() != reflect.Struct && from.Kind() != reflect.Map &&
		(from.Type().AssignableTo(to.Type()) || from.Type().ConvertibleTo(to.Type())) {
		assignOrConvert(to, from)
		return nil
	}

	if from.Kind() != reflect.Slice && fromType.Kind() == reflect.Map && toType.Kind() == reflect.Map {
		return c.copyMap(to, from, fromType, toType)
	}

	if from.Kind() == reflect.Slice && to.Kind() == reflect.Slice {
		if done, err := c.copyConvertibleSlice(to, from, fromType, toType); done {
			return err
		}
	}

	if fromType.Kind() != reflect.Struct || toType.Kind() != reflect.Struct {
		// skip not supported type
		return nil
	}

	if len(c.converters) > 0 {
		if ok, e := c.set(to, from); e == nil && ok {
			return nil
		}
	}

	return c.copyStructs(to, from, fromType, toType)
}

func (c *copier) copyMap(to, from reflect.Value, fromType, toType reflect.Type) error {
	if !fromType.Key().ConvertibleTo(toType.Key()) {
		return ErrMapKeyNotMatch
	}

	if to.IsNil() {
		to.Set(reflect.MakeMapWithSize(toType, from.Len()))
	}

	elemType := toType.Elem()
	if elemType.Kind() != reflect.Slice {
		elemType, _ = indirectType(elemType)
	}
	// SetMapIndex copies key and value, so the buffers can be reused unless the map
	// stores pointers to them.
	storesPtr := elemType != toType.Elem()
	toKey := indirect(reflect.New(toType.Key()))
	var toValue reflect.Value
	if !storesPtr {
		toValue = reflect.New(elemType).Elem()
	}

	iter := from.MapRange()
	for iter.Next() {
		k, v := iter.Key(), iter.Value()
		toKey.SetZero()
		isSet, err := c.set(toKey, k)
		if err != nil {
			return wrapPath(keySegment(k), err)
		}
		if !isSet {
			return fmt.Errorf("%w map, old key: %v, new key: %v", ErrNotSupported, k.Type(), toType.Key())
		}

		if storesPtr {
			toValue = reflect.New(elemType).Elem()
		} else {
			toValue.SetZero()
		}
		isSet, err = c.set(toValue, v)
		if err != nil {
			return wrapPath(keySegment(k), err)
		}
		if !isSet {
			if err = c.copy(toValue.Addr().Interface(), v.Interface()); err != nil {
				return wrapPath(keySegment(k), err)
			}
		}

		stored := toValue
		for t := elemType; t != toType.Elem(); t = reflect.PointerTo(t) {
			stored = stored.Addr()
		}
		to.SetMapIndex(toKey, stored)
	}
	return nil
}

// copyConvertibleSlice copies slices element by element when the element types convert
// directly or through a converter. done=false leaves struct elements to copyStructs.
func (c *copier) copyConvertibleSlice(to, from reflect.Value, fromType, toType reflect.Type) (done bool, err error) {
	if from.IsNil() && to.IsNil() {
		return true, nil
	}
	if to.IsNil() {
		to.Set(reflect.MakeSlice(reflect.SliceOf(to.Type().Elem()), from.Len(), from.Cap()))
	}
	elemByConverter := (fromType.Kind() != reflect.Struct || toType.Kind() != reflect.Struct) &&
		hasConverter(c.converters, from.Type().Elem(), to.Type().Elem())
	if !fromType.ConvertibleTo(toType) && !elemByConverter {
		return false, nil
	}

	for i := range from.Len() {
		if to.Len() < i+1 {
			to.Set(reflect.Append(to, reflect.New(to.Type().Elem()).Elem()))
		}
		isSet, err := c.set(to.Index(i), from.Index(i))
		if err != nil {
			return true, wrapPath(indexSegment(i), err)
		}
		if !isSet {
			if err := c.copy(to.Index(i).Addr().Interface(), from.Index(i).Interface()); !isSkippableElemErr(err) {
				return true, wrapPath(indexSegment(i), err)
			}
		}
	}
	if to.Len() > from.Len() {
		to.SetLen(from.Len())
	}
	return true, nil
}

// copyStructs copies struct to struct, struct to slice of structs or slice to slice.
func (c *copier) copyStructs(to, from reflect.Value, fromType, toType reflect.Type) error {
	isSlice := from.Kind() == reflect.Slice || to.Kind() == reflect.Slice
	amount := 1
	if from.Kind() == reflect.Slice {
		amount = from.Len()
	}

	mapping := c.mappings[converterPair{SrcType: fromType, DstType: toType}]
	plan := getPlan(fromType, toType, c.opt, mapping)

	var mustErr error
	for i := range amount {
		var dest, source reflect.Value
		if isSlice {
			if from.Kind() == reflect.Slice {
				source = indirect(from.Index(i))
			} else {
				source = indirect(from)
			}
			dest = reflect.New(toType).Elem()
		} else {
			source = indirect(from)
			dest = indirect(to)
		}

		if len(c.converters) > 0 {
			if ok, e := c.set(dest, source); e == nil && ok {
				if isSlice {
					if to.Kind() == reflect.Slice {
						storeElem(to, i, dest)
					}
				} else {
					to.Set(dest)
				}
				continue
			}
		}

		elemErr, err := c.copyStruct(dest, source, plan)
		if err != nil {
			if from.Kind() == reflect.Slice {
				err = wrapPath(indexSegment(i), err)
			}
			return err
		}
		if elemErr != nil && mustErr == nil {
			mustErr = elemErr
			if from.Kind() == reflect.Slice {
				mustErr = wrapPath(indexSegment(i), elemErr)
			}
		}

		if isSlice && to.Kind() == reflect.Slice {
			if err := c.storeSliceElem(to, i, dest); err != nil {
				return wrapPath(indexSegment(i), err)
			}
		}
	}
	return mustErr
}

func storeElem(to reflect.Value, i int, dest reflect.Value) {
	elem := dest
	if to.Type().Elem().Kind() == reflect.Pointer {
		elem = dest.Addr()
	}
	if to.Len() < i+1 {
		to.Set(reflect.Append(to, elem))
	} else {
		to.Index(i).Set(elem)
	}
}

func indexSegment(i int) string { return "[" + strconv.Itoa(i) + "]" }

func keySegment(k reflect.Value) string { return fmt.Sprintf("[%v]", k) }

func (c *copier) storeSliceElem(to reflect.Value, i int, dest reflect.Value) error {
	elemType := to.Type().Elem()
	var v reflect.Value
	switch {
	case dest.Addr().Type().AssignableTo(elemType):
		v = dest.Addr()
	case dest.Type().AssignableTo(elemType):
		v = dest
	default:
		return nil
	}
	if to.Len() < i+1 {
		to.Set(reflect.Append(to, v))
		return nil
	}
	isSet, err := c.set(to.Index(i), v)
	if err != nil {
		return err
	}
	if !isSet {
		if err := c.copy(to.Index(i).Addr().Interface(), v.Interface()); !isSkippableElemErr(err) {
			return err
		}
	}
	return nil
}

// copyStruct copies one struct value field by field following plan. A failed must-check
// is returned as mustErr rather than err, so the remaining slice elements still copy.
func (c *copier) copyStruct(dest, source reflect.Value, plan *structPlan) (mustErr, err error) {
	if plan.destErr != nil {
		return nil, plan.destErr
	}

	flags := plan.flags
	if plan.hasMust {
		flags = append([]uint8(nil), plan.flags...)
	}
	flagOf := func(i int) uint8 {
		if i < 0 {
			return 0
		}
		return flags[i]
	}
	markCopied := func(i int) {
		if plan.hasMust && i >= 0 && flags[i] != 0 {
			flags[i] |= hasCopied
		}
	}

	if source.IsValid() {
		if plan.srcErr != nil {
			return nil, plan.srcErr
		}
		if plan.copyUnexported {
			copyUnexportedStructFields(dest, source)
		}

		var written bitset
	fields:
		for i := range plan.fields {
			st := &plan.fields[i]
			if st.ignore {
				continue
			}
			fromField, err := source.FieldByIndexErr(st.srcIndex)
			if err != nil || shouldIgnore(fromField, flagOf(st.flagIdx), c.opt.IgnoreEmpty) {
				continue
			}

			if st.destIndex == nil {
				c.callSetter(dest, st, fromField)
				continue
			}

			// only initialize parent embedded struct pointers in the path
			for _, parent := range st.ptrParents {
				f := dest.FieldByIndex(parent)
				if !f.IsNil() {
					continue
				}
				if !f.CanSet() {
					continue fields
				}
				f.Set(reflect.New(f.Type().Elem()))
			}

			toField := dest.FieldByIndex(st.destIndex)
			if !toField.CanSet() {
				continue
			}
			// A second source field mapped onto the same dest field must not merge into
			// the first one's value: a shallow-copied slice or map aliases the source.
			if written.has(st.destID) {
				toField.Set(reflect.Zero(toField.Type()))
			}
			isSet, err := c.set(toField, fromField)
			if err != nil {
				return nil, wrapPath(st.destName, err)
			}
			if !isSet {
				if err := c.copy(toField.Addr().Interface(), fromField.Interface()); err != nil {
					return nil, wrapPath(st.destName, err)
				}
			}
			written.add(st.destID)
			markCopied(st.flagIdx)
		}

		for i := range plan.methods {
			ms := &plan.methods[i]
			var getter reflect.Value
			switch {
			case source.CanAddr() && ms.getterPtr >= 0:
				getter = source.Addr().Method(ms.getterPtr)
			case !source.CanAddr() && ms.getterVal >= 0:
				getter = source.Method(ms.getterVal)
			default:
				continue
			}
			toField, err := dest.FieldByIndexErr(ms.destIndex)
			if err != nil || !toField.CanSet() {
				continue
			}
			isSet, err := c.set(toField, getter.Call(nil)[0])
			if err != nil {
				return nil, wrapPath(ms.destName, err)
			}
			if isSet {
				markCopied(ms.flagIdx)
			}
		}
	}

	if plan.hasMust {
		return checkMust(plan, flags), nil
	}
	return nil, nil
}

func (c *copier) callSetter(dest reflect.Value, st *fieldStep, arg reflect.Value) {
	var setter reflect.Value
	switch {
	case dest.CanAddr() && st.setterPtr >= 0:
		setter = dest.Addr().Method(st.setterPtr)
	case !dest.CanAddr() && st.setterVal >= 0:
		setter = dest.Method(st.setterVal)
	default:
		return
	}
	setter.Call([]reflect.Value{arg})
}

// checkMust reports must fields that weren't copied: an error with nopanic, else a panic.
func checkMust(plan *structPlan, flags []uint8) error {
	for _, i := range plan.mustOrder {
		f := flags[i]
		if f&hasCopied != 0 {
			continue
		}
		if f&tagNoPanic != 0 {
			return fmt.Errorf("field %s has must tag but was not copied", plan.names[i])
		}
		panic(fmt.Sprintf("Field %s has must tag but was not copied", plan.names[i]))
	}
	return nil
}

func copyUnexportedStructFields(to, from reflect.Value) {
	// create a shallow copy of 'to' to get all fields
	tmp := reflect.New(to.Type()).Elem()
	tmp.Set(from)

	// revert exported fields
	for i := range to.NumField() {
		if tmp.Field(i).CanSet() {
			tmp.Field(i).Set(to.Field(i))
		}
	}
	to.Set(tmp)
}

func (c *copier) copyIntoNilInterface(to, from reflect.Value) error {
	if !from.Type().AssignableTo(to.Type()) {
		return fmt.Errorf("%w: %v is not assignable to %v", ErrNotSupported, from.Type(), to.Type())
	}
	v := reflect.New(from.Type())
	if err := c.copy(v.Interface(), from.Interface()); err != nil {
		return err
	}
	to.Set(v.Elem())
	return nil
}

// isSkippableElemErr reports whether copying a slice element may fail without
// failing the whole copy: a nil source element just leaves a zero dest element.
func isSkippableElemErr(err error) bool {
	return err == nil || errors.Is(err, ErrInvalidCopyFrom)
}

func hasConverter(converters map[converterPair]TypeConverter, from, to reflect.Type) bool {
	_, ok := converters[converterPair{SrcType: from, DstType: to}]
	return ok
}
