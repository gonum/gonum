// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rdf

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func TestW3CTurtlePositiveSyntax(t *testing.T) {
	dir := extractW3CTurtleTests(t)
	for _, test := range loadW3CManifest(t, dir) {
		if test.kind != "<http://www.w3.org/ns/rdftest#TestTurtlePositiveSyntax>" {
			continue
		}
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(dir, test.action)
			_, err := readTurtleStatements(t, path)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestW3CTurtleNegativeSyntax(t *testing.T) {
	dir := extractW3CTurtleTests(t)
	for _, test := range loadW3CManifest(t, dir) {
		if test.kind != "<http://www.w3.org/ns/rdftest#TestTurtleNegativeSyntax>" {
			continue
		}
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(dir, test.action)
			_, err := readTurtleStatements(t, path)
			if err == nil {
				t.Errorf("expected error for %q", test.comment)
			}
		})
	}
}

func TestW3CTurtleEval(t *testing.T) {
	const basePrefix = "http://www.w3.org/2013/TurtleTests/"
	dir := extractW3CTurtleTests(t)
	for _, test := range loadW3CManifest(t, dir) {
		if test.kind != "<http://www.w3.org/ns/rdftest#TestTurtleEval>" {
			continue
		}
		t.Run(test.name, func(t *testing.T) {
			actionPath := filepath.Join(dir, test.action)
			resultPath := filepath.Join(dir, test.result)

			base := basePrefix + test.action
			got, err := readTurtleStatementsWithBase(t, actionPath, base)
			if err != nil {
				t.Fatalf("parsing Turtle input: %v", err)
			}
			normalizeStatements(got)

			want := readNTriplesStatements(t, resultPath)
			normalizeStatements(want)

			if len(got) != len(want) {
				t.Errorf("got %d statements; want %d", len(got), len(want))
				if len(got) < 20 && len(want) < 20 {
					t.Logf("got:")
					for _, s := range got {
						t.Logf("  %s %s %s", s.Subject.Value, s.Predicate.Value, s.Object.Value)
					}
					t.Logf("want:")
					for _, s := range want {
						t.Logf("  %s %s %s", s.Subject.Value, s.Predicate.Value, s.Object.Value)
					}
				}
				return
			}

			if !Isomorphic(got, want, false, sha256.New()) {
				t.Errorf("statements not isomorphic to expected output")
				if len(got) < 20 {
					t.Logf("got:")
					for _, s := range got {
						t.Logf("  %s %s %s", s.Subject.Value, s.Predicate.Value, s.Object.Value)
					}
					t.Logf("want:")
					for _, s := range want {
						t.Logf("  %s %s %s", s.Subject.Value, s.Predicate.Value, s.Object.Value)
					}
				}
			}
		})
	}
}

func extractW3CTurtleTests(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	f, err := os.Open(filepath.Join("testdata", "turtle_tests.tar.gz"))
	if err != nil {
		t.Fatalf("failed to open turtle test archive: %v", err)
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("failed to decompress turtle test archive: %v", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("failed to read turtle test archive: %v", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		name := filepath.Base(h.Name)
		out, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("creating %s: %v", name, err)
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			t.Fatalf("extracting %s: %v", name, err)
		}
		out.Close()
	}
	return dir
}

type w3cTest struct {
	name    string
	kind    string
	comment string
	action  string
	result  string
}

func loadW3CManifest(t *testing.T, dir string) []w3cTest {
	t.Helper()
	f, err := os.Open(filepath.Join(dir, "manifest.ttl"))
	if err != nil {
		t.Fatalf("failed to open open manifest: %v", err)
	}
	defer f.Close()

	dec := NewTurtleDecoder(f)
	type entry struct {
		kind, name, comment, action, result string
	}
	entries := make(map[string]*entry)

	for {
		s, err := dec.Unmarshal()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("unexpected error parsing manifest: %v", err)
		}

		subj := s.Subject.Value
		pred := s.Predicate.Value
		obj := s.Object.Value

		e := entries[subj]
		if e == nil {
			e = &entry{}
			entries[subj] = e
		}

		switch pred {
		case "<http://www.w3.org/1999/02/22-rdf-syntax-ns#type>":
			e.kind = obj
		case "<http://www.w3.org/2001/sw/DataAccess/tests/test-manifest#name>":
			e.name = unquoteLiteral(obj)
		case "<http://www.w3.org/2000/01/rdf-schema#comment>":
			e.comment = unquoteLiteral(obj)
		case "<http://www.w3.org/2001/sw/DataAccess/tests/test-manifest#action>":
			e.action = extractLocalFile(obj)
		case "<http://www.w3.org/2001/sw/DataAccess/tests/test-manifest#result>":
			e.result = extractLocalFile(obj)
		}
	}

	var tests []w3cTest
	for _, e := range entries {
		if e.name == "" || e.kind == "" {
			continue
		}
		tests = append(tests, w3cTest{
			name:    e.name,
			kind:    e.kind,
			comment: e.comment,
			action:  e.action,
			result:  e.result,
		})
	}
	sort.Slice(tests, func(i, j int) bool { return tests[i].name < tests[j].name })
	return tests
}

func unquoteLiteral(v string) string {
	if len(v) >= 2 && v[0] == '"' {
		i := strings.LastIndex(v, "\"")
		if i > 0 {
			return v[1:i]
		}
	}
	return v
}

func extractLocalFile(iri string) string {
	if len(iri) < 2 {
		return ""
	}
	s := iri[1 : len(iri)-1]
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	return s
}

func readTurtleStatements(t *testing.T, path string) ([]*Statement, error) {
	return readTurtleStatementsWithBase(t, path, "")
}

func readTurtleStatementsWithBase(t *testing.T, path, base string) ([]*Statement, error) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	dec := NewTurtleDecoder(f)
	if base != "" {
		dec.SetBase(base)
	}
	var stmts []*Statement
	for {
		s, err := dec.Unmarshal()
		if err == io.EOF {
			return stmts, nil
		}
		if err != nil {
			return stmts, err
		}
		stmts = append(stmts, s)
	}
}

func readNTriplesStatements(t *testing.T, path string) []*Statement {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("opening %s: %v", path, err)
	}
	defer f.Close()

	dec := NewDecoder(f)
	var stmts []*Statement
	for {
		s, err := dec.Unmarshal()
		if err == io.EOF {
			return stmts
		}
		if err != nil {
			t.Fatalf("parsing %s: %v", path, err)
		}
		stmts = append(stmts, s)
	}
}

func normalizeStatements(stmts []*Statement) {
	for _, s := range stmts {
		s.Subject.Value = normalizeTermValue(s.Subject.Value)
		s.Predicate.Value = normalizeTermValue(s.Predicate.Value)
		s.Object.Value = normalizeTermValue(s.Object.Value)
	}
}

func normalizeTermValue(v string) string {
	if strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">") {
		inner := decodeNTriplesEscapes(v[1 : len(v)-1])
		return "<" + inner + ">"
	}
	if !strings.HasPrefix(v, "\"") {
		return v
	}
	closeQuote := strings.LastIndex(v[1:], "\"") + 1
	if closeQuote <= 0 {
		return v
	}
	text := decodeNTriplesEscapes(v[1:closeQuote])
	suffix := v[closeQuote+1:]
	if strings.HasPrefix(suffix, "^^<") && strings.HasSuffix(suffix, ">") {
		dtIRI := decodeNTriplesEscapes(suffix[3 : len(suffix)-1])
		return escape("\"", text, "\"") + "^^<" + dtIRI + ">"
	}
	return escape("\"", text, "\"") + suffix
}

func decodeNTriplesEscapes(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var buf strings.Builder
	buf.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			buf.WriteByte(s[i])
			continue
		}
		switch s[i+1] {
		case 't':
			buf.WriteByte('\t')
			i++
		case 'n':
			buf.WriteByte('\n')
			i++
		case 'r':
			buf.WriteByte('\r')
			i++
		case 'b':
			buf.WriteByte('\b')
			i++
		case 'f':
			buf.WriteByte('\f')
			i++
		case '"':
			buf.WriteByte('"')
			i++
		case '\\':
			buf.WriteByte('\\')
			i++
		case 'u':
			if i+5 < len(s) {
				r, err := strconv.ParseUint(s[i+2:i+6], 16, 32)
				if err == nil {
					buf.WriteRune(rune(r))
					i += 5
					continue
				}
			}
			buf.WriteByte(s[i])
		case 'U':
			if i+9 < len(s) {
				r, err := strconv.ParseUint(s[i+2:i+10], 16, 32)
				if err == nil {
					buf.WriteRune(rune(r))
					i += 9
					continue
				}
			}
			buf.WriteByte(s[i])
		default:
			buf.WriteByte(s[i])
		}
	}
	return buf.String()
}
