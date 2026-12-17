package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"
)

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

var timeType = reflect.TypeOf(time.Time{})
var ownTimeType = reflect.TypeOf(Time{})

func camelize(v any) any {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	return camelizeValue(rv)
}

func camelizeValue(rv reflect.Value) any {
	if !rv.IsValid() {
		return nil
	}
	for rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	if rv.Type() == ownTimeType {
		return rv.Interface()
	}
	if rv.Type() == timeType {
		t := rv.Interface().(time.Time)
		return t.UTC().Format("2006-01-02T15:04:05.999999999Z07:00")
	}
	switch rv.Kind() {
	case reflect.Struct:
		out := make(map[string]any, rv.NumField())
		rt := rv.Type()
		for i := 0; i < rv.NumField(); i++ {
			f := rt.Field(i)
			if f.PkgPath != "" {
				continue
			}
			tag := f.Tag.Get("json")
			if tag == "-" {
				continue
			}
			name := ""
			if tag != "" {
				name = strings.Split(tag, ",")[0]
			}
			if name == "" {
				name = lowerFirst(f.Name)
			}
			val := rv.Field(i)
			if val.Kind() == reflect.Func {
				continue
			}
			out[name] = camelizeValue(val)
		}
		return out
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() == reflect.Uint8 {
			return rv.Interface()
		}
		n := rv.Len()
		arr := make([]any, n)
		for i := 0; i < n; i++ {
			arr[i] = camelizeValue(rv.Index(i))
		}
		return arr
	case reflect.Map:
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			k := iter.Key()
			var ks string
			if k.Kind() == reflect.String {
				ks = k.String()
			} else {
				kb, _ := json.Marshal(k.Interface())
				ks = string(kb)
			}
			out[ks] = camelizeValue(iter.Value())
		}
		return out
	default:
		return rv.Interface()
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	var body []byte
	if v == nil {
		body = []byte("null")
	} else if b, ok := v.([]byte); ok && status == 0 {
		body = b
	} else {
		lang := writerLang(w)
		data := camelize(v)
		if m, ok := data.(map[string]any); ok {
			for _, k := range []string{"error", "message"} {
				if s, ok := m[k].(string); ok {
					m[k] = localizeMessage(lang, s)
				}
			}
		}
		if w.Header().Get("Content-Language") == "" {
			w.Header().Set("Content-Language", languageHeaderTag(lang))
		}
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(data); err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":` + strconv.Quote(localizeMessage(lang, "服务器内部错误，请稍后重试")) + `}`))
			return
		}
		body = bytes.TrimRight(buf.Bytes(), "\n")
	}
	if status == 0 {
		status = http.StatusOK
	}
	if ct := w.Header().Get("Content-Type"); ct == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func ok(w http.ResponseWriter, v any) { writeJSON(w, http.StatusOK, v) }

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": localizeMessage(writerLang(w), msg)})
}

func readJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil && err != io.EOF {
		return err
	}
	return nil
}
