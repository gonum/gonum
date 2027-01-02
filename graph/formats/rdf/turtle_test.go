// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rdf

import (
	"io"
	"strings"
	"testing"
)

func TestTurtleDecoder(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []Statement
	}{
		{
			name: "prefix and simple triple",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:knows ex:Bob .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/knows>"},
					Object:    Term{Value: "<http://example.org/Bob>"},
				},
			},
		},
		{
			name: "semicolon continuation",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:knows ex:Bob ;
         ex:age "30"^^<http://www.w3.org/2001/XMLSchema#integer> .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/knows>"},
					Object:    Term{Value: "<http://example.org/Bob>"},
				},
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/age>"},
					Object:    Term{Value: `"30"^^<http://www.w3.org/2001/XMLSchema#integer>`},
				},
			},
		},
		{
			name: "comma object list",
			input: `@prefix ex: <http://example.org/> .
ex:Alice a ex:Person , ex:Agent .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: iriRDFType},
					Object:    Term{Value: "<http://example.org/Person>"},
				},
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: iriRDFType},
					Object:    Term{Value: "<http://example.org/Agent>"},
				},
			},
		},
		{
			name: "integer literal",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:age 30 .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/age>"},
					Object:    Term{Value: `"30"^^<http://www.w3.org/2001/XMLSchema#integer>`},
				},
			},
		},
		{
			name: "string literal with language tag",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:name "Alice"@en .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/name>"},
					Object:    Term{Value: `"Alice"@en`},
				},
			},
		},
		{
			name: "blank node subject",
			input: `@prefix ex: <http://example.org/> .
_:b1 ex:name "Bob" .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "_:b1"},
					Predicate: Term{Value: "<http://example.org/name>"},
					Object:    Term{Value: `"Bob"`},
				},
			},
		},
		{
			name: "full IRI without prefix",
			input: `<http://example.org/Alice> <http://example.org/knows> <http://example.org/Bob> .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/knows>"},
					Object:    Term{Value: "<http://example.org/Bob>"},
				},
			},
		},
		{
			name: "empty prefix",
			input: `@prefix : <http://example.org/> .
:Alice :knows :Bob .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/knows>"},
					Object:    Term{Value: "<http://example.org/Bob>"},
				},
			},
		},
		{
			name: "SPARQL-style PREFIX",
			input: `PREFIX ex: <http://example.org/>
ex:Alice ex:knows ex:Bob .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/knows>"},
					Object:    Term{Value: "<http://example.org/Bob>"},
				},
			},
		},
		{
			name: "comment handling",
			input: `@prefix ex: <http://example.org/> .
# This is a comment
ex:Alice ex:knows ex:Bob . # inline comment
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/knows>"},
					Object:    Term{Value: "<http://example.org/Bob>"},
				},
			},
		},
		{
			name: "boolean literal true",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:active true .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/active>"},
					Object:    Term{Value: `"true"^^<http://www.w3.org/2001/XMLSchema#boolean>`},
				},
			},
		},
		{
			name: "decimal literal",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:height 1.75 .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/height>"},
					Object:    Term{Value: `"1.75"^^<http://www.w3.org/2001/XMLSchema#decimal>`},
				},
			},
		},
		{
			name: "double literal",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:score 1.5e2 .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/score>"},
					Object:    Term{Value: `"1.5e2"^^<http://www.w3.org/2001/XMLSchema#double>`},
				},
			},
		},
		{
			name: "empty collection",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:list () .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/list>"},
					Object:    Term{Value: iriRDFNil},
				},
			},
		},
		{
			name: "collection with items",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:list ( ex:A ex:B ) .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "_:tb1"},
					Predicate: Term{Value: iriRDFFirst},
					Object:    Term{Value: "<http://example.org/A>"},
				},
				{
					Subject:   Term{Value: "_:tb1"},
					Predicate: Term{Value: iriRDFRest},
					Object:    Term{Value: "_:tb2"},
				},
				{
					Subject:   Term{Value: "_:tb2"},
					Predicate: Term{Value: iriRDFFirst},
					Object:    Term{Value: "<http://example.org/B>"},
				},
				{
					Subject:   Term{Value: "_:tb2"},
					Predicate: Term{Value: iriRDFRest},
					Object:    Term{Value: iriRDFNil},
				},
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/list>"},
					Object:    Term{Value: "_:tb1"},
				},
			},
		},
		{
			name: "blank node property list",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:knows [ ex:name "Bob" ] .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "_:tb1"},
					Predicate: Term{Value: "<http://example.org/name>"},
					Object:    Term{Value: `"Bob"`},
				},
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/knows>"},
					Object:    Term{Value: "_:tb1"},
				},
			},
		},
		{
			name: "escaped string",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:desc "line1\nline2" .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/desc>"},
					Object:    Term{Value: `"line1\nline2"`},
				},
			},
		},
		{
			name: "trailing semicolon before dot",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:knows ex:Bob ;
.
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/knows>"},
					Object:    Term{Value: "<http://example.org/Bob>"},
				},
			},
		},
		{
			name: "datatype with prefixed name",
			input: `@prefix ex: <http://example.org/> .
@prefix xsd: <http://www.w3.org/2001/XMLSchema#> .
ex:Alice ex:age "30"^^xsd:integer .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/age>"},
					Object:    Term{Value: `"30"^^<http://www.w3.org/2001/XMLSchema#integer>`},
				},
			},
		},
		{
			name: "long string literal",
			input: `@prefix ex: <http://example.org/> .
ex:Alice ex:desc """This is a
multi-line string""" .
`,
			want: []Statement{
				{
					Subject:   Term{Value: "<http://example.org/Alice>"},
					Predicate: Term{Value: "<http://example.org/desc>"},
					Object:    Term{Value: `"This is a\nmulti-line string"`},
				},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dec := NewTurtleDecoder(strings.NewReader(test.input))
			var got []Statement
			for {
				s, err := dec.Unmarshal()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("Unmarshal() error: %v", err)
				}
				got = append(got, *s)
			}
			if len(got) != len(test.want) {
				t.Fatalf("got %d statements, want %d", len(got), len(test.want))
			}
			for i := range got {
				if got[i].Subject.Value != test.want[i].Subject.Value {
					t.Errorf("statement %d: Subject.Value = %q; want %q", i, got[i].Subject.Value, test.want[i].Subject.Value)
				}
				if got[i].Predicate.Value != test.want[i].Predicate.Value {
					t.Errorf("statement %d: Predicate.Value = %q; want %q", i, got[i].Predicate.Value, test.want[i].Predicate.Value)
				}
				if got[i].Object.Value != test.want[i].Object.Value {
					t.Errorf("statement %d: Object.Value = %q; want %q", i, got[i].Object.Value, test.want[i].Object.Value)
				}
			}
			for i, s := range got {
				if s.Subject.UID == 0 {
					t.Errorf("statement %d: subject %q has UID 0", i, s.Subject.Value)
				}
				if s.Predicate.UID == 0 {
					t.Errorf("statement %d: predicate %q has UID 0", i, s.Predicate.Value)
				}
				if s.Object.UID == 0 {
					t.Errorf("statement %d: object %q has UID 0", i, s.Object.Value)
				}
			}
		})
	}
}

func TestTurtleDecoderTerms(t *testing.T) {
	input := `@prefix ex: <http://example.org/> .
ex:Alice ex:knows ex:Bob .
ex:Bob ex:knows ex:Alice .
`
	dec := NewTurtleDecoder(strings.NewReader(input))
	for {
		_, err := dec.Unmarshal()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Unmarshal() error: %v", err)
		}
	}
	terms := dec.Terms()
	if len(terms) == 0 {
		t.Fatal("Terms() returned empty map")
	}
	aliceID, ok := terms["<http://example.org/Alice>"]
	if !ok {
		t.Fatal("Terms() missing Alice")
	}
	bobID, ok := terms["<http://example.org/Bob>"]
	if !ok {
		t.Fatal("Terms() missing Bob")
	}
	if aliceID == bobID {
		t.Errorf("Alice and Bob have the same ID: %d", aliceID)
	}
}

func TestTurtleDecoderReset(t *testing.T) {
	input1 := `@prefix ex: <http://example.org/> .
ex:Alice ex:knows ex:Bob .
`
	input2 := `@prefix ex: <http://example.org/> .
ex:Carol ex:knows ex:Dave .
`
	dec := NewTurtleDecoder(strings.NewReader(input1))
	s, err := dec.Unmarshal()
	if err != nil {
		t.Fatalf("first Unmarshal() error: %v", err)
	}
	if s.Subject.Value != "<http://example.org/Alice>" {
		t.Errorf("first subject = %q, want Alice", s.Subject.Value)
	}

	dec.Reset(strings.NewReader(input2))
	s, err = dec.Unmarshal()
	if err != nil {
		t.Fatalf("second Unmarshal() error: %v", err)
	}
	if s.Subject.Value != "<http://example.org/Carol>" {
		t.Errorf("second subject = %q, want Carol", s.Subject.Value)
	}
	if s.Subject.UID <= 0 {
		t.Errorf("second subject UID = %d, want > 0", s.Subject.UID)
	}
}

func TestTurtleDecoderOntology(t *testing.T) {
	input := `@prefix owl:  <http://www.w3.org/2002/07/owl#> .
@prefix rdf:  <http://www.w3.org/1999/02/22-rdf-syntax-ns#> .
@prefix rdfs: <http://www.w3.org/2000/01/rdf-schema#> .
@prefix xsd:  <http://www.w3.org/2001/XMLSchema#> .
@prefix book: <http://example.org/book/ontology#> .

book:Entity a owl:Class ;
    rdfs:label "Entity" ;
    rdfs:comment "Any named entity in the knowledge graph." .

book:Person a owl:Class ;
    rdfs:subClassOf book:Entity ;
    rdfs:label "Person" .

book:PredicateType a owl:Class ;
    rdfs:label "Predicate Type" ;
    owl:oneOf ( book:ActionPredicate book:AttributePredicate ) .

book:ActionPredicate a owl:NamedIndividual , book:PredicateType ;
    rdfs:label "Action" .

book:hasSubject a owl:ObjectProperty ;
    rdfs:domain book:Claim ;
    rdfs:range book:Entity ;
    rdfs:comment "The primary entity a claim is about." .
`
	dec := NewTurtleDecoder(strings.NewReader(input))
	var count int
	for {
		_, err := dec.Unmarshal()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Unmarshal() error at statement %d: %v", count, err)
		}
		count++
	}
	if count == 0 {
		t.Fatal("no statements decoded from ontology fragment")
	}
	t.Logf("decoded %d statements from ontology fragment", count)
}

func TestTurtleDecoderInstances(t *testing.T) {
	input := `@prefix owl:  <http://www.w3.org/2002/07/owl#> .
@prefix rdfs: <http://www.w3.org/2000/01/rdf-schema#> .
@prefix xsd:  <http://www.w3.org/2001/XMLSchema#> .
@prefix book: <http://example.org/book/ontology#> .
@prefix data: <http://example.org/book/data#> .

data:person_meyer_lansky a owl:NamedIndividual , book:Person ;
    book:canonicalName "Meyer Lansky" ;
    book:bookId "person_meyer_lansky" ;
    rdfs:label "Meyer Lansky" ;
    book:alias "Little Man" ;
    book:entityDescription "Organized crime figure." .

data:claim_v1_ch01_p0010_c001 a owl:NamedIndividual , book:Claim ;
    book:content "Luciano's protection operation was tantamount to extortion" ;
    book:hasSubject data:person_lucky_luciano ;
    book:hasEpistemicStatus book:Asserted ;
    book:assertionOrder 1 ;
    book:paragraphId "v1_ch01_p0010" ;
    rdfs:label "claim_v1_ch01_p0010_c001" .
`
	dec := NewTurtleDecoder(strings.NewReader(input))
	var count int
	for {
		_, err := dec.Unmarshal()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Unmarshal() error at statement %d: %v", count, err)
		}
		count++
	}
	if count == 0 {
		t.Fatal("no statements decoded from instance fragment")
	}
	t.Logf("decoded %d statements from instance fragment", count)
}
