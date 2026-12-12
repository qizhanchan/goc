// Examples for regexp, run against Go's package (example_test.go) and
// goc's (example_test.goc). The first ones are Go's own examples; the
// others print the results of every method over the tables of Go's
// find_test.go and all_test.go, and check testdata/re2-search.txt (from
// Go's tree) the way Go's TestRE2Search does.
package regexp_test

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func B(s string) []byte { return []byte(s) }

func Example() {
	// Compile the expression once, usually at init time.
	// Use raw strings to avoid having to quote the backslashes.
	var validID = regexp.MustCompile(`^[a-z]+\[[0-9]+\]$`)

	fmt.Println(validID.MatchString("adam[23]"))
	fmt.Println(validID.MatchString("eve[7]"))
	fmt.Println(validID.MatchString("Job[48]"))
	fmt.Println(validID.MatchString("snakey"))
	// Output:
	// true
	// true
	// false
	// false
}

func ExampleMatch() {
	matched, err := regexp.Match(`foo.*`, B(`seafood`))
	fmt.Println(matched, err)
	matched, err = regexp.Match(`bar.*`, B(`seafood`))
	fmt.Println(matched, err)
	matched, err = regexp.Match(`a(b`, B(`seafood`))
	fmt.Println(matched, err)
	// Output:
	// true <nil>
	// false <nil>
	// false error parsing regexp: missing closing ): `a(b`
}

func ExampleMatchString() {
	matched, err := regexp.MatchString(`foo.*`, "seafood")
	fmt.Println(matched, err)
	matched, err = regexp.MatchString(`bar.*`, "seafood")
	fmt.Println(matched, err)
	matched, err = regexp.MatchString(`a(b`, "seafood")
	fmt.Println(matched, err)
	// Output:
	// true <nil>
	// false <nil>
	// false error parsing regexp: missing closing ): `a(b`
}

func ExampleQuoteMeta() {
	fmt.Println(regexp.QuoteMeta(`Escaping symbols like: .+*?()|[]{}^$`))
	// Output:
	// Escaping symbols like: \.\+\*\?\(\)\|\[\]\{\}\^\$
}

func ExampleRegexp_Find() {
	re := regexp.MustCompile(`foo.?`)
	fmt.Printf("%q\n", re.Find(B(`seafood fool`)))
	// Output:
	// "food"
}

func ExampleRegexp_FindAll() {
	re := regexp.MustCompile(`foo.?`)
	fmt.Printf("%q\n", re.FindAll(B(`seafood fool`), -1))
	// Output:
	// ["food" "fool"]
}

func ExampleRegexp_FindAllSubmatch() {
	re := regexp.MustCompile(`foo(.?)`)
	fmt.Printf("%q\n", re.FindAllSubmatch(B(`seafood fool`), -1))
	// Output:
	// [["food" "d"] ["fool" "l"]]
}

func ExampleRegexp_FindSubmatch() {
	re := regexp.MustCompile(`foo(.?)`)
	fmt.Printf("%q\n", re.FindSubmatch(B(`seafood fool`)))
	// Output:
	// ["food" "d"]
}

func ExampleRegexp_Match() {
	re := regexp.MustCompile(`foo.?`)
	fmt.Println(re.Match(B(`seafood fool`)))
	fmt.Println(re.Match(B(`something else`)))
	// Output:
	// true
	// false
}

func ExampleRegexp_FindString() {
	re := regexp.MustCompile(`foo.?`)
	fmt.Printf("%q\n", re.FindString("seafood fool"))
	fmt.Printf("%q\n", re.FindString("meat"))
	// Output:
	// "food"
	// ""
}

func ExampleRegexp_FindStringIndex() {
	re := regexp.MustCompile(`ab?`)
	fmt.Println(re.FindStringIndex("tablett"))
	fmt.Println(len(re.FindStringIndex("foo")) == 0)
	// Output:
	// [1 3]
	// true
}

func ExampleRegexp_FindStringSubmatch() {
	re := regexp.MustCompile(`a(x*)b(y|z)c`)
	fmt.Printf("%q\n", re.FindStringSubmatch("-axxxbyc-"))
	fmt.Printf("%q\n", re.FindStringSubmatch("-abzc-"))
	// Output:
	// ["axxxbyc" "xxx" "y"]
	// ["abzc" "" "z"]
}

func ExampleRegexp_FindAllString() {
	re := regexp.MustCompile(`a.`)
	fmt.Println(re.FindAllString("paranormal", -1))
	fmt.Println(re.FindAllString("paranormal", 2))
	fmt.Println(re.FindAllString("graal", -1))
	fmt.Println(re.FindAllString("none", -1))
	// Output:
	// [ar an al]
	// [ar an]
	// [aa]
	// []
}

func ExampleRegexp_FindAllStringSubmatch() {
	re := regexp.MustCompile(`a(x*)b`)
	fmt.Printf("%q\n", re.FindAllStringSubmatch("-ab-", -1))
	fmt.Printf("%q\n", re.FindAllStringSubmatch("-axxb-", -1))
	fmt.Printf("%q\n", re.FindAllStringSubmatch("-ab-axb-", -1))
	fmt.Printf("%q\n", re.FindAllStringSubmatch("-axxb-ab-", -1))
	// Output:
	// [["ab" ""]]
	// [["axxb" "xx"]]
	// [["ab" ""] ["axb" "x"]]
	// [["axxb" "xx"] ["ab" ""]]
}

func ExampleRegexp_FindAllStringSubmatchIndex() {
	re := regexp.MustCompile(`a(x*)b`)
	// Indices:
	//    01234567   012345678
	//    -ab-axb-   -axxb-ab-
	fmt.Println(re.FindAllStringSubmatchIndex("-ab-", -1))
	fmt.Println(re.FindAllStringSubmatchIndex("-axxb-", -1))
	fmt.Println(re.FindAllStringSubmatchIndex("-ab-axb-", -1))
	fmt.Println(re.FindAllStringSubmatchIndex("-axxb-ab-", -1))
	fmt.Println(re.FindAllStringSubmatchIndex("-foo-", -1))
	// Output:
	// [[1 3 2 2]]
	// [[1 5 2 4]]
	// [[1 3 2 2] [4 7 5 6]]
	// [[1 5 2 4] [6 8 7 7]]
	// []
}

func ExampleRegexp_FindSubmatchIndex() {
	re := regexp.MustCompile(`a(x*)b`)
	// Indices:
	//    01234567   012345678
	//    -ab-axb-   -axxb-ab-
	fmt.Println(re.FindSubmatchIndex(B("-ab-")))
	fmt.Println(re.FindSubmatchIndex(B("-axxb-")))
	fmt.Println(re.FindSubmatchIndex(B("-ab-axb-")))
	fmt.Println(re.FindSubmatchIndex(B("-axxb-ab-")))
	fmt.Println(re.FindSubmatchIndex(B("-foo-")))
	// Output:
	// [1 3 2 2]
	// [1 5 2 4]
	// [1 3 2 2]
	// [1 5 2 4]
	// []
}

func ExampleRegexp_Longest() {
	re := regexp.MustCompile(`a(|b)`)
	fmt.Println(re.FindString("ab"))
	re.Longest()
	fmt.Println(re.FindString("ab"))
	// Output:
	// a
	// ab
}

func ExampleRegexp_MatchString() {
	re := regexp.MustCompile(`(gopher){2}`)
	fmt.Println(re.MatchString("gopher"))
	fmt.Println(re.MatchString("gophergopher"))
	fmt.Println(re.MatchString("gophergophergopher"))
	// Output:
	// false
	// true
	// true
}

func ExampleRegexp_NumSubexp() {
	re0 := regexp.MustCompile(`a.`)
	fmt.Printf("%d\n", re0.NumSubexp())

	re := regexp.MustCompile(`(.*)((a)b)(.*)a`)
	fmt.Println(re.NumSubexp())
	// Output:
	// 0
	// 4
}

func ExampleRegexp_ReplaceAll() {
	re := regexp.MustCompile(`a(x*)b`)
	fmt.Printf("%s\n", re.ReplaceAll(B("-ab-axxb-"), B("T")))
	fmt.Printf("%s\n", re.ReplaceAll(B("-ab-axxb-"), B("$1")))
	fmt.Printf("%s\n", re.ReplaceAll(B("-ab-axxb-"), B("$1W")))
	fmt.Printf("%s\n", re.ReplaceAll(B("-ab-axxb-"), B("${1}W")))

	re2 := regexp.MustCompile(`a(?P<1W>x*)b`)
	fmt.Printf("%s\n", re2.ReplaceAll(B("-ab-axxb-"), B("$1W")))
	fmt.Printf("%s\n", re2.ReplaceAll(B("-ab-axxb-"), B("${1}W")))
	// Output:
	// -T-T-
	// --xx-
	// ---
	// -W-xxW-
	// --xx-
	// -W-xxW-
}

func ExampleRegexp_ReplaceAllLiteralString() {
	re := regexp.MustCompile(`a(x*)b`)
	fmt.Println(re.ReplaceAllLiteralString("-ab-axxb-", "T"))
	fmt.Println(re.ReplaceAllLiteralString("-ab-axxb-", "$1"))
	fmt.Println(re.ReplaceAllLiteralString("-ab-axxb-", "${1}"))
	// Output:
	// -T-T-
	// -$1-$1-
	// -${1}-${1}-
}

func ExampleRegexp_ReplaceAllString() {
	re := regexp.MustCompile(`a(x*)b`)
	fmt.Println(re.ReplaceAllString("-ab-axxb-", "T"))
	fmt.Println(re.ReplaceAllString("-ab-axxb-", "$1"))
	fmt.Println(re.ReplaceAllString("-ab-axxb-", "$1W"))
	fmt.Println(re.ReplaceAllString("-ab-axxb-", "${1}W"))

	re2 := regexp.MustCompile(`a(?P<1W>x*)b`)
	fmt.Printf("%s\n", re2.ReplaceAllString("-ab-axxb-", "$1W"))
	fmt.Println(re.ReplaceAllString("-ab-axxb-", "${1}W"))
	// Output:
	// -T-T-
	// --xx-
	// ---
	// -W-xxW-
	// --xx-
	// -W-xxW-
}

func ExampleRegexp_ReplaceAllStringFunc() {
	re := regexp.MustCompile(`[^aeiou]`)
	fmt.Println(re.ReplaceAllStringFunc("seafood fool", strings.ToUpper))
	// Output:
	// SeaFooD FooL
}

func ExampleRegexp_SubexpNames() {
	re := regexp.MustCompile(`(?P<first>[a-zA-Z]+) (?P<last>[a-zA-Z]+)`)
	fmt.Println(re.MatchString("Alan Turing"))
	fmt.Printf("%q\n", re.SubexpNames())
	reversed := fmt.Sprintf("${%s} ${%s}", re.SubexpNames()[2], re.SubexpNames()[1])
	fmt.Println(reversed)
	fmt.Println(re.ReplaceAllString("Alan Turing", reversed))
	// Output:
	// true
	// ["" "first" "last"]
	// ${last} ${first}
	// Turing Alan
}

func ExampleRegexp_SubexpIndex() {
	re := regexp.MustCompile(`(?P<first>[a-zA-Z]+) (?P<last>[a-zA-Z]+)`)
	fmt.Println(re.MatchString("Alan Turing"))
	matches := re.FindStringSubmatch("Alan Turing")
	lastIndex := re.SubexpIndex("last")
	fmt.Printf("last => %d\n", lastIndex)
	fmt.Println(matches[lastIndex])
	// Output:
	// true
	// last => 2
	// Turing
}

func ExampleRegexp_Split() {
	a := regexp.MustCompile(`a`)
	fmt.Println(a.Split("banana", -1))
	fmt.Println(a.Split("banana", 0))
	fmt.Println(a.Split("banana", 1))
	fmt.Println(a.Split("banana", 2))
	zp := regexp.MustCompile(`z+`)
	fmt.Println(zp.Split("pizza", -1))
	fmt.Println(zp.Split("pizza", 0))
	fmt.Println(zp.Split("pizza", 1))
	fmt.Println(zp.Split("pizza", 2))
	// Output:
	// [b n n ]
	// []
	// [banana]
	// [b nana]
	// [pi a]
	// []
	// [pizza]
	// [pi a]
}

func ExampleRegexp_Expand() {
	content := B(`
	# comment line
	option1: value1
	option2: value2

	# another comment line
	option3: value3
`)

	// Regex pattern captures "key: value" pair from the content.
	pattern := regexp.MustCompile(`(?m)(?P<key>\w+):\s+(?P<value>\w+)$`)

	// Template to convert "key: value" to "key=value" by
	// referencing the values captured by the regex pattern.
	template := B("$key=$value\n")

	result := []byte{}

	// For each match of the regex in the content.
	for _, submatches := range pattern.FindAllSubmatchIndex(content, -1) {
		// Apply the captured submatches to the template and append the output
		// to the result.
		result = pattern.Expand(result, template, content, submatches[:])
	}
	fmt.Println(string(result))
	// Output:
	// option1=value1
	// option2=value2
	// option3=value3
}

func ExampleRegexp_ExpandString() {
	content := `
	# comment line
	option1: value1
	option2: value2

	# another comment line
	option3: value3
`

	// Regex pattern captures "key: value" pair from the content.
	pattern := regexp.MustCompile(`(?m)(?P<key>\w+):\s+(?P<value>\w+)$`)

	// Template to convert "key: value" to "key=value" by
	// referencing the values captured by the regex pattern.
	template := "$key=$value\n"

	result := []byte{}

	// For each match of the regex in the content.
	for _, submatches := range pattern.FindAllStringSubmatchIndex(content, -1) {
		// Apply the captured submatches to the template and append the output
		// to the result.
		result = pattern.ExpandString(result, template, content, submatches[:])
	}
	fmt.Println(string(result))
	// Output:
	// option1=value1
	// option2=value2
	// option3=value3
}

func ExampleRegexp_FindIndex() {
	content := B(`
	# comment line
	option1: value1
	option2: value2
`)
	// Regex pattern captures "key: value" pair from the content.
	pattern := regexp.MustCompile(`(?m)(?P<key>\w+):\s+(?P<value>\w+)$`)

	loc := pattern.FindIndex(content)
	fmt.Println(loc)
	fmt.Println(string(content[loc[0]:loc[1]]))
	// Output:
	// [18 33]
	// option1: value1
}

func ExampleRegexp_FindAllSubmatchIndex() {
	content := B(`
	# comment line
	option1: value1
	option2: value2
`)
	// Regex pattern captures "key: value" pair from the content.
	pattern := regexp.MustCompile(`(?m)(?P<key>\w+):\s+(?P<value>\w+)$`)
	allIndexes := pattern.FindAllSubmatchIndex(content, -1)
	for _, loc := range allIndexes {
		fmt.Println(loc)
		fmt.Println(string(content[loc[0]:loc[1]]))
		fmt.Println(string(content[loc[2]:loc[3]]))
		fmt.Println(string(content[loc[4]:loc[5]]))
	}
	// Output:
	// [18 33 18 25 27 33]
	// option1: value1
	// option1
	// value1
	// [35 50 35 42 44 50]
	// option2: value2
	// option2
	// value2
}

func ExampleRegexp_FindAllIndex() {
	content := B("London")
	re := regexp.MustCompile(`o.`)
	fmt.Println(re.FindAllIndex(content, 1))
	fmt.Println(re.FindAllIndex(content, -1))
	// Output:
	// [[1 3]]
	// [[1 3] [4 6]]
}

type findTest struct {
	pat  string
	text string
	max  int
}

// checksum folds the match positions into one number (for long outputs).
func checksum(ms [][]int) int {
	h := 0
	for _, m := range ms {
		for _, x := range m {
			h = (h*31 + x + 7) % 1000000007
		}
		h = (h*17 + 1) % 1000000007
	}
	return h
}

// Every method on the patterns and texts of Go's find_test.go; the long
// text makes the searches use the NFA instead of the backtracker.
func Example_findTests() {
	for _, t := range findTests {
		re := regexp.MustCompile(t.pat)
		bt := B(t.text)
		fmt.Printf("%q %q %d: %v %v\n", t.pat, t.text, t.max, re.String() == t.pat, re.FindAllStringSubmatchIndex(t.text, t.max))
		fmt.Printf("  %q %q %v %v %q\n", re.FindString(t.text), re.FindStringSubmatch(t.text), re.FindStringIndex(t.text),
			re.FindStringSubmatchIndex(t.text), re.FindAllString(t.text, t.max))
		fmt.Printf("  %v %q %q %v %v\n", re.MatchString(t.text), re.Find(bt), re.FindSubmatch(bt), re.FindIndex(bt), re.FindSubmatchIndex(bt))
		fmt.Printf("  %q %v %q %v %v\n", re.FindAll(bt, t.max), re.FindAllIndex(bt, t.max), re.FindAllSubmatch(bt, t.max),
			re.FindAllSubmatchIndex(bt, t.max), re.FindAllStringIndex(t.text, t.max))
		fmt.Printf("  %q %v\n", re.FindAllStringSubmatch(t.text, t.max), re.Match(bt))
		long := strings.Repeat(t.text+"#", 70000/(len(t.text)+1)+1)
		all := re.FindAllStringSubmatchIndex(long, -1)
		fmt.Printf("  long: %v %d %d %v\n", re.MatchString(long), len(all), checksum(all), re.FindStringSubmatchIndex(long))
		if p, err := regexp.CompilePOSIX(t.pat); err != nil {
			fmt.Println("  posix:", err)
		} else {
			lall := p.FindAllStringSubmatchIndex(long, -1)
			fmt.Printf("  posix: %v %d %d\n", p.FindAllStringSubmatchIndex(t.text, t.max), len(lall), checksum(lall))
		}
	}
	// Output:
	// "" "" -1: true [[0 0]]
	//   "" [""] [0 0] [0 0] [""]
	//   true "" [""] [0 0] [0 0]
	//   [""] [[0 0]] [[""]] [[0 0]] [[0 0]]
	//   [[""]] true
	//   long: true 70002 679936158 [0 0]
	//   posix: [[0 0]] 70002 679936158
	// "^abcdefg" "abcdefg" -1: true [[0 7]]
	//   "abcdefg" ["abcdefg"] [0 7] [0 7] ["abcdefg"]
	//   true "abcdefg" ["abcdefg"] [0 7] [0 7]
	//   ["abcdefg"] [[0 7]] [["abcdefg"]] [[0 7]] [[0 7]]
	//   [["abcdefg"]] true
	//   long: true 1 3928 [0 7]
	//   posix: [[0 7]] 1 3928
	// "a+" "baaab" -1: true [[1 4]]
	//   "aaa" ["aaa"] [1 4] [1 4] ["aaa"]
	//   true "aaa" ["aaa"] [1 4] [1 4]
	//   ["aaa"] [[1 4]] [["aaa"]] [[1 4]] [[1 4]]
	//   [["aaa"]] true
	//   long: true 11667 529459002 [1 4]
	//   posix: [[1 4]] 11667 529459002
	// "a" "bababaab" -1: true [[1 2] [3 4] [5 6] [6 7]]
	//   "a" ["a"] [1 2] [1 2] ["a" "a" "a" "a"]
	//   true "a" ["a"] [1 2] [1 2]
	//   ["a" "a" "a" "a"] [[1 2] [3 4] [5 6] [6 7]] [["a"] ["a"] ["a"] ["a"]] [[1 2] [3 4] [5 6] [6 7]] [[1 2] [3 4] [5 6] [6 7]]
	//   [["a"] ["a"] ["a"] ["a"]] true
	//   long: true 31112 812768023 [1 2]
	//   posix: [[1 2] [3 4] [5 6] [6 7]] 31112 812768023
	// "a" "bababaab" 0: true []
	//   "a" ["a"] [1 2] [1 2] []
	//   true "a" ["a"] [1 2] [1 2]
	//   [] [] [] [] []
	//   [] true
	//   long: true 31112 812768023 [1 2]
	//   posix: [] 31112 812768023
	// "a" "bababaab" 1: true [[1 2]]
	//   "a" ["a"] [1 2] [1 2] ["a"]
	//   true "a" ["a"] [1 2] [1 2]
	//   ["a"] [[1 2]] [["a"]] [[1 2]] [[1 2]]
	//   [["a"]] true
	//   long: true 31112 812768023 [1 2]
	//   posix: [[1 2]] 31112 812768023
	// "a" "bababaab" 2: true [[1 2] [3 4]]
	//   "a" ["a"] [1 2] [1 2] ["a" "a"]
	//   true "a" ["a"] [1 2] [1 2]
	//   ["a" "a"] [[1 2] [3 4]] [["a"] ["a"]] [[1 2] [3 4]] [[1 2] [3 4]]
	//   [["a"] ["a"]] true
	//   long: true 31112 812768023 [1 2]
	//   posix: [[1 2] [3 4]] 31112 812768023
	// "a" "bababaab" 3: true [[1 2] [3 4] [5 6]]
	//   "a" ["a"] [1 2] [1 2] ["a" "a" "a"]
	//   true "a" ["a"] [1 2] [1 2]
	//   ["a" "a" "a"] [[1 2] [3 4] [5 6]] [["a"] ["a"] ["a"]] [[1 2] [3 4] [5 6]] [[1 2] [3 4] [5 6]]
	//   [["a"] ["a"] ["a"]] true
	//   long: true 31112 812768023 [1 2]
	//   posix: [[1 2] [3 4] [5 6]] 31112 812768023
	// "a" "bababaab" 4: true [[1 2] [3 4] [5 6] [6 7]]
	//   "a" ["a"] [1 2] [1 2] ["a" "a" "a" "a"]
	//   true "a" ["a"] [1 2] [1 2]
	//   ["a" "a" "a" "a"] [[1 2] [3 4] [5 6] [6 7]] [["a"] ["a"] ["a"] ["a"]] [[1 2] [3 4] [5 6] [6 7]] [[1 2] [3 4] [5 6] [6 7]]
	//   [["a"] ["a"] ["a"] ["a"]] true
	//   long: true 31112 812768023 [1 2]
	//   posix: [[1 2] [3 4] [5 6] [6 7]] 31112 812768023
	// "a" "bababaab" 5: true [[1 2] [3 4] [5 6] [6 7]]
	//   "a" ["a"] [1 2] [1 2] ["a" "a" "a" "a"]
	//   true "a" ["a"] [1 2] [1 2]
	//   ["a" "a" "a" "a"] [[1 2] [3 4] [5 6] [6 7]] [["a"] ["a"] ["a"] ["a"]] [[1 2] [3 4] [5 6] [6 7]] [[1 2] [3 4] [5 6] [6 7]]
	//   [["a"] ["a"] ["a"] ["a"]] true
	//   long: true 31112 812768023 [1 2]
	//   posix: [[1 2] [3 4] [5 6] [6 7]] 31112 812768023
	// "abcd.." "abcdef" -1: true [[0 6]]
	//   "abcdef" ["abcdef"] [0 6] [0 6] ["abcdef"]
	//   true "abcdef" ["abcdef"] [0 6] [0 6]
	//   ["abcdef"] [[0 6]] [["abcdef"]] [[0 6]] [[0 6]]
	//   [["abcdef"]] true
	//   long: true 10001 731084002 [0 6]
	//   posix: [[0 6]] 10001 731084002
	// "a" "a" -1: true [[0 1]]
	//   "a" ["a"] [0 1] [0 1] ["a"]
	//   true "a" ["a"] [0 1] [0 1]
	//   ["a"] [[0 1]] [["a"]] [[0 1]] [[0 1]]
	//   [["a"]] true
	//   long: true 35001 308312382 [0 1]
	//   posix: [[0 1]] 35001 308312382
	// "x" "y" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: false 0 0 []
	//   posix: [] 0 0
	// "b" "abc" -1: true [[1 2]]
	//   "b" ["b"] [1 2] [1 2] ["b"]
	//   true "b" ["b"] [1 2] [1 2]
	//   ["b"] [[1 2]] [["b"]] [[1 2]] [[1 2]]
	//   [["b"]] true
	//   long: true 17501 63765458 [1 2]
	//   posix: [[1 2]] 17501 63765458
	// "." "a" -1: true [[0 1]]
	//   "a" ["a"] [0 1] [0 1] ["a"]
	//   true "a" ["a"] [0 1] [0 1]
	//   ["a"] [[0 1]] [["a"]] [[0 1]] [[0 1]]
	//   [["a"]] true
	//   long: true 70002 803051834 [0 1]
	//   posix: [[0 1]] 70002 803051834
	// ".*" "abcdef" -1: true [[0 6]]
	//   "abcdef" ["abcdef"] [0 6] [0 6] ["abcdef"]
	//   true "abcdef" ["abcdef"] [0 6] [0 6]
	//   ["abcdef"] [[0 6]] [["abcdef"]] [[0 6]] [[0 6]]
	//   [["abcdef"]] true
	//   long: true 1 1193928 [0 70007]
	//   posix: [[0 6]] 1 1193928
	// "^" "abcde" -1: true [[0 0]]
	//   "" [""] [0 0] [0 0] [""]
	//   true "" [""] [0 0] [0 0]
	//   [""] [[0 0]] [[""]] [[0 0]] [[0 0]]
	//   [[""]] true
	//   long: true 1 3809 [0 0]
	//   posix: [[0 0]] 1 3809
	// "$" "abcde" -1: true [[5 5]]
	//   "" [""] [5 5] [5 5] [""]
	//   true "" [""] [5 5] [5 5]
	//   [""] [[5 5]] [[""]] [[5 5]] [[5 5]]
	//   [[""]] true
	//   long: true 1 38084897 [70002 70002]
	//   posix: [[5 5]] 1 38084897
	// "^abcd$" "abcd" -1: true [[0 4]]
	//   "abcd" ["abcd"] [0 4] [0 4] ["abcd"]
	//   true "abcd" ["abcd"] [0 4] [0 4]
	//   ["abcd"] [[0 4]] [["abcd"]] [[0 4]] [[0 4]]
	//   [["abcd"]] true
	//   long: false 0 0 []
	//   posix: [[0 4]] 0 0
	// "^bcd'" "abcdef" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: false 0 0 []
	//   posix: [] 0 0
	// "^abcd$" "abcde" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: false 0 0 []
	//   posix: [] 0 0
	// "a+" "baaab" -1: true [[1 4]]
	//   "aaa" ["aaa"] [1 4] [1 4] ["aaa"]
	//   true "aaa" ["aaa"] [1 4] [1 4]
	//   ["aaa"] [[1 4]] [["aaa"]] [[1 4]] [[1 4]]
	//   [["aaa"]] true
	//   long: true 11667 529459002 [1 4]
	//   posix: [[1 4]] 11667 529459002
	// "a*" "baaab" -1: true [[0 0] [1 4] [5 5]]
	//   "" [""] [0 0] [0 0] ["" "aaa" ""]
	//   true "" [""] [0 0] [0 0]
	//   ["" "aaa" ""] [[0 0] [1 4] [5 5]] [[""] ["aaa"] [""]] [[0 0] [1 4] [5 5]] [[0 0] [1 4] [5 5]]
	//   [[""] ["aaa"] [""]] true
	//   long: true 35002 327915439 [0 0]
	//   posix: [[0 0] [1 4] [5 5]] 35002 327915439
	// "[a-z]+" "abcd" -1: true [[0 4]]
	//   "abcd" ["abcd"] [0 4] [0 4] ["abcd"]
	//   true "abcd" ["abcd"] [0 4] [0 4]
	//   ["abcd"] [[0 4]] [["abcd"]] [[0 4]] [[0 4]]
	//   [["abcd"]] true
	//   long: true 14001 567553513 [0 4]
	//   posix: [[0 4]] 14001 567553513
	// "[^a-z]+" "ab1234cd" -1: true [[2 6]]
	//   "1234" ["1234"] [2 6] [2 6] ["1234"]
	//   true "1234" ["1234"] [2 6] [2 6]
	//   ["1234"] [[2 6]] [["1234"]] [[2 6]] [[2 6]]
	//   [["1234"]] true
	//   long: true 15556 308948209 [2 6]
	//   posix: [[2 6]] 15556 308948209
	// "[a\\-\\]z]+" "az]-bcz" -1: true [[0 4] [6 7]]
	//   "az]-" ["az]-"] [0 4] [0 4] ["az]-" "z"]
	//   true "az]-" ["az]-"] [0 4] [0 4]
	//   ["az]-" "z"] [[0 4] [6 7]] [["az]-"] ["z"]] [[0 4] [6 7]] [[0 4] [6 7]]
	//   [["az]-"] ["z"]] true
	//   long: true 17502 333877952 [0 4]
	//   posix: [[0 4] [6 7]] 17502 333877952
	// "[^\\n]+" "abcd\n" -1: true [[0 4]]
	//   "abcd" ["abcd"] [0 4] [0 4] ["abcd"]
	//   true "abcd" ["abcd"] [0 4] [0 4]
	//   ["abcd"] [[0 4]] [["abcd"]] [[0 4]] [[0 4]]
	//   [["abcd"]] true
	//   long: true 11668 512354426 [0 4]
	//   posix: [[0 4]] 11668 512354426
	// "[日本語]+" "日本語日本語" -1: true [[0 18]]
	//   "日本語日本語" ["日本語日本語"] [0 18] [0 18] ["日本語日本語"]
	//   true "日本語日本語" ["日本語日本語"] [0 18] [0 18]
	//   ["日本語日本語"] [[0 18]] [["日本語日本語"]] [[0 18]] [[0 18]]
	//   [["日本語日本語"]] true
	//   long: true 3685 685182509 [0 18]
	//   posix: [[0 18]] 3685 685182509
	// "日本語+" "日本語" -1: true [[0 9]]
	//   "日本語" ["日本語"] [0 9] [0 9] ["日本語"]
	//   true "日本語" ["日本語"] [0 9] [0 9]
	//   ["日本語"] [[0 9]] [["日本語"]] [[0 9]] [[0 9]]
	//   [["日本語"]] true
	//   long: true 7001 946923725 [0 9]
	//   posix: [[0 9]] 7001 946923725
	// "日本語+" "日本語語語語" -1: true [[0 18]]
	//   "日本語語語語" ["日本語語語語"] [0 18] [0 18] ["日本語語語語"]
	//   true "日本語語語語" ["日本語語語語"] [0 18] [0 18]
	//   ["日本語語語語"] [[0 18]] [["日本語語語語"]] [[0 18]] [[0 18]]
	//   [["日本語語語語"]] true
	//   long: true 3685 685182509 [0 18]
	//   posix: [[0 18]] 3685 685182509
	// "()" "" -1: true [[0 0 0 0]]
	//   "" ["" ""] [0 0] [0 0 0 0] [""]
	//   true "" ["" ""] [0 0] [0 0 0 0]
	//   [""] [[0 0]] [["" ""]] [[0 0 0 0]] [[0 0]]
	//   [["" ""]] true
	//   long: true 70002 357126402 [0 0 0 0]
	//   posix: [[0 0 0 0]] 70002 357126402
	// "(a)" "a" -1: true [[0 1 0 1]]
	//   "a" ["a" "a"] [0 1] [0 1 0 1] ["a"]
	//   true "a" ["a" "a"] [0 1] [0 1 0 1]
	//   ["a"] [[0 1]] [["a" "a"]] [[0 1 0 1]] [[0 1]]
	//   [["a" "a"]] true
	//   long: true 35001 859719272 [0 1 0 1]
	//   posix: [[0 1 0 1]] 35001 859719272
	// "(.)(.)" "日a" -1: true [[0 4 0 3 3 4]]
	//   "日a" ["日a" "日" "a"] [0 4] [0 4 0 3 3 4] ["日a"]
	//   true "日a" ["日a" "日" "a"] [0 4] [0 4 0 3 3 4]
	//   ["日a"] [[0 4]] [["日a" "日" "a"]] [[0 4 0 3 3 4]] [[0 4]]
	//   [["日a" "日" "a"]] true
	//   long: true 21001 784258015 [0 4 0 3 3 4]
	//   posix: [[0 4 0 3 3 4]] 21001 784258015
	// "(.*)" "" -1: true [[0 0 0 0]]
	//   "" ["" ""] [0 0] [0 0 0 0] [""]
	//   true "" ["" ""] [0 0] [0 0 0 0]
	//   [""] [[0 0]] [["" ""]] [[0 0 0 0]] [[0 0]]
	//   [["" ""]] true
	//   long: true 1 148459644 [0 70001 0 70001]
	//   posix: [[0 0 0 0]] 1 148459644
	// "(.*)" "abcd" -1: true [[0 4 0 4]]
	//   "abcd" ["abcd" "abcd"] [0 4] [0 4 0 4] ["abcd"]
	//   true "abcd" ["abcd" "abcd"] [0 4] [0 4 0 4]
	//   ["abcd"] [[0 4]] [["abcd" "abcd"]] [[0 4 0 4]] [[0 4]]
	//   [["abcd" "abcd"]] true
	//   long: true 1 148525060 [0 70005 0 70005]
	//   posix: [[0 4 0 4]] 1 148525060
	// "(..)(..)" "abcd" -1: true [[0 4 0 2 2 4]]
	//   "abcd" ["abcd" "ab" "cd"] [0 4] [0 4 0 2 2 4] ["abcd"]
	//   true "abcd" ["abcd" "ab" "cd"] [0 4] [0 4 0 2 2 4]
	//   ["abcd"] [[0 4]] [["abcd" "ab" "cd"]] [[0 4 0 2 2 4]] [[0 4]]
	//   [["abcd" "ab" "cd"]] true
	//   long: true 17501 843762871 [0 4 0 2 2 4]
	//   posix: [[0 4 0 2 2 4]] 17501 843762871
	// "(([^xyz]*)(d))" "abcd" -1: true [[0 4 0 4 0 3 3 4]]
	//   "abcd" ["abcd" "abcd" "abc" "d"] [0 4] [0 4 0 4 0 3 3 4] ["abcd"]
	//   true "abcd" ["abcd" "abcd" "abc" "d"] [0 4] [0 4 0 4 0 3 3 4]
	//   ["abcd"] [[0 4]] [["abcd" "abcd" "abc" "d"]] [[0 4 0 4 0 3 3 4]] [[0 4]]
	//   [["abcd" "abcd" "abc" "d"]] true
	//   long: true 1 92174198 [0 70004 0 70004 0 70003 70003 70004]
	//   posix: [[0 4 0 4 0 3 3 4]] 1 92174198
	// "((a|b|c)*(d))" "abcd" -1: true [[0 4 0 4 2 3 3 4]]
	//   "abcd" ["abcd" "abcd" "c" "d"] [0 4] [0 4 0 4 2 3 3 4] ["abcd"]
	//   true "abcd" ["abcd" "abcd" "c" "d"] [0 4] [0 4 0 4 2 3 3 4]
	//   ["abcd"] [[0 4]] [["abcd" "abcd" "c" "d"]] [[0 4 0 4 2 3 3 4]] [[0 4]]
	//   [["abcd" "abcd" "c" "d"]] true
	//   long: true 14001 262733378 [0 4 0 4 2 3 3 4]
	//   posix: [[0 4 0 4 2 3 3 4]] 14001 262733378
	// "(((a|b|c)*)(d))" "abcd" -1: true [[0 4 0 4 0 3 2 3 3 4]]
	//   "abcd" ["abcd" "abcd" "abc" "c" "d"] [0 4] [0 4 0 4 0 3 2 3 3 4] ["abcd"]
	//   true "abcd" ["abcd" "abcd" "abc" "c" "d"] [0 4] [0 4 0 4 0 3 2 3 3 4]
	//   ["abcd"] [[0 4]] [["abcd" "abcd" "abc" "c" "d"]] [[0 4 0 4 0 3 2 3 3 4]] [[0 4]]
	//   [["abcd" "abcd" "abc" "c" "d"]] true
	//   long: true 14001 908522826 [0 4 0 4 0 3 2 3 3 4]
	//   posix: [[0 4 0 4 0 3 2 3 3 4]] 14001 908522826
	// "\\a\\f\\n\\r\\t\\v" "\a\f\n\r\t\v" -1: true [[0 6]]
	//   "\a\f\n\r\t\v" ["\a\f\n\r\t\v"] [0 6] [0 6] ["\a\f\n\r\t\v"]
	//   true "\a\f\n\r\t\v" ["\a\f\n\r\t\v"] [0 6] [0 6]
	//   ["\a\f\n\r\t\v"] [[0 6]] [["\a\f\n\r\t\v"]] [[0 6]] [[0 6]]
	//   [["\a\f\n\r\t\v"]] true
	//   long: true 10001 731084002 [0 6]
	//   posix: [[0 6]] 10001 731084002
	// "[\\a\\f\\n\\r\\t\\v]+" "\a\f\n\r\t\v" -1: true [[0 6]]
	//   "\a\f\n\r\t\v" ["\a\f\n\r\t\v"] [0 6] [0 6] ["\a\f\n\r\t\v"]
	//   true "\a\f\n\r\t\v" ["\a\f\n\r\t\v"] [0 6] [0 6]
	//   ["\a\f\n\r\t\v"] [[0 6]] [["\a\f\n\r\t\v"]] [[0 6]] [[0 6]]
	//   [["\a\f\n\r\t\v"]] true
	//   long: true 10001 731084002 [0 6]
	//   posix: [[0 6]] 10001 731084002
	// "a*(|(b))c*" "aacc" -1: true [[0 4 2 2 -1 -1]]
	//   "aacc" ["aacc" "" ""] [0 4] [0 4 2 2 -1 -1] ["aacc"]
	//   true "aacc" ["aacc" "" ""] [0 4] [0 4 2 2 -1 -1]
	//   ["aacc"] [[0 4]] [["aacc" "" ""]] [[0 4 2 2 -1 -1]] [[0 4]]
	//   [["aacc" "" ""]] true
	//   long: true 14002 667606636 [0 4 2 2 -1 -1]
	//   posix: [[0 4 2 2 -1 -1]] 14002 667606636
	// "(.*).*" "ab" -1: true [[0 2 0 2]]
	//   "ab" ["ab" "ab"] [0 2] [0 2 0 2] ["ab"]
	//   true "ab" ["ab" "ab"] [0 2] [0 2 0 2]
	//   ["ab"] [[0 2]] [["ab" "ab"]] [[0 2 0 2]] [[0 2]]
	//   [["ab" "ab"]] true
	//   long: true 1 148475998 [0 70002 0 70002]
	//   posix: [[0 2 0 2]] 1 148475998
	// "[.]" "." -1: true [[0 1]]
	//   "." ["."] [0 1] [0 1] ["."]
	//   true "." ["."] [0 1] [0 1]
	//   ["."] [[0 1]] [["."]] [[0 1]] [[0 1]]
	//   [["."]] true
	//   long: true 35001 308312382 [0 1]
	//   posix: [[0 1]] 35001 308312382
	// "/$" "/abc/" -1: true [[4 5]]
	//   "/" ["/"] [4 5] [4 5] ["/"]
	//   true "/" ["/"] [4 5] [4 5]
	//   ["/"] [[4 5]] [["/"]] [[4 5]] [[4 5]]
	//   [["/"]] true
	//   long: false 0 0 []
	//   posix: [[4 5]] 0 0
	// "/$" "/abc" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: false 0 0 []
	//   posix: [] 0 0
	// "." "abc" -1: true [[0 1] [1 2] [2 3]]
	//   "a" ["a"] [0 1] [0 1] ["a" "b" "c"]
	//   true "a" ["a"] [0 1] [0 1]
	//   ["a" "b" "c"] [[0 1] [1 2] [2 3]] [["a"] ["b"] ["c"]] [[0 1] [1 2] [2 3]] [[0 1] [1 2] [2 3]]
	//   [["a"] ["b"] ["c"]] true
	//   long: true 70004 6584601 [0 1]
	//   posix: [[0 1] [1 2] [2 3]] 70004 6584601
	// "(.)" "abc" -1: true [[0 1 0 1] [1 2 1 2] [2 3 2 3]]
	//   "a" ["a" "a"] [0 1] [0 1 0 1] ["a" "b" "c"]
	//   true "a" ["a" "a"] [0 1] [0 1 0 1]
	//   ["a" "b" "c"] [[0 1] [1 2] [2 3]] [["a" "a"] ["b" "b"] ["c" "c"]] [[0 1 0 1] [1 2 1 2] [2 3 2 3]] [[0 1] [1 2] [2 3]]
	//   [["a" "a"] ["b" "b"] ["c" "c"]] true
	//   long: true 70004 202327001 [0 1 0 1]
	//   posix: [[0 1 0 1] [1 2 1 2] [2 3 2 3]] 70004 202327001
	// ".(.)" "abcd" -1: true [[0 2 1 2] [2 4 3 4]]
	//   "ab" ["ab" "b"] [0 2] [0 2 1 2] ["ab" "cd"]
	//   true "ab" ["ab" "b"] [0 2] [0 2 1 2]
	//   ["ab" "cd"] [[0 2] [2 4]] [["ab" "b"] ["cd" "d"]] [[0 2 1 2] [2 4 3 4]] [[0 2] [2 4]]
	//   [["ab" "b"] ["cd" "d"]] true
	//   long: true 35002 245366348 [0 2 1 2]
	//   posix: [[0 2 1 2] [2 4 3 4]] 35002 245366348
	// "ab*" "abbaab" -1: true [[0 3] [3 4] [4 6]]
	//   "abb" ["abb"] [0 3] [0 3] ["abb" "a" "ab"]
	//   true "abb" ["abb"] [0 3] [0 3]
	//   ["abb" "a" "ab"] [[0 3] [3 4] [4 6]] [["abb"] ["a"] ["ab"]] [[0 3] [3 4] [4 6]] [[0 3] [3 4] [4 6]]
	//   [["abb"] ["a"] ["ab"]] true
	//   long: true 30003 136299717 [0 3]
	//   posix: [[0 3] [3 4] [4 6]] 30003 136299717
	// "a(b*)" "abbaab" -1: true [[0 3 1 3] [3 4 4 4] [4 6 5 6]]
	//   "abb" ["abb" "bb"] [0 3] [0 3 1 3] ["abb" "a" "ab"]
	//   true "abb" ["abb" "bb"] [0 3] [0 3 1 3]
	//   ["abb" "a" "ab"] [[0 3] [3 4] [4 6]] [["abb" "bb"] ["a" ""] ["ab" "b"]] [[0 3 1 3] [3 4 4 4] [4 6 5 6]] [[0 3] [3 4] [4 6]]
	//   [["abb" "bb"] ["a" ""] ["ab" "b"]] true
	//   long: true 30003 564093957 [0 3 1 3]
	//   posix: [[0 3 1 3] [3 4 4 4] [4 6 5 6]] 30003 564093957
	// "ab$" "cab" -1: true [[1 3]]
	//   "ab" ["ab"] [1 3] [1 3] ["ab"]
	//   true "ab" ["ab"] [1 3] [1 3]
	//   ["ab"] [[1 3]] [["ab"]] [[1 3]] [[1 3]]
	//   [["ab"]] true
	//   long: false 0 0 []
	//   posix: [[1 3]] 0 0
	// "axxb$" "axxcb" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: false 0 0 []
	//   posix: [] 0 0
	// "data" "daXY data" -1: true [[5 9]]
	//   "data" ["data"] [5 9] [5 9] ["data"]
	//   true "data" ["data"] [5 9] [5 9]
	//   ["data"] [[5 9]] [["data"]] [[5 9]] [[5 9]]
	//   [["data"]] true
	//   long: true 7001 605618477 [5 9]
	//   posix: [[5 9]] 7001 605618477
	// "da(.)a$" "daXY data" -1: true [[5 9 7 8]]
	//   "data" ["data" "t"] [5 9] [5 9 7 8] ["data"]
	//   true "data" ["data" "t"] [5 9] [5 9 7 8]
	//   ["data"] [[5 9]] [["data" "t"]] [[5 9 7 8]] [[5 9]]
	//   [["data" "t"]] true
	//   long: false 0 0 []
	//   posix: [[5 9 7 8]] 0 0
	// "zx+" "zzx" -1: true [[1 3]]
	//   "zx" ["zx"] [1 3] [1 3] ["zx"]
	//   true "zx" ["zx"] [1 3] [1 3]
	//   ["zx"] [[1 3]] [["zx"]] [[1 3]] [[1 3]]
	//   [["zx"]] true
	//   long: true 17501 28131542 [1 3]
	//   posix: [[1 3]] 17501 28131542
	// "ab$" "abcab" -1: true [[3 5]]
	//   "ab" ["ab"] [3 5] [3 5] ["ab"]
	//   true "ab" ["ab"] [3 5] [3 5]
	//   ["ab"] [[3 5]] [["ab"]] [[3 5]] [[3 5]]
	//   [["ab"]] true
	//   long: false 0 0 []
	//   posix: [[3 5]] 0 0
	// "(aa)*$" "a" -1: true [[1 1 -1 -1]]
	//   "" ["" ""] [1 1] [1 1 -1 -1] [""]
	//   true "" ["" ""] [1 1] [1 1 -1 -1]
	//   [""] [[1 1]] [["" ""]] [[1 1 -1 -1]] [[1 1]]
	//   [["" ""]] true
	//   long: true 1 599588069 [70002 70002 -1 -1]
	//   posix: [[1 1 -1 -1]] 1 599588069
	// "(?:.|(?:.a))" "" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: true 70001 427420274 [0 1]
	//   posix: error parsing regexp: missing argument to repetition operator: `?`
	// "(?:A(?:A|a))" "Aa" -1: true [[0 2]]
	//   "Aa" ["Aa"] [0 2] [0 2] ["Aa"]
	//   true "Aa" ["Aa"] [0 2] [0 2]
	//   ["Aa"] [[0 2]] [["Aa"]] [[0 2]] [[0 2]]
	//   [["Aa"]] true
	//   long: true 23334 241119412 [0 2]
	//   posix: error parsing regexp: missing argument to repetition operator: `?`
	// "(?:A|(?:A|a))" "a" -1: true [[0 1]]
	//   "a" ["a"] [0 1] [0 1] ["a"]
	//   true "a" ["a"] [0 1] [0 1]
	//   ["a"] [[0 1]] [["a"]] [[0 1]] [[0 1]]
	//   [["a"]] true
	//   long: true 35001 308312382 [0 1]
	//   posix: error parsing regexp: missing argument to repetition operator: `?`
	// "(a){0}" "" -1: true [[0 0 -1 -1]]
	//   "" ["" ""] [0 0] [0 0 -1 -1] [""]
	//   true "" ["" ""] [0 0] [0 0 -1 -1]
	//   [""] [[0 0]] [["" ""]] [[0 0 -1 -1]] [[0 0]]
	//   [["" ""]] true
	//   long: true 70002 48593503 [0 0 -1 -1]
	//   posix: [[0 0 -1 -1]] 70002 48593503
	// "(?-s)(?:(?:^).)" "\n" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: false 0 0 []
	//   posix: error parsing regexp: missing argument to repetition operator: `?`
	// "(?s)(?:(?:^).)" "\n" -1: true [[0 1]]
	//   "\n" ["\n"] [0 1] [0 1] ["\n"]
	//   true "\n" ["\n"] [0 1] [0 1]
	//   ["\n"] [[0 1]] [["\n"]] [[0 1]] [[0 1]]
	//   [["\n"]] true
	//   long: true 1 3826 [0 1]
	//   posix: error parsing regexp: missing argument to repetition operator: `?`
	// "(?:(?:^).)" "\n" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: false 0 0 []
	//   posix: error parsing regexp: missing argument to repetition operator: `?`
	// "\\b" "x" -1: true [[0 0] [1 1]]
	//   "" [""] [0 0] [0 0] ["" ""]
	//   true "" [""] [0 0] [0 0]
	//   ["" ""] [[0 0] [1 1]] [[""] [""]] [[0 0] [1 1]] [[0 0] [1 1]]
	//   [[""] [""]] true
	//   long: true 70002 679936158 [0 0]
	//   posix: error parsing regexp: invalid escape sequence: `\b`
	// "\\b" "xx" -1: true [[0 0] [2 2]]
	//   "" [""] [0 0] [0 0] ["" ""]
	//   true "" [""] [0 0] [0 0]
	//   ["" ""] [[0 0] [2 2]] [[""] [""]] [[0 0] [2 2]] [[0 0] [2 2]]
	//   [[""] [""]] true
	//   long: true 46668 47855535 [0 0]
	//   posix: error parsing regexp: invalid escape sequence: `\b`
	// "\\b" "x y" -1: true [[0 0] [1 1] [2 2] [3 3]]
	//   "" [""] [0 0] [0 0] ["" "" "" ""]
	//   true "" [""] [0 0] [0 0]
	//   ["" "" "" ""] [[0 0] [1 1] [2 2] [3 3]] [[""] [""] [""] [""]] [[0 0] [1 1] [2 2] [3 3]] [[0 0] [1 1] [2 2] [3 3]]
	//   [[""] [""] [""] [""]] true
	//   long: true 70004 606130136 [0 0]
	//   posix: error parsing regexp: invalid escape sequence: `\b`
	// "\\b" "xx yy" -1: true [[0 0] [2 2] [3 3] [5 5]]
	//   "" [""] [0 0] [0 0] ["" "" "" ""]
	//   true "" [""] [0 0] [0 0]
	//   ["" "" "" ""] [[0 0] [2 2] [3 3] [5 5]] [[""] [""] [""] [""]] [[0 0] [2 2] [3 3] [5 5]] [[0 0] [2 2] [3 3] [5 5]]
	//   [[""] [""] [""] [""]] true
	//   long: true 46668 47855535 [0 0]
	//   posix: error parsing regexp: invalid escape sequence: `\b`
	// "\\B" "x" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: true 1 38084897 [70002 70002]
	//   posix: error parsing regexp: invalid escape sequence: `\B`
	// "\\B" "xx" -1: true [[1 1]]
	//   "" [""] [1 1] [1 1] [""]
	//   true "" [""] [1 1] [1 1]
	//   [""] [[1 1]] [[""]] [[1 1]] [[1 1]]
	//   [[""]] true
	//   long: true 23335 837915144 [1 1]
	//   posix: error parsing regexp: invalid escape sequence: `\B`
	// "\\B" "x y" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: true 1 38085985 [70004 70004]
	//   posix: error parsing regexp: invalid escape sequence: `\B`
	// "\\B" "xx yy" -1: true [[1 1] [4 4]]
	//   "" [""] [1 1] [1 1] ["" ""]
	//   true "" [""] [1 1] [1 1]
	//   ["" ""] [[1 1] [4 4]] [[""] [""]] [[1 1] [4 4]] [[1 1] [4 4]]
	//   [[""] [""]] true
	//   long: true 23335 837915144 [1 1]
	//   posix: error parsing regexp: invalid escape sequence: `\B`
	// "(|a)*" "aa" -1: true [[0 0 0 0] [1 1 1 1] [2 2 2 2]]
	//   "" ["" ""] [0 0] [0 0 0 0] ["" "" ""]
	//   true "" ["" ""] [0 0] [0 0 0 0]
	//   ["" "" ""] [[0 0] [1 1] [2 2]] [["" ""] ["" ""] ["" ""]] [[0 0 0 0] [1 1 1 1] [2 2 2 2]] [[0 0] [1 1] [2 2]]
	//   [["" ""] ["" ""] ["" ""]] true
	//   long: true 70003 40746377 [0 0 0 0]
	//   posix: [[0 2 1 2]] 23335 250625062
	// "0A|0[aA]" "0a" -1: true [[0 2]]
	//   "0a" ["0a"] [0 2] [0 2] ["0a"]
	//   true "0a" ["0a"] [0 2] [0 2]
	//   ["0a"] [[0 2]] [["0a"]] [[0 2]] [[0 2]]
	//   [["0a"]] true
	//   long: true 23334 241119412 [0 2]
	//   posix: [[0 2]] 23334 241119412
	// "0[aA]|0A" "0a" -1: true [[0 2]]
	//   "0a" ["0a"] [0 2] [0 2] ["0a"]
	//   true "0a" ["0a"] [0 2] [0 2]
	//   ["0a"] [[0 2]] [["0a"]] [[0 2]] [[0 2]]
	//   [["0a"]] true
	//   long: true 23334 241119412 [0 2]
	//   posix: [[0 2]] 23334 241119412
	// "[^\\S\\s]" "abcd" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: false 0 0 []
	//   posix: error parsing regexp: invalid escape sequence: `\S`
	// "[^\\S[:space:]]" "abcd" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: false 0 0 []
	//   posix: error parsing regexp: invalid escape sequence: `\S`
	// "[^\\D\\d]" "abcd" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: false 0 0 []
	//   posix: error parsing regexp: invalid escape sequence: `\D`
	// "[^\\D[:digit:]]" "abcd" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: false 0 0 []
	//   posix: error parsing regexp: invalid escape sequence: `\D`
	// "(?i)\\W" "x" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: true 35001 545224137 [1 2]
	//   posix: error parsing regexp: missing argument to repetition operator: `?`
	// "(?i)\\W" "k" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: true 35001 545224137 [1 2]
	//   posix: error parsing regexp: missing argument to repetition operator: `?`
	// "(?i)\\W" "s" -1: true []
	//   "" [] [] [] []
	//   false "" [] [] []
	//   [] [] [] [] []
	//   [] false
	//   long: true 35001 545224137 [1 2]
	//   posix: error parsing regexp: missing argument to repetition operator: `?`
	// "\\`" "`" -1: true [[0 1]]
	//   "`" ["`"] [0 1] [0 1] ["`"]
	//   true "`" ["`"] [0 1] [0 1]
	//   ["`"] [[0 1]] [["`"]] [[0 1]] [[0 1]]
	//   [["`"]] true
	//   long: true 35001 308312382 [0 1]
	//   posix: [[0 1]] 35001 308312382
	// "[\\`]+" "`" -1: true [[0 1]]
	//   "`" ["`"] [0 1] [0 1] ["`"]
	//   true "`" ["`"] [0 1] [0 1]
	//   ["`"] [[0 1]] [["`"]] [[0 1]] [[0 1]]
	//   [["`"]] true
	//   long: true 35001 308312382 [0 1]
	//   posix: [[0 1]] 35001 308312382
	// "�" "\xff" -1: true [[0 1]]
	//   "\xff" ["\xff"] [0 1] [0 1] ["\xff"]
	//   true "\xff" ["\xff"] [0 1] [0 1]
	//   ["\xff"] [[0 1]] [["\xff"]] [[0 1]] [[0 1]]
	//   [["\xff"]] true
	//   long: true 35001 308312382 [0 1]
	//   posix: [[0 1]] 35001 308312382
	// "�" "hello\xffworld" -1: true [[5 6]]
	//   "\xff" ["\xff"] [5 6] [5 6] ["\xff"]
	//   true "\xff" ["\xff"] [5 6] [5 6]
	//   ["\xff"] [[5 6]] [["\xff"]] [[5 6]] [[5 6]]
	//   [["\xff"]] true
	//   long: true 5834 342123201 [5 6]
	//   posix: [[5 6]] 5834 342123201
	// ".*" "hello\xffworld" -1: true [[0 11]]
	//   "hello\xffworld" ["hello\xffworld"] [0 11] [0 11] ["hello\xffworld"]
	//   true "hello\xffworld" ["hello\xffworld"] [0 11] [0 11]
	//   ["hello\xffworld"] [[0 11]] [["hello\xffworld"]] [[0 11]] [[0 11]]
	//   [["hello\xffworld"]] true
	//   long: true 1 1193945 [0 70008]
	//   posix: [[0 11]] 1 1193945
	// "\\x{fffd}" "\xc2\x00" -1: true [[0 1]]
	//   "\xc2" ["\xc2"] [0 1] [0 1] ["\xc2"]
	//   true "\xc2" ["\xc2"] [0 1] [0 1]
	//   ["\xc2"] [[0 1]] [["\xc2"]] [[0 1]] [[0 1]]
	//   [["\xc2"]] true
	//   long: true 23334 128608685 [0 1]
	//   posix: [[0 1]] 23334 128608685
	// "[�]" "\xff" -1: true [[0 1]]
	//   "\xff" ["\xff"] [0 1] [0 1] ["\xff"]
	//   true "\xff" ["\xff"] [0 1] [0 1]
	//   ["\xff"] [[0 1]] [["\xff"]] [[0 1]] [[0 1]]
	//   [["\xff"]] true
	//   long: true 35001 308312382 [0 1]
	//   posix: [[0 1]] 35001 308312382
	// "[\\x{fffd}]" "\xc2\x00" -1: true [[0 1]]
	//   "\xc2" ["\xc2"] [0 1] [0 1] ["\xc2"]
	//   true "\xc2" ["\xc2"] [0 1] [0 1]
	//   ["\xc2"] [[0 1]] [["\xc2"]] [[0 1]] [[0 1]]
	//   [["\xc2"]] true
	//   long: true 23334 128608685 [0 1]
	//   posix: [[0 1]] 23334 128608685
	// "." "qwertyuiopasdfghjklzxcvbnm1234567890" -1: true [[0 1] [1 2] [2 3] [3 4] [4 5] [5 6] [6 7] [7 8] [8 9] [9 10] [10 11] [11 12] [12 13] [13 14] [14 15] [15 16] [16 17] [17 18] [18 19] [19 20] [20 21] [21 22] [22 23] [23 24] [24 25] [25 26] [26 27] [27 28] [28 29] [29 30] [30 31] [31 32] [32 33] [33 34] [34 35] [35 36]]
	//   "q" ["q"] [0 1] [0 1] ["q" "w" "e" "r" "t" "y" "u" "i" "o" "p" "a" "s" "d" "f" "g" "h" "j" "k" "l" "z" "x" "c" "v" "b" "n" "m" "1" "2" "3" "4" "5" "6" "7" "8" "9" "0"]
	//   true "q" ["q"] [0 1] [0 1]
	//   ["q" "w" "e" "r" "t" "y" "u" "i" "o" "p" "a" "s" "d" "f" "g" "h" "j" "k" "l" "z" "x" "c" "v" "b" "n" "m" "1" "2" "3" "4" "5" "6" "7" "8" "9" "0"] [[0 1] [1 2] [2 3] [3 4] [4 5] [5 6] [6 7] [7 8] [8 9] [9 10] [10 11] [11 12] [12 13] [13 14] [14 15] [15 16] [16 17] [17 18] [18 19] [19 20] [20 21] [21 22] [22 23] [23 24] [24 25] [25 26] [26 27] [27 28] [28 29] [29 30] [30 31] [31 32] [32 33] [33 34] [34 35] [35 36]] [["q"] ["w"] ["e"] ["r"] ["t"] ["y"] ["u"] ["i"] ["o"] ["p"] ["a"] ["s"] ["d"] ["f"] ["g"] ["h"] ["j"] ["k"] ["l"] ["z"] ["x"] ["c"] ["v"] ["b"] ["n"] ["m"] ["1"] ["2"] ["3"] ["4"] ["5"] ["6"] ["7"] ["8"] ["9"] ["0"]] [[0 1] [1 2] [2 3] [3 4] [4 5] [5 6] [6 7] [7 8] [8 9] [9 10] [10 11] [11 12] [12 13] [13 14] [14 15] [15 16] [16 17] [17 18] [18 19] [19 20] [20 21] [21 22] [22 23] [23 24] [24 25] [25 26] [26 27] [27 28] [28 29] [29 30] [30 31] [31 32] [32 33] [33 34] [34 35] [35 36]] [[0 1] [1 2] [2 3] [3 4] [4 5] [5 6] [6 7] [7 8] [8 9] [9 10] [10 11] [11 12] [12 13] [13 14] [14 15] [15 16] [16 17] [17 18] [18 19] [19 20] [20 21] [21 22] [22 23] [23 24] [24 25] [25 26] [26 27] [27 28] [28 29] [29 30] [30 31] [31 32] [32 33] [33 34] [34 35] [35 36]]
	//   [["q"] ["w"] ["e"] ["r"] ["t"] ["y"] ["u"] ["i"] ["o"] ["p"] ["a"] ["s"] ["d"] ["f"] ["g"] ["h"] ["j"] ["k"] ["l"] ["z"] ["x"] ["c"] ["v"] ["b"] ["n"] ["m"] ["1"] ["2"] ["3"] ["4"] ["5"] ["6"] ["7"] ["8"] ["9"] ["0"]] true
	//   long: true 70004 6584601 [0 1]
	//   posix: [[0 1] [1 2] [2 3] [3 4] [4 5] [5 6] [6 7] [7 8] [8 9] [9 10] [10 11] [11 12] [12 13] [13 14] [14 15] [15 16] [16 17] [17 18] [18 19] [19 20] [20 21] [21 22] [22 23] [23 24] [24 25] [25 26] [26 27] [27 28] [28 29] [29 30] [30 31] [31 32] [32 33] [33 34] [34 35] [35 36]] 70004 6584601
}

type replaceTest struct {
	pattern, replacement, input string
}

func Example_replace() {
	for _, tc := range replaceTests {
		re, err := regexp.Compile(tc.pattern)
		if err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Printf("%q %q %q: %q %q", tc.pattern, tc.replacement, tc.input,
			re.ReplaceAllString(tc.input, tc.replacement), string(re.ReplaceAll(B(tc.input), B(tc.replacement))))
		fmt.Printf(" %q %q\n", re.ReplaceAllLiteralString(tc.input, tc.replacement),
			string(re.ReplaceAllLiteral(B(tc.input), B(tc.replacement))))
	}
	re := regexp.MustCompile("[a-c]")
	fmt.Println(re.ReplaceAllStringFunc("defabcdef", wrapXY))
	re = regexp.MustCompile("[a-c]+")
	fmt.Println(re.ReplaceAllStringFunc("defabcdef", wrapXY))
	re = regexp.MustCompile("[a-c]*")
	fmt.Println(re.ReplaceAllStringFunc("defabcdef", wrapXY))
	fmt.Println(string(re.ReplaceAllFunc(B("defabcdef"), wrapXYBytes)))
	fmt.Println(string(regexp.MustCompile(`[aeiou]`).ReplaceAllFunc(B("seafood fool"), upper)))
	// Output:
	// "" "" "": "" "" "" ""
	// "" "x" "": "x" "x" "x" "x"
	// "" "" "abc": "abc" "abc" "abc" "abc"
	// "" "x" "abc": "xaxbxcx" "xaxbxcx" "xaxbxcx" "xaxbxcx"
	// "b" "" "": "" "" "" ""
	// "b" "x" "": "" "" "" ""
	// "b" "" "abc": "ac" "ac" "ac" "ac"
	// "b" "x" "abc": "axc" "axc" "axc" "axc"
	// "y" "" "": "" "" "" ""
	// "y" "x" "": "" "" "" ""
	// "y" "" "abc": "abc" "abc" "abc" "abc"
	// "y" "x" "abc": "abc" "abc" "abc" "abc"
	// "[a-c]*" "x" "日": "x日x" "x日x" "x日x" "x日x"
	// "[^日]" "x" "abc日def": "xxx日xxx" "xxx日xxx" "xxx日xxx" "xxx日xxx"
	// "^[a-c]*" "x" "abcdabc": "xdabc" "xdabc" "xdabc" "xdabc"
	// "[a-c]*$" "x" "abcdabc": "abcdx" "abcdx" "abcdx" "abcdx"
	// "^[a-c]*$" "x" "abcdabc": "abcdabc" "abcdabc" "abcdabc" "abcdabc"
	// "^[a-c]*" "x" "abc": "x" "x" "x" "x"
	// "[a-c]*$" "x" "abc": "x" "x" "x" "x"
	// "^[a-c]*$" "x" "abc": "x" "x" "x" "x"
	// "^[a-c]*" "x" "dabce": "xdabce" "xdabce" "xdabce" "xdabce"
	// "[a-c]*$" "x" "dabce": "dabcex" "dabcex" "dabcex" "dabcex"
	// "^[a-c]*$" "x" "dabce": "dabce" "dabce" "dabce" "dabce"
	// "^[a-c]*" "x" "": "x" "x" "x" "x"
	// "[a-c]*$" "x" "": "x" "x" "x" "x"
	// "^[a-c]*$" "x" "": "x" "x" "x" "x"
	// "^[a-c]+" "x" "abcdabc": "xdabc" "xdabc" "xdabc" "xdabc"
	// "[a-c]+$" "x" "abcdabc": "abcdx" "abcdx" "abcdx" "abcdx"
	// "^[a-c]+$" "x" "abcdabc": "abcdabc" "abcdabc" "abcdabc" "abcdabc"
	// "^[a-c]+" "x" "abc": "x" "x" "x" "x"
	// "[a-c]+$" "x" "abc": "x" "x" "x" "x"
	// "^[a-c]+$" "x" "abc": "x" "x" "x" "x"
	// "^[a-c]+" "x" "dabce": "dabce" "dabce" "dabce" "dabce"
	// "[a-c]+$" "x" "dabce": "dabce" "dabce" "dabce" "dabce"
	// "^[a-c]+$" "x" "dabce": "dabce" "dabce" "dabce" "dabce"
	// "^[a-c]+" "x" "": "" "" "" ""
	// "[a-c]+$" "x" "": "" "" "" ""
	// "^[a-c]+$" "x" "": "" "" "" ""
	// "abc" "def" "abcdefg": "defdefg" "defdefg" "defdefg" "defdefg"
	// "bc" "BC" "abcbcdcdedef": "aBCBCdcdedef" "aBCBCdcdedef" "aBCBCdcdedef" "aBCBCdcdedef"
	// "abc" "" "abcdabc": "d" "d" "d" "d"
	// "x" "xXx" "xxxXxxx": "xXxxXxxXxXxXxxXxxXx" "xXxxXxxXxXxXxxXxxXx" "xXxxXxxXxXxXxxXxxXx" "xXxxXxxXxXxXxxXxxXx"
	// "abc" "d" "": "" "" "" ""
	// "abc" "d" "abc": "d" "d" "d" "d"
	// ".+" "x" "abc": "x" "x" "x" "x"
	// "[a-c]*" "x" "def": "xdxexfx" "xdxexfx" "xdxexfx" "xdxexfx"
	// "[a-c]+" "x" "abcbcdcdedef": "xdxdedef" "xdxdedef" "xdxdedef" "xdxdedef"
	// "[a-c]*" "x" "abcbcdcdedef": "xdxdxexdxexfx" "xdxdxexdxexfx" "xdxdxexdxexfx" "xdxdxexdxexfx"
	// "a+" "($0)" "banana": "b(a)n(a)n(a)" "b(a)n(a)n(a)" "b($0)n($0)n($0)" "b($0)n($0)n($0)"
	// "a+" "(${0})" "banana": "b(a)n(a)n(a)" "b(a)n(a)n(a)" "b(${0})n(${0})n(${0})" "b(${0})n(${0})n(${0})"
	// "a+" "(${0})$0" "banana": "b(a)an(a)an(a)a" "b(a)an(a)an(a)a" "b(${0})$0n(${0})$0n(${0})$0" "b(${0})$0n(${0})$0n(${0})$0"
	// "a+" "(${0})$0" "banana": "b(a)an(a)an(a)a" "b(a)an(a)an(a)a" "b(${0})$0n(${0})$0n(${0})$0" "b(${0})$0n(${0})$0n(${0})$0"
	// "hello, (.+)" "goodbye, ${1}" "hello, world": "goodbye, world" "goodbye, world" "goodbye, ${1}" "goodbye, ${1}"
	// "hello, (.+)" "goodbye, $1x" "hello, world": "goodbye, " "goodbye, " "goodbye, $1x" "goodbye, $1x"
	// "hello, (.+)" "goodbye, ${1}x" "hello, world": "goodbye, worldx" "goodbye, worldx" "goodbye, ${1}x" "goodbye, ${1}x"
	// "hello, (.+)" "<$0><$1><$2><$3>" "hello, world": "<hello, world><world><><>" "<hello, world><world><><>" "<$0><$1><$2><$3>" "<$0><$1><$2><$3>"
	// "hello, (?P<noun>.+)" "goodbye, $noun!" "hello, world": "goodbye, world!" "goodbye, world!" "goodbye, $noun!" "goodbye, $noun!"
	// "hello, (?P<noun>.+)" "goodbye, ${noun}" "hello, world": "goodbye, world" "goodbye, world" "goodbye, ${noun}" "goodbye, ${noun}"
	// "(?P<x>hi)|(?P<x>bye)" "$x$x$x" "hi": "hihihi" "hihihi" "$x$x$x" "$x$x$x"
	// "(?P<x>hi)|(?P<x>bye)" "$x$x$x" "bye": "byebyebye" "byebyebye" "$x$x$x" "$x$x$x"
	// "(?P<x>hi)|(?P<x>bye)" "$xyz" "hi": "" "" "$xyz" "$xyz"
	// "(?P<x>hi)|(?P<x>bye)" "${x}yz" "hi": "hiyz" "hiyz" "${x}yz" "${x}yz"
	// "(?P<x>hi)|(?P<x>bye)" "hello $$x" "hi": "hello $x" "hello $x" "hello $$x" "hello $$x"
	// "a+" "${oops" "aaa": "${oops" "${oops" "${oops" "${oops"
	// "a+" "$$" "aaa": "$" "$" "$$" "$$"
	// "a+" "$" "aaa": "$" "$" "$" "$"
	// "(x)?" "$1" "123": "123" "123" "$11$12$13$1" "$11$12$13$1"
	// "abc" "$1" "123": "123" "123" "123" "123"
	// "(a)(b){0}(c)" ".$1|$3." "xacxacx": "x.a|c.x.a|c.x" "x.a|c.x.a|c.x" "x.$1|$3.x.$1|$3.x" "x.$1|$3.x.$1|$3.x"
	// "(a)(((b))){0}c" ".$1." "xacxacx": "x.a.x.a.x" "x.a.x.a.x" "x.$1.x.$1.x" "x.$1.x.$1.x"
	// "((a(b){0}){3}){5}(h)" "y caramb$2" "say aaaaaaaaaaaaaaaah": "say ay caramba" "say ay caramba" "say ay caramb$2" "say ay caramb$2"
	// "((a(b){0}){3}){5}h" "y caramb$2" "say aaaaaaaaaaaaaaaah": "say ay caramba" "say ay caramba" "say ay caramb$2" "say ay caramb$2"
	// "a+" "($0)" "banana": "b(a)n(a)n(a)" "b(a)n(a)n(a)" "b($0)n($0)n($0)" "b($0)n($0)n($0)"
	// "a+" "(${0})" "banana": "b(a)n(a)n(a)" "b(a)n(a)n(a)" "b(${0})n(${0})n(${0})" "b(${0})n(${0})n(${0})"
	// "a+" "(${0})$0" "banana": "b(a)an(a)an(a)a" "b(a)an(a)an(a)a" "b(${0})$0n(${0})$0n(${0})$0" "b(${0})$0n(${0})$0n(${0})$0"
	// "a+" "(${0})$0" "banana": "b(a)an(a)an(a)a" "b(a)an(a)an(a)a" "b(${0})$0n(${0})$0n(${0})$0" "b(${0})$0n(${0})$0n(${0})$0"
	// "hello, (.+)" "goodbye, ${1}" "hello, world": "goodbye, world" "goodbye, world" "goodbye, ${1}" "goodbye, ${1}"
	// "hello, (?P<noun>.+)" "goodbye, $noun!" "hello, world": "goodbye, world!" "goodbye, world!" "goodbye, $noun!" "goodbye, $noun!"
	// "hello, (?P<noun>.+)" "goodbye, ${noun}" "hello, world": "goodbye, world" "goodbye, world" "goodbye, ${noun}" "goodbye, ${noun}"
	// "(?P<x>hi)|(?P<x>bye)" "$x$x$x" "hi": "hihihi" "hihihi" "$x$x$x" "$x$x$x"
	// "(?P<x>hi)|(?P<x>bye)" "$x$x$x" "bye": "byebyebye" "byebyebye" "$x$x$x" "$x$x$x"
	// "(?P<x>hi)|(?P<x>bye)" "$xyz" "hi": "" "" "$xyz" "$xyz"
	// "(?P<x>hi)|(?P<x>bye)" "${x}yz" "hi": "hiyz" "hiyz" "${x}yz" "${x}yz"
	// "(?P<x>hi)|(?P<x>bye)" "hello $$x" "hi": "hello $x" "hello $x" "hello $$x" "hello $$x"
	// "a+" "${oops" "aaa": "${oops" "${oops" "${oops" "${oops"
	// "a+" "$$" "aaa": "$" "$" "$$" "$$"
	// "a+" "$" "aaa": "$" "$" "$" "$"
	// defxayxbyxcydef
	// defxabcydef
	// xydxyexyfxabcydxyexyfxy
	// xydxyexyfxabcydxyexyfxy
	// sEAfOOd fOOl
}

func wrapXY(s string) string { return "x" + s + "y" }

func wrapXYBytes(s []byte) []byte {
	return append(append([]byte("x"), s...), 'y')
}

func Example_meta() {
	for _, p := range metaPats {
		quoted := regexp.QuoteMeta(p)
		re := regexp.MustCompile(quoted)
		lit, complete := re.LiteralPrefix()
		re2 := regexp.MustCompile(p)
		lit2, complete2 := re2.LiteralPrefix()
		fmt.Printf("%q %q %v %q %v %q %v\n", p, quoted, re.MatchString(p), lit, complete, lit2, complete2)
	}
	// Output:
	// "" "" true "" true "" true
	// "foo" "foo" true "foo" true "foo" true
	// "日本語+" "日本語\\+" true "日本語+" true "日本語" false
	// "foo\\.\\$" "foo\\\\\\.\\\\\\$" true "foo\\.\\$" true "foo.$" true
	// "foo.\\$" "foo\\.\\\\\\$" true "foo.\\$" true "foo" false
	// "!@#$%^&*()_+-=[{]}\\|,<.>/?~" "!@#\\$%\\^&\\*\\(\\)_\\+-=\\[\\{\\]\\}\\\\\\|,<\\.>/\\?~" true "!@#$%^&*()_+-=[{]}\\|,<.>/?~" true "!@#" false
	// "^0^0$" "\\^0\\^0\\$" true "^0^0$" true "0" false
	// "^0^" "\\^0\\^" true "^0^" true "" false
	// "^0$" "\\^0\\$" true "^0$" true "0" true
	// "$0^" "\\$0\\^" true "$0^" true "" false
	// "$0$" "\\$0\\$" true "$0$" true "" false
	// "^^0$$" "\\^\\^0\\$\\$" true "^^0$$" true "" false
	// "^$^$" "\\^\\$\\^\\$" true "^$^$" true "" false
	// "$$0^^" "\\$\\$0\\^\\^" true "$$0^^" true "" false
	// "a\\x{fffd}b" "a\\\\x\\{fffd\\}b" true "a\\x{fffd}b" true "a" false
	// "\\x{fffd}b" "\\\\x\\{fffd\\}b" true "\\x{fffd}b" true "" false
	// "�" "�" true "" false "" false
}

func Example_subexp() {
	for _, p := range subexpPats {
		re := regexp.MustCompile(p)
		fmt.Printf("%q %d %q", p, re.NumSubexp(), re.SubexpNames())
		for _, name := range []string{"", "missing", "foo", "bar"} {
			fmt.Printf(" %d", re.SubexpIndex(name))
		}
		fmt.Println()
	}
	// Output:
	// "" 0 [""] -1 -1 -1 -1
	// ".*" 0 [""] -1 -1 -1 -1
	// "abba" 0 [""] -1 -1 -1 -1
	// "ab(b)a" 1 ["" ""] -1 -1 -1 -1
	// "ab(.*)a" 1 ["" ""] -1 -1 -1 -1
	// "(.*)ab(.*)a" 2 ["" "" ""] -1 -1 -1 -1
	// "(.*)(ab)(.*)a" 3 ["" "" "" ""] -1 -1 -1 -1
	// "(.*)((a)b)(.*)a" 4 ["" "" "" "" ""] -1 -1 -1 -1
	// "(.*)(\\(ab)(.*)a" 3 ["" "" "" ""] -1 -1 -1 -1
	// "(.*)(\\(a\\)b)(.*)a" 3 ["" "" "" ""] -1 -1 -1 -1
	// "(?P<foo>.*)(?P<bar>(a)b)(?P<foo>.*)a" 4 ["" "foo" "bar" "" "foo"] -1 -1 1 2
}

type splitTest struct {
	s string
	r string
	n int
}

func Example_split() {
	for _, t := range splitTests {
		re := regexp.MustCompile(t.r)
		fmt.Printf("%q %q %d: %q\n", t.s, t.r, t.n, re.Split(t.s, t.n))
	}
	// Output:
	// "foo:and:bar" ":" -1: ["foo" "and" "bar"]
	// "foo:and:bar" ":" 1: ["foo:and:bar"]
	// "foo:and:bar" ":" 2: ["foo" "and:bar"]
	// "foo:and:bar" "foo" -1: ["" ":and:bar"]
	// "foo:and:bar" "bar" -1: ["foo:and:" ""]
	// "foo:and:bar" "baz" -1: ["foo:and:bar"]
	// "baabaab" "a" -1: ["b" "" "b" "" "b"]
	// "baabaab" "a*" -1: ["b" "b" "b"]
	// "baabaab" "ba*" -1: ["" "" "" ""]
	// "foobar" "f*b*" -1: ["" "o" "o" "a" "r"]
	// "foobar" "f+.*b+" -1: ["" "ar"]
	// "foobooboar" "o{2}" -1: ["f" "b" "boar"]
	// "a,b,c,d,e,f" "," 3: ["a" "b" "c,d,e,f"]
	// "a,b,c,d,e,f" "," 0: []
	// "," "," -1: ["" ""]
	// ",,," "," -1: ["" "" "" ""]
	// "" "," -1: [""]
	// "" ".*" -1: [""]
	// "" ".+" -1: [""]
	// "" "" -1: []
	// "foobar" "" -1: ["f" "o" "o" "b" "a" "r"]
	// "abaabaccadaaae" "a*" 5: ["" "b" "b" "c" "cadaaae"]
	// ":x:y:z:" ":" -1: ["" "x" "y" "z" ""]
}

func Example_compile() {
	for _, p := range goodRe {
		_, err := regexp.Compile(p)
		fmt.Printf("%q %v\n", p, err)
	}
	for _, p := range badRe {
		_, err := regexp.Compile(p)
		msg := err.Error()
		if len(msg) > 80 {
			msg = msg[:80] + "..."
		}
		fmt.Printf("%d %q\n", len(p), msg)
	}
	// Output:
	// "" <nil>
	// "." <nil>
	// "^.$" <nil>
	// "a" <nil>
	// "a*" <nil>
	// "a+" <nil>
	// "a?" <nil>
	// "a|b" <nil>
	// "a*|b*" <nil>
	// "(a*|b)(c*|d)" <nil>
	// "[a-z]" <nil>
	// "[a-abc-c\\-\\]\\[]" <nil>
	// "[a-z]+" <nil>
	// "[abc]" <nil>
	// "[^1234]" <nil>
	// "[^\\n]" <nil>
	// "\\!\\\\" <nil>
	// 1 "error parsing regexp: missing argument to repetition operator: `*`"
	// 1 "error parsing regexp: missing argument to repetition operator: `+`"
	// 1 "error parsing regexp: missing argument to repetition operator: `?`"
	// 4 "error parsing regexp: missing closing ): `(abc`"
	// 4 "error parsing regexp: unexpected ): `abc)`"
	// 5 "error parsing regexp: missing closing ]: `[a-z`"
	// 5 "error parsing regexp: invalid character class range: `z-a`"
	// 4 "error parsing regexp: trailing backslash at end of expression: ``"
	// 3 "error parsing regexp: invalid nested repetition operator: `**`"
	// 3 "error parsing regexp: invalid nested repetition operator: `*+`"
	// 2 "error parsing regexp: invalid escape sequence: `\\x`"
	// 81000 "error parsing regexp: expression too large: `\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\p..."
}

func Example_methods() {
	re := regexp.MustCompilePOSIX(`a+|a*b`)
	fmt.Println(re.String(), re.FindString("aaab"), re.FindAllString("aab ab b aaa", -1))
	cp := re.Copy()
	re2 := regexp.MustCompile(`(a|ab)(c|bcd)(d*)`)
	cp2 := re2.Copy()
	cp2.Longest()
	fmt.Println(cp.String(), re2.FindStringSubmatch("abcd"), cp2.FindStringSubmatch("abcd"))
	r1 := strings.NewReader("xxabcdxx")
	r2 := strings.NewReader("xxabcdxx")
	r3 := strings.NewReader("xxabcdxx")
	r4 := strings.NewReader("zzz")
	r5 := strings.NewReader("abcd")
	r6 := strings.NewReader("abcd")
	r7 := strings.NewReader("aéé\xffé")
	fmt.Println(re2.MatchReader(r1), re2.FindReaderIndex(r2), re2.FindReaderSubmatchIndex(r3), re2.FindReaderIndex(r4))
	m, err := regexp.MatchReader(`b.d`, r5)
	fmt.Println(m, err)
	m, err = regexp.MatchReader(`\8`, r6)
	fmt.Println(m, err)
	fmt.Println(regexp.MustCompile(`é+`).FindReaderIndex(r7))
	t, err := re2.MarshalText()
	fmt.Println(string(t), err)
	t2, err := re2.AppendText([]byte("re="))
	fmt.Println(string(t2), err)
	var u regexp.Regexp
	fmt.Println(u.UnmarshalText(B(`x(y+)`)), u.String(), u.FindStringSubmatch("axyyz"))
	fmt.Println(u.UnmarshalText(B(`x(y+`)), u.String())
	_, err = regexp.Compile(`a\Cb`)
	fmt.Println(err)
	_, err = regexp.CompilePOSIX(`a\db`)
	fmt.Println(err)
	pre, complete := regexp.MustCompile(`abc+`).LiteralPrefix()
	fmt.Println(pre, complete)
	pre, complete = regexp.MustCompile(`^abc$`).LiteralPrefix()
	fmt.Println(pre, complete)
	fmt.Println(regexp.MustCompile(`(?i)straße`).FindAllString("STRASSE Straße STRAßE straſse", -1))
	fmt.Println(regexp.MustCompile(`\p{Greek}+`).FindAllString("abc αβγ def ΔΕΖ", -1))
	fmt.Println(regexp.MustCompile(`(?m)^\s*(\w+)\s*=\s*(.*?)\s*$`).FindAllStringSubmatch("a = 1\n  b=two  \nc =", -1))
	fmt.Println(regexp.MustCompile(`(?s)<b>(.*?)</b>`).FindAllStringSubmatchIndex("<b>x\ny</b> <b></b>", -1))
	fmt.Println(regexp.MustCompile(`\bfoo\b`).ReplaceAllString("foo food foo.bar xfoo", "[$0]"))
	fmt.Println(regexp.MustCompile(`x*`).ReplaceAllString("abc", "-"), regexp.MustCompile(`a|`).Split("banana", -1))
	// Output:
	// a+|a*b aaab [aab ab b aaa]
	// a+|a*b [abcd a bcd ] [abcd a bcd ]
	// true [2 6] [2 6 2 3 3 6 6 6] []
	// true <nil>
	// false error parsing regexp: invalid escape sequence: `\8`
	// [1 5]
	// (a|ab)(c|bcd)(d*) <nil>
	// re=(a|ab)(c|bcd)(d*) <nil>
	// <nil> x(y+) [xyy yy]
	// error parsing regexp: missing closing ): `x(y+` x(y+)
	// error parsing regexp: invalid escape sequence: `\C`
	// error parsing regexp: invalid escape sequence: `\d`
	// abc false
	// abc true
	// [Straße STRAßE]
	// [αβγ ΔΕΖ]
	// [[a = 1 a 1] [  b=two   b two] [c = c ]]
	// [[0 10 3 6] [11 18 14 14]]
	// [foo] food [foo].bar xfoo
	// -a-b-c- [b n n ]
}

// Go's TestRE2Search over testdata/re2-search.txt (a log of RE2's tests:
// strings, regexps and the expected full/partial, first/longest matches).
func Example_re2Search() {
	data, err := readTestdata("re2-search.txt")
	if err != nil {
		fmt.Println(err)
		return
	}
	lines := strings.Split(data, "\n")
	var strs []string
	var input []string
	inPos := 0
	inStrings := false
	ncase, nskip, nfail, nre := 0, 0, 0, 0
	haveRe := false
	re := regexp.MustCompile(`x`)
	refull := regexp.MustCompile(`x`)
	reL := regexp.MustCompile(`x`)
	refullL := regexp.MustCompile(`x`)
	for _, line := range lines {
		switch {
		case line == "":
			continue
		case line[0] == '#':
			continue
		case 'A' <= line[0] && line[0] <= 'Z':
			// Test name.
			continue
		case line == "strings":
			strs = nil
			inStrings = true
		case line == "regexps":
			inStrings = false
		case line[0] == '"':
			q, err := strconv.Unquote(line)
			if err != nil {
				fmt.Println("unquote", line, err)
				return
			}
			if inStrings {
				strs = append(strs, q)
				continue
			}
			// Is a regexp.
			haveRe = false
			r, err := regexp.Compile(q)
			if err != nil {
				if err.Error() != "error parsing regexp: invalid escape sequence: `\\C`" {
					fmt.Printf("compile %q: %v\n", q, err)
					nfail++
				}
				continue
			}
			full := `\A(?:` + q + `)\z`
			rf, err := regexp.Compile(full)
			if err != nil {
				fmt.Printf("compile full %q: %v\n", full, err)
				nfail++
				continue
			}
			re = r
			refull = rf
			reL = re.Copy()
			reL.Longest()
			refullL = refull.Copy()
			refullL.Longest()
			haveRe = true
			nre++
			input = nil
			inPos = 0
			for _, s := range strs {
				input = append(input, s)
			}
		case line[0] == '-' || '0' <= line[0] && line[0] <= '9':
			// A sequence of match results.
			ncase++
			if !haveRe {
				continue
			}
			text := input[inPos]
			inPos++
			if !isSingleBytes(text) && strings.Contains(re.String(), `\B`) {
				// RE2's \B considers every byte position,
				// so it sees 'not word boundary' in the
				// middle of UTF-8 sequences. This package
				// only considers the positions between runes,
				// so it disagrees. Skip those cases.
				nskip++
				continue
			}
			res := strings.Split(line, ";")
			for i := range res {
				var have []int
				var b bool
				switch i {
				case 0:
					have = clone(refull.FindStringSubmatchIndex(text)[:])
					b = refull.MatchString(text)
				case 1:
					have = clone(re.FindStringSubmatchIndex(text)[:])
					b = re.MatchString(text)
				case 2:
					have = clone(refullL.FindStringSubmatchIndex(text)[:])
					b = refullL.MatchString(text)
				default:
					have = clone(reL.FindStringSubmatchIndex(text)[:])
					b = reL.MatchString(text)
				}
				want := parseResult(res[i])
				if !equalInts(have[:], want[:]) || b != (len(want) > 0) {
					nfail++
					if nfail <= 10 {
						fmt.Printf("%q run %d on %q: have %v %v, want %v\n", re.String(), i, text, have, b, want)
					}
				}
			}
		default:
			fmt.Println("out of sync:", line)
			return
		}
	}
	fmt.Println("regexps:", nre, "cases:", ncase, "skipped:", nskip, "failures:", nfail)
	// Output:
	// regexps: 904 cases: 1888 skipped: 4 failures: 0
}

func readTestdata(name string) (string, error) {
	data, err := os.ReadFile("testdata/" + name)
	return string(data), err
}

func equalInts(a, b []int) bool {
	return slices.Equal(a, b)
}

func clone(a []int) []int {
	return slices.Clone(a)
}

func upper(b []byte) []byte {
	return bytes.ToUpper(b)
}

func isSingleBytes(s string) bool {
	for _, c := range s {
		if c >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func parseResult(res string) []int {
	var out []int
	// A single - indicates no match.
	if res == "-" {
		return out
	}
	for _, pair := range strings.Split(res, " ") {
		// - means no submatch.
		if pair == "-" {
			out = append(out, -1)
			out = append(out, -1)
			continue
		}
		k := strings.IndexByte(pair, '-')
		lo, _ := strconv.Atoi(pair[:k])
		hi, _ := strconv.Atoi(pair[k+1:])
		out = append(out, lo)
		out = append(out, hi)
	}
	return out
}

// ---- Benchmarks: a few patterns over ~100 KB of text ----

func benchText() string {
	words := []string{"the", "quick", "brown", "fox", "jumps", "over", "lazy", "dog", "Hello,", "World!",
		"alice@example.com", "2026-12-06", "regexp", "matching", "is", "fun", "1234", "x=42;", "naïve", "café"}
	var b strings.Builder
	x := uint32(1)
	for b.Len() < 100000 {
		x = x*1664525 + 1013904223
		b.WriteString(words[int(x>>16)%len(words)])
		if x%11 == 0 {
			b.WriteByte('\n')
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

var benchSink int

func benchFindAll(b *testing.B, pat string) {
	re := regexp.MustCompile(pat)
	text := benchText()
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSink += len(re.FindAllStringIndex(text, -1))
	}
}

func BenchmarkLiteral(b *testing.B)  { benchFindAll(b, `matching`) }
func BenchmarkWord(b *testing.B)     { benchFindAll(b, `\b\w+ing\b`) }
func BenchmarkEmail(b *testing.B)    { benchFindAll(b, `[a-z]+@[a-z]+\.com`) }
func BenchmarkDate(b *testing.B)     { benchFindAll(b, `(\d{4})-(\d{2})-(\d{2})`) }
func BenchmarkAlt(b *testing.B)      { benchFindAll(b, `fox|dog|cat|bird`) }
func BenchmarkCaseFold(b *testing.B) { benchFindAll(b, `(?i)hello`) }
func BenchmarkNoMatch(b *testing.B)  { benchFindAll(b, `zzz[0-9]+`) }

func BenchmarkSubmatch(b *testing.B) {
	re := regexp.MustCompile(`(\w+)=(\d+);`)
	text := benchText()
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSink += len(re.FindAllStringSubmatch(text, -1))
	}
}

func BenchmarkReplaceAll(b *testing.B) {
	re := regexp.MustCompile(`\d+`)
	text := benchText()
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSink += len(re.ReplaceAllString(text, "<$0>"))
	}
}

func BenchmarkMatchShort(b *testing.B) {
	re := regexp.MustCompile(`^[a-z]+\[[0-9]+\]$`)
	for i := 0; i < b.N; i++ {
		if re.MatchString("adam[23]") {
			benchSink++
		}
	}
}

func BenchmarkCompile(b *testing.B) {
	for i := 0; i < b.N; i++ {
		re := regexp.MustCompile(`^(?:[a-z0-9._%+-]+)@(?:[a-z0-9-]+\.)+[a-z]{2,}$`)
		benchSink += re.NumSubexp()
	}
}

var findTests = []findTest{
	{``, ``, -1},
	{`^abcdefg`, "abcdefg", -1},
	{`a+`, "baaab", -1},
	{`a`, "bababaab", -1},
	{`a`, "bababaab", 0},
	{`a`, "bababaab", 1},
	{`a`, "bababaab", 2},
	{`a`, "bababaab", 3},
	{`a`, "bababaab", 4},
	{`a`, "bababaab", 5},
	{"abcd..", "abcdef", -1},
	{`a`, "a", -1},
	{`x`, "y", -1},
	{`b`, "abc", -1},
	{`.`, "a", -1},
	{`.*`, "abcdef", -1},
	{`^`, "abcde", -1},
	{`$`, "abcde", -1},
	{`^abcd$`, "abcd", -1},
	{`^bcd'`, "abcdef", -1},
	{`^abcd$`, "abcde", -1},
	{`a+`, "baaab", -1},
	{`a*`, "baaab", -1},
	{`[a-z]+`, "abcd", -1},
	{`[^a-z]+`, "ab1234cd", -1},
	{`[a\-\]z]+`, "az]-bcz", -1},
	{`[^\n]+`, "abcd\n", -1},
	{`[日本語]+`, "日本語日本語", -1},
	{`日本語+`, "日本語", -1},
	{`日本語+`, "日本語語語語", -1},
	{`()`, "", -1},
	{`(a)`, "a", -1},
	{`(.)(.)`, "日a", -1},
	{`(.*)`, "", -1},
	{`(.*)`, "abcd", -1},
	{`(..)(..)`, "abcd", -1},
	{`(([^xyz]*)(d))`, "abcd", -1},
	{`((a|b|c)*(d))`, "abcd", -1},
	{`(((a|b|c)*)(d))`, "abcd", -1},
	{`\a\f\n\r\t\v`, "\a\f\n\r\t\v", -1},
	{`[\a\f\n\r\t\v]+`, "\a\f\n\r\t\v", -1},
	{`a*(|(b))c*`, "aacc", -1},
	{`(.*).*`, "ab", -1},
	{`[.]`, ".", -1},
	{`/$`, "/abc/", -1},
	{`/$`, "/abc", -1},
	{`.`, "abc", -1},
	{`(.)`, "abc", -1},
	{`.(.)`, "abcd", -1},
	{`ab*`, "abbaab", -1},
	{`a(b*)`, "abbaab", -1},
	{`ab$`, "cab", -1},
	{`axxb$`, "axxcb", -1},
	{`data`, "daXY data", -1},
	{`da(.)a$`, "daXY data", -1},
	{`zx+`, "zzx", -1},
	{`ab$`, "abcab", -1},
	{`(aa)*$`, "a", -1},
	{`(?:.|(?:.a))`, "", -1},
	{`(?:A(?:A|a))`, "Aa", -1},
	{`(?:A|(?:A|a))`, "a", -1},
	{`(a){0}`, "", -1},
	{`(?-s)(?:(?:^).)`, "\n", -1},
	{`(?s)(?:(?:^).)`, "\n", -1},
	{`(?:(?:^).)`, "\n", -1},
	{`\b`, "x", -1},
	{`\b`, "xx", -1},
	{`\b`, "x y", -1},
	{`\b`, "xx yy", -1},
	{`\B`, "x", -1},
	{`\B`, "xx", -1},
	{`\B`, "x y", -1},
	{`\B`, "xx yy", -1},
	{`(|a)*`, "aa", -1},
	{`0A|0[aA]`, "0a", -1},
	{`0[aA]|0A`, "0a", -1},
	{`[^\S\s]`, "abcd", -1},
	{`[^\S[:space:]]`, "abcd", -1},
	{`[^\D\d]`, "abcd", -1},
	{`[^\D[:digit:]]`, "abcd", -1},
	{`(?i)\W`, "x", -1},
	{`(?i)\W`, "k", -1},
	{`(?i)\W`, "s", -1},
	{"\\`", "`", -1},
	{"[\\`]+", "`", -1},
	{"\ufffd", "\xff", -1},
	{"\ufffd", "hello\xffworld", -1},
	{`.*`, "hello\xffworld", -1},
	{`\x{fffd}`, "\xc2\x00", -1},
	{"[\ufffd]", "\xff", -1},
	{`[\x{fffd}]`, "\xc2\x00", -1},
	{".", "qwertyuiopasdfghjklzxcvbnm1234567890", -1},
}

var replaceTests = []replaceTest{
	{"", "", ""},
	{"", "x", ""},
	{"", "", "abc"},
	{"", "x", "abc"},
	{"b", "", ""},
	{"b", "x", ""},
	{"b", "", "abc"},
	{"b", "x", "abc"},
	{"y", "", ""},
	{"y", "x", ""},
	{"y", "", "abc"},
	{"y", "x", "abc"},
	{"[a-c]*", "x", "\u65e5"},
	{"[^\u65e5]", "x", "abc\u65e5def"},
	{"^[a-c]*", "x", "abcdabc"},
	{"[a-c]*$", "x", "abcdabc"},
	{"^[a-c]*$", "x", "abcdabc"},
	{"^[a-c]*", "x", "abc"},
	{"[a-c]*$", "x", "abc"},
	{"^[a-c]*$", "x", "abc"},
	{"^[a-c]*", "x", "dabce"},
	{"[a-c]*$", "x", "dabce"},
	{"^[a-c]*$", "x", "dabce"},
	{"^[a-c]*", "x", ""},
	{"[a-c]*$", "x", ""},
	{"^[a-c]*$", "x", ""},
	{"^[a-c]+", "x", "abcdabc"},
	{"[a-c]+$", "x", "abcdabc"},
	{"^[a-c]+$", "x", "abcdabc"},
	{"^[a-c]+", "x", "abc"},
	{"[a-c]+$", "x", "abc"},
	{"^[a-c]+$", "x", "abc"},
	{"^[a-c]+", "x", "dabce"},
	{"[a-c]+$", "x", "dabce"},
	{"^[a-c]+$", "x", "dabce"},
	{"^[a-c]+", "x", ""},
	{"[a-c]+$", "x", ""},
	{"^[a-c]+$", "x", ""},
	{"abc", "def", "abcdefg"},
	{"bc", "BC", "abcbcdcdedef"},
	{"abc", "", "abcdabc"},
	{"x", "xXx", "xxxXxxx"},
	{"abc", "d", ""},
	{"abc", "d", "abc"},
	{".+", "x", "abc"},
	{"[a-c]*", "x", "def"},
	{"[a-c]+", "x", "abcbcdcdedef"},
	{"[a-c]*", "x", "abcbcdcdedef"},
	{"a+", "($0)", "banana"},
	{"a+", "(${0})", "banana"},
	{"a+", "(${0})$0", "banana"},
	{"a+", "(${0})$0", "banana"},
	{"hello, (.+)", "goodbye, ${1}", "hello, world"},
	{"hello, (.+)", "goodbye, $1x", "hello, world"},
	{"hello, (.+)", "goodbye, ${1}x", "hello, world"},
	{"hello, (.+)", "<$0><$1><$2><$3>", "hello, world"},
	{"hello, (?P<noun>.+)", "goodbye, $noun!", "hello, world"},
	{"hello, (?P<noun>.+)", "goodbye, ${noun}", "hello, world"},
	{"(?P<x>hi)|(?P<x>bye)", "$x$x$x", "hi"},
	{"(?P<x>hi)|(?P<x>bye)", "$x$x$x", "bye"},
	{"(?P<x>hi)|(?P<x>bye)", "$xyz", "hi"},
	{"(?P<x>hi)|(?P<x>bye)", "${x}yz", "hi"},
	{"(?P<x>hi)|(?P<x>bye)", "hello $$x", "hi"},
	{"a+", "${oops", "aaa"},
	{"a+", "$$", "aaa"},
	{"a+", "$", "aaa"},
	{"(x)?", "$1", "123"},
	{"abc", "$1", "123"},
	{"(a)(b){0}(c)", ".$1|$3.", "xacxacx"},
	{"(a)(((b))){0}c", ".$1.", "xacxacx"},
	{"((a(b){0}){3}){5}(h)", "y caramb$2", "say aaaaaaaaaaaaaaaah"},
	{"((a(b){0}){3}){5}h", "y caramb$2", "say aaaaaaaaaaaaaaaah"},
	{"a+", "($0)", "banana"},
	{"a+", "(${0})", "banana"},
	{"a+", "(${0})$0", "banana"},
	{"a+", "(${0})$0", "banana"},
	{"hello, (.+)", "goodbye, ${1}", "hello, world"},
	{"hello, (?P<noun>.+)", "goodbye, $noun!", "hello, world"},
	{"hello, (?P<noun>.+)", "goodbye, ${noun}", "hello, world"},
	{"(?P<x>hi)|(?P<x>bye)", "$x$x$x", "hi"},
	{"(?P<x>hi)|(?P<x>bye)", "$x$x$x", "bye"},
	{"(?P<x>hi)|(?P<x>bye)", "$xyz", "hi"},
	{"(?P<x>hi)|(?P<x>bye)", "${x}yz", "hi"},
	{"(?P<x>hi)|(?P<x>bye)", "hello $$x", "hi"},
	{"a+", "${oops", "aaa"},
	{"a+", "$$", "aaa"},
	{"a+", "$", "aaa"},
}

var metaPats = []string{
	``,
	`foo`,
	`日本語+`,
	`foo\.\$`,
	`foo.\$`,
	`!@#$%^&*()_+-=[{]}\|,<.>/?~`,
	`^0^0$`,
	`^0^`,
	`^0$`,
	`$0^`,
	`$0$`,
	`^^0$$`,
	`^$^$`,
	`$$0^^`,
	`a\x{fffd}b`,
	`\x{fffd}b`,
	"\ufffd",
}

var subexpPats = []string{
	``,
	`.*`,
	`abba`,
	`ab(b)a`,
	`ab(.*)a`,
	`(.*)ab(.*)a`,
	`(.*)(ab)(.*)a`,
	`(.*)((a)b)(.*)a`,
	`(.*)(\(ab)(.*)a`,
	`(.*)(\(a\)b)(.*)a`,
	`(?P<foo>.*)(?P<bar>(a)b)(?P<foo>.*)a`,
}

var splitTests = []splitTest{
	{"foo:and:bar", ":", -1},
	{"foo:and:bar", ":", 1},
	{"foo:and:bar", ":", 2},
	{"foo:and:bar", "foo", -1},
	{"foo:and:bar", "bar", -1},
	{"foo:and:bar", "baz", -1},
	{"baabaab", "a", -1},
	{"baabaab", "a*", -1},
	{"baabaab", "ba*", -1},
	{"foobar", "f*b*", -1},
	{"foobar", "f+.*b+", -1},
	{"foobooboar", "o{2}", -1},
	{"a,b,c,d,e,f", ",", 3},
	{"a,b,c,d,e,f", ",", 0},
	{",", ",", -1},
	{",,,", ",", -1},
	{"", ",", -1},
	{"", ".*", -1},
	{"", ".+", -1},
	{"", "", -1},
	{"foobar", "", -1},
	{"abaabaccadaaae", "a*", 5},
	{":x:y:z:", ":", -1},
}

var goodRe = []string{
	``,
	`.`,
	`^.$`,
	`a`,
	`a*`,
	`a+`,
	`a?`,
	`a|b`,
	`a*|b*`,
	`(a*|b)(c*|d)`,
	`[a-z]`,
	`[a-abc-c\-\]\[]`,
	`[a-z]+`,
	`[abc]`,
	`[^1234]`,
	`[^\n]`,
	`\!\\`,
}

var badRe = []string{
	`*`,
	`+`,
	`?`,
	`(abc`,
	`abc)`,
	`x[a-z`,
	`[z-a]`,
	`abc\`,
	`a**`,
	`a*+`,
	`\x`,
	strings.Repeat(`\pL`, 27000),
}

