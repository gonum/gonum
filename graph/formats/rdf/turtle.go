// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rdf

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

const (
	iriRDFType  = "<http://www.w3.org/1999/02/22-rdf-syntax-ns#type>"
	iriRDFFirst = "<http://www.w3.org/1999/02/22-rdf-syntax-ns#first>"
	iriRDFRest  = "<http://www.w3.org/1999/02/22-rdf-syntax-ns#rest>"
	iriRDFNil   = "<http://www.w3.org/1999/02/22-rdf-syntax-ns#nil>"

	iriXSDInteger = "<http://www.w3.org/2001/XMLSchema#integer>"
	iriXSDDecimal = "<http://www.w3.org/2001/XMLSchema#decimal>"
	iriXSDDouble  = "<http://www.w3.org/2001/XMLSchema#double>"
	iriXSDBoolean = "<http://www.w3.org/2001/XMLSchema#boolean>"
)

// TurtleDecoder reads RDF statements from a Turtle format input stream.
// Statements returned by calls to the Unmarshal method have their Terms'
// UID fields set so that unique terms will have unique IDs and so can be
// used directly in a Graph. IDs created by the decoder all exist within
// a single namespace and so Terms can be uniquely identified by their UID.
// Term UIDs are based from 1 to allow RDF-aware client graphs to assign
// ID if no ID has been assigned.
type TurtleDecoder struct {
	r *turtleReader

	prefixes map[string]string
	base     string

	pending []*Statement

	strings store
	ids     map[string]int64

	bnode int64
}

// NewTurtleDecoder returns a new TurtleDecoder that takes input from r.
func NewTurtleDecoder(r io.Reader) *TurtleDecoder {
	return &TurtleDecoder{
		r:        newTurtleReader(r),
		prefixes: make(map[string]string),
		strings:  make(store),
		ids:      make(map[string]int64),
	}
}

// SetBase sets the base IRI for resolving relative IRI references.
func (dec *TurtleDecoder) SetBase(iri string) {
	dec.base = iri
}

// Terms returns the mapping between terms and graph node IDs constructed
// during decoding the Turtle statement stream.
func (dec *TurtleDecoder) Terms() map[string]int64 {
	return dec.ids
}

// Reset resets the decoder to use the provided io.Reader, retaining
// the existing Term ID mapping.
func (dec *TurtleDecoder) Reset(r io.Reader) {
	dec.r = newTurtleReader(r)
	dec.prefixes = make(map[string]string)
	dec.base = ""
	dec.pending = dec.pending[:0]
	dec.strings = make(store)
	if dec.ids == nil {
		dec.ids = make(map[string]int64)
	}
	dec.bnode = 0
}

// Unmarshal returns the next statement from the Turtle input stream.
func (dec *TurtleDecoder) Unmarshal() (*Statement, error) {
	for len(dec.pending) == 0 {
		err := dec.parseStatementOrDirective()
		if err != nil {
			return nil, err
		}
	}
	s := dec.pending[0]
	copy(dec.pending, dec.pending[1:])
	dec.pending[len(dec.pending)-1] = nil
	dec.pending = dec.pending[:len(dec.pending)-1]

	s.Subject.Value = dec.strings.intern(s.Subject.Value)
	s.Predicate.Value = dec.strings.intern(s.Predicate.Value)
	s.Object.Value = dec.strings.intern(s.Object.Value)
	s.Subject.UID = dec.idFor(s.Subject.Value)
	s.Object.UID = dec.idFor(s.Object.Value)
	s.Predicate.UID = dec.idFor(s.Predicate.Value)

	return s, nil
}

func (dec *TurtleDecoder) parseStatementOrDirective() error {
	if err := dec.skipWS(); err != nil {
		return err
	}
	r, err := dec.r.peek()
	if err != nil {
		return err
	}
	switch {
	case r == '@':
		return dec.parseAtDirective()
	case r == '<':
		subject, err := dec.readIRIRef()
		if err != nil {
			return err
		}
		subject = dec.resolveIRI(subject)
		if err := dec.skipWS(); err != nil {
			return err
		}
		return dec.parsePredicateObjectList(subject, false)
	case r == '_':
		subject, err := dec.readBlankNodeLabel()
		if err != nil {
			return err
		}
		if err := dec.skipWS(); err != nil {
			return err
		}
		return dec.parsePredicateObjectList(subject, false)
	case r == '(':
		subject, err := dec.parseCollection()
		if err != nil {
			return err
		}
		if err := dec.skipWS(); err != nil {
			return err
		}
		return dec.parsePredicateObjectList(subject, false)
	case r == '[':
		subject, err := dec.parseBlankNodePropertyList()
		if err != nil {
			return err
		}
		if err := dec.skipWS(); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		r, err = dec.r.peek()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if r == '.' {
			dec.r.read()
			return nil
		}
		return dec.parsePredicateObjectList(subject, false)
	case r == ':':
		dec.r.read()
		local, err := dec.readLocalName()
		if err != nil {
			return err
		}
		subject, err := dec.expandPrefixed("", local)
		if err != nil {
			return err
		}
		if err := dec.skipWS(); err != nil {
			return err
		}
		return dec.parsePredicateObjectList(subject, false)
	case isPNCharsBase(r):
		return dec.parsePrefixedOrKeyword()
	default:
		return dec.errorf("unexpected character %q at start of statement", r)
	}
}

func (dec *TurtleDecoder) parseAtDirective() error {
	dec.r.read() // consume '@'
	word, err := dec.readWord()
	if err != nil {
		return err
	}
	switch word {
	case "prefix":
		return dec.parsePrefixDirective()
	case "base":
		return dec.parseBaseDirective()
	default:
		return dec.errorf("unknown directive @%s", word)
	}
}

func (dec *TurtleDecoder) readWord() (string, error) {
	var buf strings.Builder
	for {
		r, err := dec.r.peek()
		if err != nil {
			if buf.Len() > 0 {
				return buf.String(), nil
			}
			return "", err
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			dec.r.read()
			buf.WriteRune(r)
		} else {
			break
		}
	}
	if buf.Len() == 0 {
		r, _ := dec.r.peek()
		return "", dec.errorf("expected word, got %q", r)
	}
	return buf.String(), nil
}

func (dec *TurtleDecoder) parsePrefixDirective() error {
	if err := dec.skipWS(); err != nil {
		return err
	}
	prefix := dec.readPNPrefix()
	r, err := dec.r.read()
	if err != nil {
		return err
	}
	if r != ':' {
		return dec.errorf("expected ':' after prefix name, got %q", r)
	}
	if err := dec.skipWS(); err != nil {
		return err
	}
	iri, err := dec.readIRIRef()
	if err != nil {
		return err
	}
	iri = dec.resolveIRI(iri)
	dec.prefixes[prefix] = iri[1 : len(iri)-1]
	if err := dec.skipWS(); err != nil {
		return err
	}
	r, err = dec.r.read()
	if err != nil {
		return err
	}
	if r != '.' {
		return dec.errorf("expected '.' after @prefix directive, got %q", r)
	}
	return nil
}

func (dec *TurtleDecoder) parseBaseDirective() error {
	if err := dec.skipWS(); err != nil {
		return err
	}
	iri, err := dec.readIRIRef()
	if err != nil {
		return err
	}
	resolved := dec.resolveIRI(iri)
	dec.base = resolved[1 : len(resolved)-1]
	if err := dec.skipWS(); err != nil {
		return err
	}
	r, err := dec.r.read()
	if err != nil {
		return err
	}
	if r != '.' {
		return dec.errorf("expected '.' after @base directive, got %q", r)
	}
	return nil
}

func (dec *TurtleDecoder) parsePrefixedOrKeyword() error {
	prefix := dec.readPNPrefix()
	r, err := dec.r.peek()
	if err != nil {
		return dec.errorf("unexpected end of input after %q", prefix)
	}
	if r == ':' {
		dec.r.read()
		local, err := dec.readLocalName()
		if err != nil {
			return err
		}
		subject, err := dec.expandPrefixed(prefix, local)
		if err != nil {
			return err
		}
		if err := dec.skipWS(); err != nil {
			return err
		}
		return dec.parsePredicateObjectList(subject, false)
	}
	upper := strings.ToUpper(prefix)
	switch upper {
	case "PREFIX":
		return dec.parseSPARQLPrefix()
	case "BASE":
		return dec.parseSPARQLBase()
	}
	return dec.errorf("unexpected token %q at start of statement", prefix)
}

func (dec *TurtleDecoder) parseSPARQLPrefix() error {
	if err := dec.skipWS(); err != nil {
		return err
	}
	prefix := dec.readPNPrefix()
	r, err := dec.r.read()
	if err != nil {
		return err
	}
	if r != ':' {
		return dec.errorf("expected ':' after prefix name, got %q", r)
	}
	if err := dec.skipWS(); err != nil {
		return err
	}
	iri, err := dec.readIRIRef()
	if err != nil {
		return err
	}
	iri = dec.resolveIRI(iri)
	dec.prefixes[prefix] = iri[1 : len(iri)-1]
	return nil
}

func (dec *TurtleDecoder) parseSPARQLBase() error {
	if err := dec.skipWS(); err != nil {
		return err
	}
	iri, err := dec.readIRIRef()
	if err != nil {
		return err
	}
	resolved := dec.resolveIRI(iri)
	dec.base = resolved[1 : len(resolved)-1]
	return nil
}

func (dec *TurtleDecoder) parsePredicateObjectList(subject string, nested bool) error {
	for {
		predicate, err := dec.readPredicate()
		if err != nil {
			return err
		}
		if err := dec.skipWS(); err != nil {
			if err == io.EOF {
				return dec.errorf("unexpected end of input, expected object")
			}
			return err
		}
		if err := dec.parseObjectList(subject, predicate); err != nil {
			return err
		}
		if err := dec.skipWS(); err != nil {
			if err == io.EOF {
				if nested {
					return dec.errorf("unexpected end of input, expected ']'")
				}
				return dec.errorf("unexpected end of input, expected '.' after triple")
			}
			return err
		}
		r, err := dec.r.peek()
		if err != nil {
			if err == io.EOF {
				if nested {
					return dec.errorf("unexpected end of input, expected ']'")
				}
				return dec.errorf("unexpected end of input, expected '.' after triple")
			}
			return err
		}
		if !nested && r == '.' {
			dec.r.read()
			return nil
		}
		if r == ']' {
			return nil
		}
		if r == ';' {
			for r == ';' {
				dec.r.read()
				if err := dec.skipWS(); err != nil {
					if err == io.EOF {
						return dec.errorf("unexpected end of input after ';'")
					}
					return err
				}
				r, err = dec.r.peek()
				if err != nil {
					if err == io.EOF {
						return dec.errorf("unexpected end of input after ';'")
					}
					return err
				}
			}
			if !nested && r == '.' {
				dec.r.read()
				return nil
			}
			if r == ']' {
				return nil
			}
			continue
		}
		if nested {
			return dec.errorf("expected ';' or ']' after object, got %q", r)
		}
		return dec.errorf("expected '.', ';', or ']' after object, got %q", r)
	}
}

func (dec *TurtleDecoder) readPredicate() (string, error) {
	r, err := dec.r.peek()
	if err != nil {
		return "", err
	}
	if r == '<' {
		iri, err := dec.readIRIRef()
		if err != nil {
			return "", err
		}
		return dec.resolveIRI(iri), nil
	}
	if r == ':' {
		dec.r.read()
		local, err := dec.readLocalName()
		if err != nil {
			return "", err
		}
		return dec.expandPrefixed("", local)
	}
	if !isPNCharsBase(r) {
		return "", dec.errorf("expected predicate, got %q", r)
	}
	prefix := dec.readPNPrefix()
	r, err = dec.r.peek()
	if err != nil {
		if prefix == "a" {
			return iriRDFType, nil
		}
		return "", err
	}
	if r == ':' {
		dec.r.read()
		local, err := dec.readLocalName()
		if err != nil {
			return "", err
		}
		return dec.expandPrefixed(prefix, local)
	}
	if prefix == "a" {
		return iriRDFType, nil
	}
	return "", dec.errorf("expected ':' in prefixed name after %q", prefix)
}

func (dec *TurtleDecoder) parseObjectList(subject, predicate string) error {
	for {
		object, err := dec.readObject()
		if err != nil {
			return err
		}
		dec.emit(subject, predicate, object)
		if err := dec.skipWS(); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		r, err := dec.r.peek()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if r != ',' {
			return nil
		}
		dec.r.read()
		if err := dec.skipWS(); err != nil {
			return err
		}
	}
}

func (dec *TurtleDecoder) readObject() (string, error) {
	r, err := dec.r.peek()
	if err != nil {
		if err == io.EOF {
			return "", dec.errorf("unexpected end of input, expected object")
		}
		return "", err
	}
	switch {
	case r == '"' || r == '\'':
		return dec.readLiteral()
	case r == '+' || r == '-':
		return dec.readNumericLiteral()
	case '0' <= r && r <= '9':
		return dec.readNumericLiteral()
	case r == '.':
		dec.r.read()
		r2, err := dec.r.peek()
		if err == nil && '0' <= r2 && r2 <= '9' {
			dec.r.unread('.')
			return dec.readNumericLiteral()
		}
		dec.r.unread('.')
		return "", dec.errorf("unexpected '.' in object position")
	case r == '<':
		iri, err := dec.readIRIRef()
		if err != nil {
			return "", err
		}
		return dec.resolveIRI(iri), nil
	case r == '_':
		return dec.readBlankNodeLabel()
	case r == '(':
		return dec.parseCollection()
	case r == '[':
		return dec.parseBlankNodePropertyList()
	case r == ':':
		dec.r.read()
		local, err := dec.readLocalName()
		if err != nil {
			return "", err
		}
		return dec.expandPrefixed("", local)
	case isPNCharsBase(r):
		return dec.readPrefixedNameOrKeyword()
	default:
		return "", dec.errorf("unexpected character %q in object position", r)
	}
}

func (dec *TurtleDecoder) readLiteral() (string, error) {
	quote, err := dec.r.read()
	if err != nil {
		return "", err
	}

	var text string

	r, err := dec.r.peek()
	if err != nil {
		return "", dec.errorf("unterminated string literal")
	}
	if r == quote {
		dec.r.read()
		r2, err := dec.r.peek()
		if err != nil || r2 != quote {
			text = ""
		} else {
			dec.r.read()
			text, err = dec.readLongStringContent(quote)
			if err != nil {
				return "", err
			}
		}
	} else {
		text, err = dec.readShortStringContent(quote)
		if err != nil {
			return "", err
		}
	}

	value := escape(`"`, text, `"`)

	r, err = dec.r.peek()
	if err != nil {
		return value, nil
	}
	if r == '^' {
		dec.r.read()
		r, err = dec.r.read()
		if err != nil || r != '^' {
			return "", dec.errorf("expected '^^' for datatype annotation")
		}
		r, err = dec.r.peek()
		if err != nil {
			return "", dec.errorf("expected datatype IRI after '^^'")
		}
		var dt string
		if r == '<' {
			dt, err = dec.readIRIRef()
			if err != nil {
				return "", err
			}
			dt = dec.resolveIRI(dt)
		} else if r == ':' {
			dec.r.read()
			local, lerr := dec.readLocalName()
			if lerr != nil {
				return "", lerr
			}
			dt, err = dec.expandPrefixed("", local)
			if err != nil {
				return "", err
			}
		} else if isPNCharsBase(r) {
			prefix := dec.readPNPrefix()
			r, err = dec.r.read()
			if err != nil || r != ':' {
				return "", dec.errorf("expected ':' in prefixed datatype")
			}
			local, lerr := dec.readLocalName()
			if lerr != nil {
				return "", lerr
			}
			dt, err = dec.expandPrefixed(prefix, local)
			if err != nil {
				return "", err
			}
		} else {
			return "", dec.errorf("expected IRI for datatype, got %q", r)
		}
		return value + "^^" + dt, nil
	}
	if r == '@' {
		dec.r.read()
		lang, err := dec.readLanguageTag()
		if err != nil {
			return "", err
		}
		return value + "@" + lang, nil
	}
	return value, nil
}

func (dec *TurtleDecoder) readLongStringContent(quote rune) (string, error) {
	var buf strings.Builder
	for {
		r, err := dec.r.read()
		if err != nil {
			return "", dec.errorf("unterminated long string literal")
		}
		if r == quote {
			r2, err := dec.r.peek()
			if err != nil || r2 != quote {
				buf.WriteRune(quote)
				continue
			}
			dec.r.read()
			r3, err := dec.r.peek()
			if err != nil || r3 != quote {
				buf.WriteRune(quote)
				buf.WriteRune(quote)
				continue
			}
			dec.r.read()
			return buf.String(), nil
		}
		if r == '\\' {
			s, err := dec.readStringEscape()
			if err != nil {
				return "", err
			}
			buf.WriteString(s)
			continue
		}
		buf.WriteRune(r)
	}
}

func (dec *TurtleDecoder) readShortStringContent(quote rune) (string, error) {
	var buf strings.Builder
	for {
		r, err := dec.r.read()
		if err != nil {
			return "", dec.errorf("unterminated string literal")
		}
		if r == quote {
			return buf.String(), nil
		}
		if r == '\\' {
			s, err := dec.readStringEscape()
			if err != nil {
				return "", err
			}
			buf.WriteString(s)
			continue
		}
		if r == '\n' || r == '\r' {
			return "", dec.errorf("newline in short string literal")
		}
		buf.WriteRune(r)
	}
}

func (dec *TurtleDecoder) readStringEscape() (string, error) {
	r, err := dec.r.read()
	if err != nil {
		return "", dec.errorf("unterminated escape sequence")
	}
	switch r {
	case 't':
		return "\t", nil
	case 'b':
		return "\b", nil
	case 'n':
		return "\n", nil
	case 'r':
		return "\r", nil
	case 'f':
		return "\f", nil
	case '"':
		return "\"", nil
	case '\'':
		return "'", nil
	case '\\':
		return "\\", nil
	case 'u':
		hex, err := dec.readHex(4)
		if err != nil {
			return "", err
		}
		rc, err := strconv.ParseInt(hex, 16, 32)
		if err != nil {
			return "", dec.errorf("invalid unicode escape: %w", err)
		}
		return string(rune(rc)), nil
	case 'U':
		hex, err := dec.readHex(8)
		if err != nil {
			return "", err
		}
		rc, err := strconv.ParseInt(hex, 16, 32)
		if err != nil {
			return "", dec.errorf("invalid unicode escape: %w", err)
		}
		return string(rune(rc)), nil
	default:
		return "", dec.errorf("unknown escape sequence \\%c", r)
	}
}

func (dec *TurtleDecoder) readLanguageTag() (string, error) {
	var buf strings.Builder
	for {
		r, err := dec.r.peek()
		if err != nil {
			break
		}
		if ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') {
			dec.r.read()
			buf.WriteRune(r)
		} else {
			break
		}
	}
	if buf.Len() == 0 {
		return "", dec.errorf("expected language tag after '@'")
	}
	for {
		r, err := dec.r.peek()
		if err != nil {
			break
		}
		if r != '-' {
			break
		}
		dec.r.read()
		buf.WriteByte('-')
		n := 0
		for {
			r, err = dec.r.peek()
			if err != nil {
				break
			}
			if ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || ('0' <= r && r <= '9') {
				dec.r.read()
				buf.WriteRune(r)
				n++
			} else {
				break
			}
		}
		if n == 0 {
			return "", dec.errorf("expected subtag after '-' in language tag")
		}
	}
	return buf.String(), nil
}

func (dec *TurtleDecoder) readIRIRef() (string, error) {
	r, err := dec.r.read()
	if err != nil {
		return "", err
	}
	if r != '<' {
		return "", dec.errorf("expected '<', got %q", r)
	}
	var buf strings.Builder
	buf.WriteByte('<')
	for {
		r, err = dec.r.read()
		if err != nil {
			return "", dec.errorf("unterminated IRI ref: %w", err)
		}
		if r == '>' {
			buf.WriteByte('>')
			return buf.String(), nil
		}
		if r <= 0x20 {
			return "", dec.errorf("invalid character %U in IRI", r)
		}
		if r == '\\' {
			next, err := dec.r.read()
			if err != nil {
				return "", dec.errorf("unterminated escape in IRI: %w", err)
			}
			switch next {
			case 'u':
				hex, err := dec.readHex(4)
				if err != nil {
					return "", err
				}
				rc, _ := strconv.ParseInt(hex, 16, 32)
				buf.WriteRune(rune(rc))
			case 'U':
				hex, err := dec.readHex(8)
				if err != nil {
					return "", err
				}
				rc, _ := strconv.ParseInt(hex, 16, 32)
				buf.WriteRune(rune(rc))
			default:
				return "", dec.errorf("invalid escape \\%c in IRI", next)
			}
			continue
		}
		buf.WriteRune(r)
	}
}

func (dec *TurtleDecoder) readHex(n int) (string, error) {
	var buf strings.Builder
	for i := 0; i < n; i++ {
		r, err := dec.r.read()
		if err != nil {
			return "", dec.errorf("unterminated hex escape")
		}
		if !isHexDigit(r) {
			return "", dec.errorf("invalid hex digit %q", r)
		}
		buf.WriteRune(r)
	}
	return buf.String(), nil
}

func (dec *TurtleDecoder) resolveIRI(iri string) string {
	if dec.base == "" || len(iri) < 2 {
		return iri
	}
	ref := iri[1 : len(iri)-1]
	if ref == "" {
		return "<" + dec.base + ">"
	}
	if i := strings.Index(ref, ":"); i >= 0 {
		if !strings.ContainsAny(ref[:i], "/?#") {
			return iri
		}
	}
	if strings.HasPrefix(ref, "//") {
		scheme := ""
		if i := strings.Index(dec.base, ":"); i >= 0 {
			scheme = dec.base[:i+1]
		}
		return "<" + scheme + ref + ">"
	}
	if strings.HasPrefix(ref, "#") {
		return "<" + dec.base + ref + ">"
	}
	if strings.HasPrefix(ref, "/") {
		scheme := ""
		if i := strings.Index(dec.base, "://"); i >= 0 {
			end := strings.Index(dec.base[i+3:], "/")
			if end >= 0 {
				scheme = dec.base[:i+3+end]
			} else {
				scheme = dec.base
			}
		}
		return "<" + scheme + ref + ">"
	}
	basePath := dec.base
	if i := strings.LastIndex(basePath, "/"); i >= 0 {
		basePath = basePath[:i+1]
	}
	return "<" + basePath + ref + ">"
}

func (dec *TurtleDecoder) readNumericLiteral() (string, error) {
	var buf strings.Builder
	var isDecimal, isDouble bool

	r, err := dec.r.peek()
	if err != nil {
		return "", err
	}
	if r == '+' || r == '-' {
		dec.r.read()
		buf.WriteRune(r)
	}

	digitsBefore := dec.readDigits(&buf)

	r, err = dec.r.peek()
	if err == nil && r == '.' {
		dec.r.read()
		r2, err2 := dec.r.peek()
		if err2 == nil && ('0' <= r2 && r2 <= '9') {
			buf.WriteByte('.')
			isDecimal = true
			dec.readDigits(&buf)
		} else if err2 == nil && (r2 == 'e' || r2 == 'E') {
			buf.WriteByte('.')
			isDecimal = true
		} else if digitsBefore > 0 {
			dec.r.unread('.')
		} else {
			dec.r.unread('.')
			return "", dec.errorf("expected digit in numeric literal")
		}
	}

	if digitsBefore == 0 && !isDecimal {
		return "", dec.errorf("expected digit in numeric literal")
	}

	r, err = dec.r.peek()
	if err == nil && (r == 'e' || r == 'E') {
		dec.r.read()
		buf.WriteRune(r)
		isDouble = true
		r, err = dec.r.peek()
		if err == nil && (r == '+' || r == '-') {
			dec.r.read()
			buf.WriteRune(r)
		}
		if dec.readDigits(&buf) == 0 {
			return "", dec.errorf("expected digit in exponent")
		}
	}

	text := buf.String()
	var datatype string
	switch {
	case isDouble:
		datatype = iriXSDDouble
	case isDecimal:
		datatype = iriXSDDecimal
	default:
		datatype = iriXSDInteger
	}
	return `"` + text + `"^^` + datatype, nil
}

func (dec *TurtleDecoder) readDigits(buf *strings.Builder) int {
	n := 0
	for {
		r, err := dec.r.peek()
		if err != nil {
			return n
		}
		if '0' <= r && r <= '9' {
			dec.r.read()
			buf.WriteRune(r)
			n++
		} else {
			return n
		}
	}
}

func (dec *TurtleDecoder) readPrefixedNameOrKeyword() (string, error) {
	prefix := dec.readPNPrefix()
	r, err := dec.r.peek()
	if err == nil && r == ':' {
		dec.r.read()
		local, lerr := dec.readLocalName()
		if lerr != nil {
			return "", lerr
		}
		return dec.expandPrefixed(prefix, local)
	}
	switch prefix {
	case "true", "false":
		return `"` + prefix + `"^^` + iriXSDBoolean, nil
	}
	if err != nil {
		return "", err
	}
	return "", dec.errorf("expected ':' in prefixed name after %q", prefix)
}

func (dec *TurtleDecoder) readLocalName() (string, error) {
	var buf strings.Builder
	first := true
	for {
		r, err := dec.r.peek()
		if err != nil {
			break
		}
		if r == '%' {
			dec.r.read()
			h1, err := dec.r.read()
			if err != nil || !isHexDigit(h1) {
				return "", dec.errorf("invalid percent escape in local name")
			}
			h2, err := dec.r.read()
			if err != nil || !isHexDigit(h2) {
				return "", dec.errorf("invalid percent escape in local name")
			}
			buf.WriteByte('%')
			buf.WriteRune(h1)
			buf.WriteRune(h2)
		} else if r == '\\' {
			dec.r.read()
			escaped, err := dec.r.read()
			if err != nil || escaped > 127 || !pnLocalEscChars[escaped] {
				return "", dec.errorf("invalid escape in local name")
			}
			buf.WriteRune(escaped)
		} else if first {
			if isPNCharsU(r) || r == ':' || ('0' <= r && r <= '9') {
				dec.r.read()
				buf.WriteRune(r)
			} else {
				break
			}
		} else if isPNChars(r) || r == '.' || r == ':' {
			dec.r.read()
			buf.WriteRune(r)
		} else {
			break
		}
		first = false
	}
	result := buf.String()
	trimmed := strings.TrimRight(result, ".")
	for i := 0; i < len(result)-len(trimmed); i++ {
		dec.r.unread('.')
	}
	return trimmed, nil
}

func (dec *TurtleDecoder) expandPrefixed(prefix, local string) (string, error) {
	ns, ok := dec.prefixes[prefix]
	if !ok {
		return "", dec.errorf("unknown prefix %q", prefix)
	}
	return "<" + ns + local + ">", nil
}

func (dec *TurtleDecoder) readPNPrefix() string {
	var buf strings.Builder
	r, err := dec.r.peek()
	if err != nil {
		return ""
	}
	if !isPNCharsBase(r) {
		return ""
	}
	dec.r.read()
	buf.WriteRune(r)
	for {
		r, err = dec.r.peek()
		if err != nil {
			break
		}
		if isPNChars(r) || r == '.' {
			dec.r.read()
			buf.WriteRune(r)
		} else {
			break
		}
	}
	result := buf.String()
	trimmed := strings.TrimRight(result, ".")
	for i := 0; i < len(result)-len(trimmed); i++ {
		dec.r.unread('.')
	}
	return trimmed
}

func (dec *TurtleDecoder) readBlankNodeLabel() (string, error) {
	r, err := dec.r.read()
	if err != nil {
		return "", err
	}
	if r != '_' {
		return "", dec.errorf("expected '_', got %q", r)
	}
	r, err = dec.r.read()
	if err != nil {
		return "", err
	}
	if r != ':' {
		return "", dec.errorf("expected '_:', got '_%c'", r)
	}
	var buf strings.Builder
	buf.WriteString("_:")
	r, err = dec.r.read()
	if err != nil {
		return "", dec.errorf("expected blank node label: %w", err)
	}
	if !isPNCharsU(r) && !('0' <= r && r <= '9') {
		return "", dec.errorf("invalid first character %q in blank node label", r)
	}
	buf.WriteRune(r)
	for {
		r, err = dec.r.peek()
		if err != nil {
			break
		}
		if isPNChars(r) || r == '.' {
			dec.r.read()
			buf.WriteRune(r)
		} else {
			break
		}
	}
	result := buf.String()
	trimmed := strings.TrimRight(result, ".")
	for i := 0; i < len(result)-len(trimmed); i++ {
		dec.r.unread('.')
	}
	return trimmed, nil
}

func (dec *TurtleDecoder) parseCollection() (string, error) {
	dec.r.read() // consume '('
	if err := dec.skipWS(); err != nil {
		return "", err
	}
	r, err := dec.r.peek()
	if err != nil {
		return "", err
	}
	if r == ')' {
		dec.r.read()
		return iriRDFNil, nil
	}

	head := dec.genBlank()
	current := head
	for {
		if err := dec.skipWS(); err != nil {
			return "", err
		}
		object, err := dec.readObject()
		if err != nil {
			return "", err
		}
		dec.emit(current, iriRDFFirst, object)

		if err := dec.skipWS(); err != nil {
			return "", err
		}
		r, err := dec.r.peek()
		if err != nil {
			return "", err
		}
		if r == ')' {
			dec.r.read()
			dec.emit(current, iriRDFRest, iriRDFNil)
			return head, nil
		}
		next := dec.genBlank()
		dec.emit(current, iriRDFRest, next)
		current = next
	}
}

func (dec *TurtleDecoder) emit(subject, predicate, object string) {
	dec.pending = append(dec.pending, &Statement{
		Subject:   Term{Value: subject},
		Predicate: Term{Value: predicate},
		Object:    Term{Value: object},
	})
}

func (dec *TurtleDecoder) parseBlankNodePropertyList() (string, error) {
	dec.r.read() // consume '['
	if err := dec.skipWS(); err != nil {
		return "", err
	}
	node := dec.genBlank()
	r, err := dec.r.peek()
	if err != nil {
		return "", err
	}
	if r == ']' {
		dec.r.read()
		return node, nil
	}
	if err := dec.parsePredicateObjectList(node, true); err != nil {
		return "", err
	}
	if err := dec.skipWS(); err != nil {
		return "", err
	}
	r, err = dec.r.read()
	if err != nil {
		return "", err
	}
	if r != ']' {
		return "", dec.errorf("expected ']', got %q", r)
	}
	return node, nil
}

func (dec *TurtleDecoder) genBlank() string {
	dec.bnode++
	return fmt.Sprintf("_:tb%d", dec.bnode)
}

var pnLocalEscChars = [256]bool{
	'_':  true,
	'~':  true,
	'.':  true,
	'-':  true,
	'!':  true,
	'$':  true,
	'&':  true,
	'\'': true,
	'(':  true,
	')':  true,
	'*':  true,
	'+':  true,
	',':  true,
	';':  true,
	'=':  true,
	'/':  true,
	'?':  true,
	'#':  true,
	'@':  true,
	'%':  true,
}

func (dec *TurtleDecoder) skipWS() error {
	for {
		r, err := dec.r.peek()
		if err != nil {
			return err
		}
		switch r {
		case ' ', '\t', '\n', '\r':
			dec.r.read()
		case '#':
			for {
				r, err = dec.r.read()
				if err != nil {
					return err
				}
				if r == '\n' || r == '\r' {
					break
				}
			}
		default:
			return nil
		}
	}
}

func (dec *TurtleDecoder) errorf(format string, args ...any) error {
	return fmt.Errorf("rdf: turtle: line %d, col %d: "+format, append([]any{dec.r.line, dec.r.col}, args...)...)
}

func (dec *TurtleDecoder) idFor(s string) int64 {
	id, ok := dec.ids[s]
	if ok {
		return id
	}
	id = int64(len(dec.ids)) + 1
	dec.ids[s] = id
	return id
}

// turtleReader wraps a bufio.Reader with a small unread buffer
// and line/column tracking for error messages.
type turtleReader struct {
	r    *bufio.Reader
	buf  []rune
	eof  bool
	line int
	col  int
}

func newTurtleReader(r io.Reader) *turtleReader {
	return &turtleReader{
		r:    bufio.NewReaderSize(r, 64*1024),
		line: 1,
	}
}

func (tr *turtleReader) peek() (rune, error) {
	if len(tr.buf) != 0 {
		return tr.buf[len(tr.buf)-1], nil
	}
	if tr.eof {
		return 0, io.EOF
	}
	r, _, err := tr.r.ReadRune()
	if err != nil {
		if err == io.EOF {
			tr.eof = true
		}
		return 0, err
	}
	tr.buf = append(tr.buf, r)
	return r, nil
}

func (tr *turtleReader) read() (rune, error) {
	var r rune
	if len(tr.buf) != 0 {
		r = tr.buf[len(tr.buf)-1]
		tr.buf = tr.buf[:len(tr.buf)-1]
	} else {
		if tr.eof {
			return 0, io.EOF
		}
		var err error
		r, _, err = tr.r.ReadRune()
		if err != nil {
			if err == io.EOF {
				tr.eof = true
			}
			return 0, err
		}
	}
	if r == '\n' {
		tr.line++
		tr.col = 0
	} else {
		tr.col++
	}
	return r, nil
}

// unread does not restore line/col counters; error positions
// after an unread may be off by one.
func (tr *turtleReader) unread(r rune) {
	tr.buf = append(tr.buf, r)
}

// Turtle grammar [163s] PN_CHARS_BASE ranges.
var pnCharsBaseRanges = [...]runeRange{
	{'A', 'Z'},
	{'a', 'z'},
	{0x00C0, 0x00D6},
	{0x00D8, 0x00F6},
	{0x00F8, 0x02FF},
	{0x0370, 0x037D},
	{0x037F, 0x1FFF},
	{0x200C, 0x200D},
	{0x2070, 0x218F},
	{0x2C00, 0x2FEF},
	{0x3001, 0xD7FF},
	{0xF900, 0xFDCF},
	{0xFDF0, 0xFFFD},
	{0x10000, 0xEFFFF},
}

type runeRange struct{ lo, hi rune }

func isPNCharsBase(r rune) bool {
	for _, rr := range pnCharsBaseRanges {
		if rr.lo <= r && r <= rr.hi {
			return true
		}
	}
	return false
}

func isPNCharsU(r rune) bool {
	return isPNCharsBase(r) || r == '_'
}

func isPNChars(r rune) bool {
	if isPNCharsU(r) || r == '-' {
		return true
	}
	if '0' <= r && r <= '9' {
		return true
	}
	if r == 0x00B7 {
		return true
	}
	if 0x0300 <= r && r <= 0x036f {
		return true
	}
	if 0x203f <= r && r <= 0x2040 {
		return true
	}
	return false
}

func isHexDigit(r rune) bool {
	return ('0' <= r && r <= '9') || ('a' <= r && r <= 'f') || ('A' <= r && r <= 'F')
}
