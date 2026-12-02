package copier_test

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func TestRandomizedNoPanic(t *testing.T) {
	n := 3000
	if testing.Short() {
		n = 300
	}
	for seed := range int64(n) {
		if msg := checkCopyCase(seed); msg != "" {
			t.Errorf("seed %d: %s", seed, msg)
		}
	}
}

func FuzzCopy(f *testing.F) {
	for seed := range int64(16) {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, seed int64) {
		if msg := checkCopyCase(seed); msg != "" {
			t.Fatal(msg)
		}
	})
}

// checkCopyCase copies a generated case and describes any panic or source mutation.
func checkCopyCase(seed int64) string {
	c := genCopyCase(seed)
	before := deepClone(c.from)
	if p, _ := runCopyCase(c, c.from.Addr().Interface()); p != nil {
		return fmt.Sprintf("panic %v\nfrom %s\nto   %s\nopt %+v", p, c.from.Type(), c.to.Type().Elem(), c.opt)
	}
	if !reflect.DeepEqual(before.Interface(), c.from.Interface()) {
		return fmt.Sprintf("source was mutated\nfrom %s", c.from.Type())
	}
	return ""
}

// deepClone copies v through fresh allocations so later mutation checks can't alias.
func deepClone(v reflect.Value) reflect.Value {
	out := reflect.New(v.Type()).Elem()
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			out.Set(deepClone(v.Elem()).Addr())
		}
	case reflect.Slice:
		if !v.IsNil() {
			s := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
			for i := 0; i < v.Len(); i++ {
				s.Index(i).Set(deepClone(v.Index(i)))
			}
			out.Set(s)
		}
	case reflect.Map:
		if !v.IsNil() {
			m := reflect.MakeMapWithSize(v.Type(), v.Len())
			iter := v.MapRange()
			for iter.Next() {
				m.SetMapIndex(iter.Key(), deepClone(iter.Value()))
			}
			out.Set(m)
		}
	case reflect.Struct:
		out.Set(v)
		for i := 0; i < v.NumField(); i++ {
			if out.Field(i).CanSet() {
				out.Field(i).Set(deepClone(v.Field(i)))
			}
		}
	default:
		out.Set(v)
	}
	return out
}

func TestConcurrentCopiesSharePlans(t *testing.T) {
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for seed := int64(0); seed < 200; seed++ {
				c := genCopyCase(seed*8 + int64(g)%3)
				_, _ = runCopyCase(c, c.from.Addr().Interface())
			}
		}()
	}
	wg.Wait()
}
