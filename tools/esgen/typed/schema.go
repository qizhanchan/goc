package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode"
)

// The parts of elasticsearch-specification's schema.json that are used.

type typeName struct{ Namespace, Name string }

type valueOf struct {
	Kind      string
	Type      typeName // instance_of
	Generics  []*valueOf
	Value     json.RawMessage // array_of, dictionary_of: a valueOf; literal_value: the literal
	Key       *valueOf
	SingleKey bool
	Items     []*valueOf
}

func (v *valueOf) elem() *valueOf {
	e := &valueOf{}
	if err := json.Unmarshal(v.Value, e); err != nil {
		fatalf("value of %s: %v", v.Kind, err)
	}
	return e
}

type property struct {
	Name, CodegenName, Description string
	Required                       bool
	Type                           *valueOf
	Aliases                        []string
	Deprecation                    *struct{ Version, Description string }
}

type inherits struct {
	Type     typeName
	Generics []*valueOf
}

type variants struct {
	Kind, Tag, DefaultTag string
	NonExhaustive         bool
	UntypedVariant        typeName
}

type member struct {
	Name, CodegenName, Description string
	Aliases                        []string
}

type body struct {
	Kind, CodegenName string
	Properties        []property
	Value             *valueOf
}

type typeDef struct {
	Kind              string
	Name              typeName
	Description       string
	Properties        []property
	Inherits          *inherits
	Behaviors         []inherits
	AttachedBehaviors []string
	Generics          []typeName
	Type              *valueOf
	Members           []member
	Variants          *variants
	VariantName       string
	CodegenNames      []string
	ShortcutProperty  string
	Path, Query       []property
	Body              body
	Exceptions        []struct{ StatusCodes []int }
}

type endpoint struct {
	Name, Description, DocURL string
	Request, Response         *typeName
	RequestBodyRequired       bool
	RequestMediaType          []string
	ResponseMediaType         []string
	CodegenExclude            bool
	Urls                      []struct {
		Path        string
		Methods     []string
		Deprecation json.RawMessage
	}
}

type schema struct {
	Types     []*typeDef
	Endpoints []*endpoint
	index     map[typeName]*typeDef
}

func load(file string) *schema {
	data, err := os.ReadFile(file)
	if err != nil {
		fatalf("%v", err)
	}
	s := &schema{index: map[typeName]*typeDef{}}
	if err := json.Unmarshal(data, s); err != nil {
		fatalf("%s: %v", file, err)
	}
	for _, t := range s.Types {
		s.index[t.Name] = t
	}
	return s
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "esgen/typed: "+format+"\n", args...)
	os.Exit(1)
}

// camel turns a name of the API into an exported one: "_shards" is Shards,
// "doc_count" DocCount, "95.0" N95_0.
func camel(s string) string {
	var b strings.Builder
	up := true
	for _, r := range strings.TrimLeft(s, "_") {
		switch {
		case r == '.' && b.Len() > 0 && unicode.IsDigit(rune(b.String()[b.Len()-1])):
			b.WriteByte('_')
			up = true
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			up = true
		default:
			if b.Len() == 0 && unicode.IsDigit(r) {
				b.WriteByte('N')
			}
			if up {
				r = unicode.ToUpper(r)
			}
			up = false
			b.WriteRune(r)
		}
	}
	return b.String()
}
