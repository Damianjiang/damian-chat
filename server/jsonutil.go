package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"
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

// 结构体字段名只与类型有关，缓存元数据避免每次响应都重新读 tag、做字符串切分。
type camelField struct {
	name  string
	index int
}

var camelFieldCache sync.Map // reflect.Type -> []camelField

func camelFields(rt reflect.Type) []camelField {
	if v, ok := camelFieldCache.Load(rt); ok {
		return v.([]camelField)
	}
	fields := make([]camelField, 0, rt.NumField())
	for i := 0; i < rt.NumField(); i++ {
		f := rt.Field(i)
		if f.PkgPath != "" || f.Tag.Get("json") == "-" || f.Type.Kind() == reflect.Func {
			continue
		}
		name := ""
		if tag := f.Tag.Get("json"); tag != "" {
			name = strings.Split(tag, ",")[0]
		}
		if name == "" {
			name = lowerFirst(f.Name)
		}
		fields = append(fields, camelField{name: name, index: i})
	}
	camelFieldCache.Store(rt, fields)
	return fields
}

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
		fields := camelFields(rv.Type())
		out := make(map[string]any, len(fields))
		for _, f := range fields {
			out[f.name] = camelizeValue(rv.Field(f.index))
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
