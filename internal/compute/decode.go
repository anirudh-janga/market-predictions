package compute

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

// decode reads an output. Unlike the standard library it refuses unknown, missing and null
// fields, because a missing number would otherwise pass as zero.
func decode(raw []byte, out any) error {
	if err := matches(raw, reflect.TypeOf(out).Elem(), "output"); err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func matches(raw json.RawMessage, t reflect.Type, where string) error {
	if len(raw) == 0 || string(raw) == "null" {
		return fmt.Errorf("%s is missing", where)
	}
	switch t.Kind() {
	case reflect.Struct:
		return matchesStruct(raw, t, where)
	case reflect.Slice:
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		for i, item := range items {
			if err := matches(item, t.Elem(), fmt.Sprintf("%s[%d]", where, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

func matchesStruct(raw json.RawMessage, t reflect.Type, where string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("%s: %w", where, err)
	}
	for i := range t.NumField() {
		name := t.Field(i).Tag.Get("json")
		if err := matches(fields[name], t.Field(i).Type, where+"."+name); err != nil {
			return err
		}
		delete(fields, name)
	}
	var unknown []error
	for name := range fields {
		unknown = append(unknown, fmt.Errorf("%s.%s is unknown", where, name))
	}
	return errors.Join(unknown...)
}

// withoutNil returns a copy of an input in which slices that are nil are empty instead,
// because nil would be sent as null.
func withoutNil(input any) any {
	if reflect.TypeOf(input).Kind() != reflect.Struct {
		return input
	}
	clone := reflect.New(reflect.TypeOf(input)).Elem()
	clone.Set(reflect.ValueOf(input))
	for i := range clone.NumField() {
		if f := clone.Field(i); f.Kind() == reflect.Slice && f.IsNil() {
			f.Set(reflect.MakeSlice(f.Type(), 0, 0))
		}
	}
	return clone.Interface()
}
