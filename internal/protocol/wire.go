package protocol

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strconv"
	"unicode/utf8"
)

func marshalTyped(typ string, value any) ([]byte, error) {
	return marshalWithKey("type", typ, value)
}

func marshalEvent(kind string, value any) ([]byte, error) {
	return marshalWithKey("kind", kind, value)
}

func marshalWithKey(key, value string, payload any) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	quotedKey := strconv.Quote(key)
	quotedValue := strconv.Quote(value)
	if bytes.Equal(raw, []byte("{}")) {
		return []byte(`{` + quotedKey + `:` + quotedValue + `}`), nil
	}
	if len(raw) == 0 || raw[0] != '{' {
		return nil, fmt.Errorf("protocol: cannot encode %s as object", value)
	}
	out := make([]byte, 0, len(raw)+len(key)+len(value)+8)
	out = append(out, '{')
	out = append(out, quotedKey...)
	out = append(out, ':')
	out = append(out, quotedValue...)
	out = append(out, ',')
	out = append(out, raw[1:]...)
	return out, nil
}

func decodeObject(data []byte) (map[string]jsontext.Value, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, protocolError(CodeProtocolError, "message must be a JSON object")
	}
	var obj map[string]jsontext.Value
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return nil, protocolError(CodeProtocolError, "invalid JSON: %v", err)
	}
	if obj == nil {
		return nil, protocolError(CodeProtocolError, "message must be a JSON object")
	}
	return obj, nil
}

func decodeObjectRaw(raw jsontext.Value, code ErrorCode, name string) (map[string]jsontext.Value, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, protocolError(code, "%s must be a JSON object", name)
	}
	var obj map[string]jsontext.Value
	if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
		return nil, protocolError(code, "%s must be a JSON object", name)
	}
	return obj, nil
}

func decodeStringRaw(raw jsontext.Value) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '"' {
		return "", fmt.Errorf("not a string")
	}
	var value string
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return "", err
	}
	return value, nil
}

func decodeIntRaw(raw jsontext.Value) (int, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] == 'n' || trimmed[0] == '"' || trimmed[0] == '{' || trimmed[0] == '[' || trimmed[0] == 't' || trimmed[0] == 'f' {
		return 0, fmt.Errorf("not an integer")
	}
	var value int
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return 0, err
	}
	return value, nil
}

func decodeBoolRaw(raw jsontext.Value) (bool, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || (trimmed[0] != 't' && trimmed[0] != 'f') {
		return false, fmt.Errorf("not a boolean")
	}
	var value bool
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return false, err
	}
	return value, nil
}

func requiredString(obj map[string]jsontext.Value, key string) (string, error) {
	raw, ok := obj[key]
	if !ok {
		return "", protocolError(CodeProtocolError, "missing required field %q", key)
	}
	value, err := decodeStringRaw(raw)
	if err != nil {
		return "", protocolError(CodeProtocolError, "field %q must be a string", key)
	}
	return value, nil
}

func optionalString(obj map[string]jsontext.Value, key string) (string, error) {
	raw, ok := obj[key]
	if !ok {
		return "", nil
	}
	value, err := decodeStringRaw(raw)
	if err != nil {
		return "", protocolError(CodeProtocolError, "field %q must be a string", key)
	}
	return value, nil
}

func requiredInt(obj map[string]jsontext.Value, key string) (int, error) {
	raw, ok := obj[key]
	if !ok {
		return 0, protocolError(CodeProtocolError, "missing required field %q", key)
	}
	value, err := decodeIntRaw(raw)
	if err != nil {
		return 0, protocolError(CodeProtocolError, "field %q must be an integer", key)
	}
	return value, nil
}

func optionalIntPtr(obj map[string]jsontext.Value, key string) (*int, error) {
	raw, ok := obj[key]
	if !ok {
		return nil, nil
	}
	value, err := decodeIntRaw(raw)
	if err != nil {
		return nil, protocolError(CodeProtocolError, "field %q must be an integer", key)
	}
	return &value, nil
}

func requiredNullableIntPtr(obj map[string]jsontext.Value, key string) (*int, error) {
	raw, ok := obj[key]
	if !ok {
		return nil, protocolError(CodeProtocolError, "missing required field %q", key)
	}
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	value, err := decodeIntRaw(trimmed)
	if err != nil {
		return nil, protocolError(CodeProtocolError, "field %q must be an integer or null", key)
	}
	return &value, nil
}

func optionalID(obj map[string]jsontext.Value) (string, error) {
	raw, ok := obj["id"]
	if !ok {
		return "", nil
	}
	id, err := decodeStringRaw(raw)
	if err != nil {
		return "", protocolError(CodeProtocolError, "field \"id\" must be a string")
	}
	length := utf8.RuneCountInString(id)
	if length < 1 || length > 64 {
		return "", protocolError(CodeProtocolError, "field \"id\" must contain 1 to 64 characters")
	}
	return id, nil
}

func requireKeys(obj map[string]jsontext.Value, keys ...string) error {
	for _, key := range keys {
		if _, ok := obj[key]; !ok {
			return protocolError(CodeProtocolError, "missing required field %q", key)
		}
	}
	return nil
}

func decodeArrayRaw(raw jsontext.Value, code ErrorCode, name string, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return protocolError(code, "%s must be an array", name)
	}
	if err := json.Unmarshal(trimmed, dst); err != nil {
		return protocolError(code, "%s is invalid", name)
	}
	return nil
}
