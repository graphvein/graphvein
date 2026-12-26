package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// uniqueValue decodes one JSON value with its numbers as written, and avoids
// silently interpreting an ambiguous duplicate property.
func uniqueValue(data []byte) (any, error) {
	if !json.Valid(data) {
		return nil, fmt.Errorf("invalid JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := walkJSON(decoder)
	if err != nil {
		if _, ok := err.(duplicateKey); ok {
			return nil, fmt.Errorf("invalid JSON object: %w", err)
		}
		return nil, fmt.Errorf("invalid JSON object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("invalid JSON object")
	}
	return value, nil
}

type duplicateKey string

func (k duplicateKey) Error() string { return fmt.Sprintf("duplicate key %q", string(k)) }

func walkJSON(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return token, nil
	}
	var value any
	if delimiter == '{' {
		object := map[string]any{}
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok {
				return nil, fmt.Errorf("expected object key")
			}
			if _, ok := object[name]; ok {
				return nil, duplicateKey(name)
			}
			if object[name], err = walkJSON(decoder); err != nil {
				return nil, err
			}
		}
		value = object
	} else if delimiter == '[' {
		list := []any{}
		for decoder.More() {
			item, err := walkJSON(decoder)
			if err != nil {
				return nil, err
			}
			list = append(list, item)
		}
		value = list
	} else {
		return nil, fmt.Errorf("unexpected delimiter")
	}
	_, err = decoder.Token()
	return value, err
}
