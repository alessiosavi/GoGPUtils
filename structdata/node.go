package structdata

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"iter"
)

// Node is an immutable JSON-LD object. The zero value has no JSON or members.
type Node struct {
	value jsontext.Value
}

// JSON returns a copy of the compact JSON object. Key order, duplicate keys,
// and number literals follow the source, and strings use jsontext formatting.
func (n Node) JSON() json.RawMessage {
	return json.RawMessage(n.value.Clone())
}

// Types returns the string values from the first @type member in source order.
// Non-string values are ignored. The returned slice is owned by the caller.
func (n Node) Types() []string {
	value := n.firstMember("@type")
	switch value.Kind() {
	case '"':
		return []string{stringValue(value)}
	case '[':
		var types []string
		for item := range arrayElements(value) {
			if item.Kind() == '"' {
				types = append(types, stringValue(item))
			}
		}
		return types
	default:
		return nil
	}
}

// ID returns the string value of the first @id member, or an empty string
// if that member is absent or has another type.
func (n Node) ID() string {
	value := n.firstMember("@id")
	if value.Kind() != '"' {
		return ""
	}
	return stringValue(value)
}

// Properties yields decoded member names and copies of their JSON values in
// source order. Each occurrence of a duplicate member is yielded separately.
func (n Node) Properties() iter.Seq2[string, json.RawMessage] {
	return func(yield func(string, json.RawMessage) bool) {
		for name, value := range n.members() {
			if !yield(name, json.RawMessage(value.Clone())) {
				return
			}
		}
	}
}

func (n Node) firstMember(key string) jsontext.Value {
	for name, value := range n.members() {
		if name == key {
			return value
		}
	}
	return nil
}

func stringValue(value jsontext.Value) string {
	var text string
	// Callers only pass validated JSON strings.
	_ = json.Unmarshal(value, &text)
	return text
}

// members and arrayElements walk already validated, formatted JSON. Offsets
// recover stable slices from that JSON since ReadValue only lends its result
// until the next decoder operation.
func (n Node) members() iter.Seq2[string, jsontext.Value] {
	return func(yield func(string, jsontext.Value) bool) {
		if len(n.value) == 0 {
			return
		}
		dec := jsontext.NewDecoder(bytes.NewBuffer(n.value), jsontext.AllowDuplicateNames(true))
		_, _ = dec.ReadToken() // {
		for dec.PeekKind() == '"' {
			token, err := dec.ReadToken()
			if err != nil {
				return
			}
			name := token.String()
			value, err := readValue(dec, n.value)
			if err != nil || !yield(name, value) {
				return
			}
		}
	}
}

func arrayElements(array jsontext.Value) iter.Seq[jsontext.Value] {
	return func(yield func(jsontext.Value) bool) {
		dec := jsontext.NewDecoder(bytes.NewBuffer(array), jsontext.AllowDuplicateNames(true))
		_, _ = dec.ReadToken() // [
		for dec.PeekKind() != ']' {
			value, err := readValue(dec, array)
			if err != nil || !yield(value) {
				return
			}
		}
	}
}

func readValue(dec *jsontext.Decoder, source jsontext.Value) (jsontext.Value, error) {
	value, err := dec.ReadValue()
	if err != nil {
		return nil, err
	}
	end := int(dec.InputOffset())
	return source[end-len(value) : end], nil
}
