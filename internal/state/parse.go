package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"

	"github.com/rfizzle/cairn/internal/hash"
)

// Error is a state file that cannot be used, in the form file:line: key: message.
type Error struct {
	File string
	Line int    // 0 when the line is not known
	Key  string // dotted path of the offending key, empty when there is none
	Msg  string
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.File)
	if e.Line > 0 {
		fmt.Fprintf(&b, ":%d", e.Line)
	}
	b.WriteString(": ")
	if e.Key != "" {
		b.WriteString(e.Key)
		b.WriteString(": ")
	}
	b.WriteString(e.Msg)
	return b.String()
}

// Parse reads one state file's bytes. file names it in errors. A key the
// format does not define, a value of the wrong type, a syntax error, a missing
// hash_version and a hash_version newer than this binary's are all errors; a
// hash_version older than this binary's is not, and the caller treats every
// stored hash in such a file as unknown.
func Parse(file string, b []byte) (*Doc, error) {
	if err := check(file, b); err != nil {
		return nil, err
	}
	var d Doc
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, &Error{File: file, Msg: strings.TrimPrefix(err.Error(), "json: ")}
	}
	switch {
	case d.HashVersion == 0:
		return nil, &Error{File: file, Key: "hash_version", Msg: "missing or zero"}
	case d.HashVersion > hash.HashVersion:
		return nil, &Error{File: file, Key: "hash_version", Msg: fmt.Sprintf(
			"written by a newer cairn (hash_version %d; this binary reads up to %d)", d.HashVersion, hash.HashVersion)}
	}
	return &d, nil
}

type kind int

const (
	kString kind = iota + 1
	kInt
	kObject
	kArray
)

func (k kind) String() string {
	return [...]string{"", "a string", "an integer", "an object", "an array"}[k]
}

// shape is what a state file may hold at one position, built from the types'
// json tags so the types are the one definition of the format.
type shape struct {
	kind   kind
	fields map[string]*shape // keys an object may have
	elem   *shape            // shape of every other key of an object, or of array elements
}

var barsType = reflect.TypeOf(Bars{})

func shapeOf(t reflect.Type) *shape {
	switch {
	case t == barsType:
		return &shape{kind: kObject, fields: map[string]*shape{"met": {kind: kString}}, elem: shapeOf(reflect.TypeOf(Attestation{}))}
	case t.Kind() == reflect.Pointer:
		return shapeOf(t.Elem())
	case t.Kind() == reflect.String:
		return &shape{kind: kString}
	case t.Kind() == reflect.Int:
		return &shape{kind: kInt}
	case t.Kind() == reflect.Map:
		return &shape{kind: kObject, elem: shapeOf(t.Elem())}
	case t.Kind() == reflect.Slice:
		return &shape{kind: kArray, elem: shapeOf(t.Elem())}
	case t.Kind() == reflect.Struct:
		s := &shape{kind: kObject, fields: map[string]*shape{}}
		for i := range t.NumField() {
			f := t.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "" || name == "-" {
				continue
			}
			s.fields[name] = shapeOf(f.Type)
		}
		return s
	}
	panic("state: no shape for " + t.String())
}

var docShape = shapeOf(reflect.TypeOf(Doc{}))

type walker struct {
	file string
	src  []byte
	dec  *json.Decoder
}

// check walks the file's tokens against docShape and reports the first defect
// with its line, which json.Unmarshal cannot do for an unknown key.
func check(file string, src []byte) error {
	w := &walker{file: file, src: src, dec: json.NewDecoder(bytes.NewReader(src))}
	w.dec.UseNumber()
	if len(bytes.TrimSpace(src)) == 0 {
		return &Error{File: file, Msg: "empty file"}
	}
	if err := w.value(docShape, ""); err != nil {
		return err
	}
	if _, err := w.dec.Token(); !errors.Is(err, io.EOF) {
		return w.at(w.dec.InputOffset(), "", "unexpected data after the top-level object")
	}
	return nil
}

func (w *walker) at(off int64, key, msg string) error {
	line := 1 + bytes.Count(w.src[:min(int(off), len(w.src))], []byte("\n"))
	return &Error{File: w.file, Line: line, Key: key, Msg: msg}
}

func (w *walker) syntax(err error) error {
	var se *json.SyntaxError
	if errors.As(err, &se) {
		return w.at(se.Offset, "", se.Error())
	}
	return w.at(int64(len(w.src)), "", "unexpected end of file")
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func (w *walker) value(sh *shape, path string) error {
	tok, err := w.dec.Token()
	if err != nil {
		return w.syntax(err)
	}
	wrong := func() error {
		return w.at(w.dec.InputOffset(), path, "expected "+sh.kind.String())
	}
	switch t := tok.(type) {
	case nil:
		return nil
	case string:
		if sh.kind != kString {
			return wrong()
		}
	case json.Number:
		if _, err := strconv.Atoi(t.String()); sh.kind != kInt || err != nil {
			return wrong()
		}
	case bool:
		return wrong()
	case json.Delim:
		if t == '{' {
			return w.object(sh, path)
		}
		return w.array(sh, path)
	}
	return nil
}

func (w *walker) object(sh *shape, path string) error {
	if sh.kind != kObject {
		return w.at(w.dec.InputOffset(), path, "expected "+sh.kind.String())
	}
	for w.dec.More() {
		tok, err := w.dec.Token()
		if err != nil {
			return w.syntax(err)
		}
		key := tok.(string)
		off := w.dec.InputOffset()
		child := sh.fields[key]
		if child == nil {
			child = sh.elem
		}
		if child == nil {
			return w.at(off, join(path, key), "unknown key")
		}
		if err := w.value(child, join(path, key)); err != nil {
			return err
		}
	}
	_, err := w.dec.Token() // the closing brace
	if err != nil {
		return w.syntax(err)
	}
	return nil
}

func (w *walker) array(sh *shape, path string) error {
	if sh.kind != kArray {
		return w.at(w.dec.InputOffset(), path, "expected "+sh.kind.String())
	}
	for i := 0; w.dec.More(); i++ {
		if err := w.value(sh.elem, path+"["+strconv.Itoa(i)+"]"); err != nil {
			return err
		}
	}
	_, err := w.dec.Token() // the closing bracket
	if err != nil {
		return w.syntax(err)
	}
	return nil
}
