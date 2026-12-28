package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
)

// object is a JSON object that keeps its keys' order and any key the app
// doesn't know, so saving a project file changes only what the app changed.
type object struct {
	keys   []string
	values map[string]json.RawMessage
}

func (o *object) UnmarshalJSON(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	start, err := dec.Token()
	if err != nil {
		return err
	}
	if start != json.Delim('{') {
		return errors.New("expected a JSON object")
	}
	*o = object{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return err
		}
		o.put(key.(string), value) // an object's keys are always strings
	}
	return nil
}

func (o object) MarshalJSON() ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, key := range o.keys {
		if i > 0 {
			out.WriteByte(',')
		}
		name, err := encode(key)
		if err != nil {
			return nil, err
		}
		out.Write(name)
		out.WriteByte(':')
		out.Write(o.values[key])
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

func (o *object) put(key string, value json.RawMessage) {
	if o.values == nil {
		o.values = map[string]json.RawMessage{}
	}
	if _, found := o.values[key]; !found {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// set stores value, or removes the key when value is "".
func (o *object) set(key string, value any) error {
	if value == "" {
		delete(o.values, key)
		o.keys = slices.DeleteFunc(o.keys, func(k string) bool { return k == key })
		return nil
	}
	raw, err := encode(value)
	if err != nil {
		return err
	}
	o.put(key, raw)
	return nil
}

// get reads key into target, leaving it alone when the key is missing.
func (o object) get(key string, target any) error {
	raw, found := o.values[key]
	if !found {
		return nil
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return errors.New(`"` + key + `" has the wrong kind of value`)
	}
	return nil
}

func (o object) clone() object {
	out := object{}
	for _, key := range o.keys {
		out.put(key, o.values[key])
	}
	return out
}

// encode is json.Marshal without turning & < > into escapes, which would make
// names hard to read in the file.
func encode(value any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(out.Bytes()), nil
}
