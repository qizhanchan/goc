package main

// These tests need upstream's source; they are skipped without it.
//
//	(in tools/esgen)
//	GO_ELASTICSEARCH=<go-elasticsearch checkout> go test ./esapi
//
// TestComplete reads upstream and the committed package with regular
// expressions of its own, sharing nothing with the generator, and compares for
// every endpoint its name, methods, path, parameters and required fields.

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

const pkgDir = "../../../std/database/elasticsearch/esapi"

func checkout(t *testing.T) string {
	dir := os.Getenv("GO_ELASTICSEARCH")
	if dir == "" {
		t.Skip("GO_ELASTICSEARCH is not set")
	}
	return dir
}

// shape is what an endpoint sends.
type shape struct {
	name, methods, path, params, required string
}

var (
	upDo      = regexp.MustCompile(`(?ms)^func \(r (\w+Request)\) Do\(.*?^}`)
	upStart   = regexp.MustCompile(`instrument\.Start\(providedCtx, "([^"]+)"\)`)
	upMethod  = regexp.MustCompile(`method = "(\w+)"`)
	upWrite   = regexp.MustCompile(`(?:value := strconv\.\w+\((?:int64\()?\*r\.(\w+)|path\.WriteString\((.*)\)\n)`)
	upParam   = regexp.MustCompile(`params\["([^"]+)"\]`)
	upError   = regexp.MustCompile(`errors\.New\("([^"]+)"\)`)
	upField   = regexp.MustCompile(`r\.(\w+)`)
	gocDo     = regexp.MustCompile(`(?ms)^func \(move r (\w+Request)\) Do\(.*?^}`)
	gocCall   = regexp.MustCompile(`newCall\(ctx, tp, "([^"]+)", "(\w+)"\)`)
	gocMethod = regexp.MustCompile(`c\.method = "(\w+)"`)
	gocPath   = regexp.MustCompile(`c\.(lit|seg|segs|part|parts)\((.*)\)\n`)
	gocParam  = regexp.MustCompile(`c\.(?:str|list|boolean|integer|int64|float|duration)\("([^"]+)"`)
)

func sorted(matches [][]string) string {
	var out []string
	for _, m := range matches {
		out = append(out, m[1])
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func upstreamShapes(t *testing.T, dir string) map[string]shape {
	files, err := filepath.Glob(filepath.Join(dir, "esapi", "api.*.go"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]shape{}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range upDo.FindAllStringSubmatch(string(src), -1) {
			body := m[0]
			s := shape{name: upStart.FindStringSubmatch(body)[1], methods: sorted(upMethod.FindAllStringSubmatch(body, -1)),
				params: sorted(upParam.FindAllStringSubmatch(body, -1)), required: sorted(upError.FindAllStringSubmatch(body, -1))}
			value := ""
			for _, w := range upWrite.FindAllStringSubmatch(body, -1) {
				switch arg := w[2]; {
				case w[1] != "":
					value = w[1]
				case arg == `"http://"`:
				case arg == "value":
					s.path += "{" + value + "}"
				case strings.HasPrefix(arg, `"`):
					s.path += strings.Trim(arg, `"`)
				default:
					s.path += "{" + upField.FindStringSubmatch(arg)[1] + "}"
				}
			}
			out[m[1]] = s
		}
	}
	return out
}

func gocShapes(t *testing.T) map[string]shape {
	files, err := filepath.Glob(filepath.Join(pkgDir, "*.goc"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]shape{}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range gocDo.FindAllStringSubmatch(string(src), -1) {
			body := m[0]
			call := gocCall.FindStringSubmatch(body)
			methods := [][]string{{"", call[2]}}
			methods = append(methods, gocMethod.FindAllStringSubmatch(body, -1)...)
			params := gocParam.FindAllStringSubmatch(body, -1)
			if strings.Contains(body, "c.common(r.Pretty, r.Human, r.ErrorTrace, r.FilterPath[:])") {
				for _, p := range []string{"pretty", "human", "error_trace", "filter_path"} {
					params = append(params, []string{"", p})
				}
			}
			s := shape{name: call[1], methods: sorted(methods), params: sorted(params),
				required: sorted(upError.FindAllStringSubmatch(body, -1))}
			for _, p := range gocPath.FindAllStringSubmatch(body, -1) {
				if p[1] == "lit" {
					s.path += strings.Trim(p[2], `"`)
				} else {
					s.path += "/{" + upField.FindStringSubmatch(p[2])[1] + "}"
				}
			}
			out[m[1]] = s
		}
	}
	return out
}

func TestComplete(t *testing.T) {
	want, got := upstreamShapes(t, checkout(t)), gocShapes(t)
	if len(want) < 500 || len(got) != len(want) {
		t.Fatalf("upstream has %d endpoints, goc %d", len(want), len(got))
	}
	params := 0
	for name, w := range want {
		if g := got[name]; g != w {
			t.Errorf("%s:\n  goc      %+v\n  upstream %+v", name, g, w)
		}
		params += len(strings.Fields(w.params))
	}
	// Every endpoint is a method of the API or of one of its namespaces.
	index, err := os.ReadFile(filepath.Join(checkout(t), "esapi", "api._.go"))
	if err != nil {
		t.Fatal(err)
	}
	var wantCalls, gotCalls []string
	blocks := regexp.MustCompile(`(?ms)^type (\w+) struct \{\n(.*?)^}`)
	for _, b := range blocks.FindAllStringSubmatch(string(index), -1) {
		for _, f := range regexp.MustCompile(`(?m)^\t(\w+) +(\w+)$`).FindAllStringSubmatch(b[2], -1) {
			wantCalls = append(wantCalls, b[1]+"."+f[1]+" "+f[2]+"Request")
		}
	}
	method := regexp.MustCompile(`(?m)^func \(a \*const (\w+)\) (\w+)\(ctx context\.Context, move r (\w+)\)`)
	files, _ := filepath.Glob(filepath.Join(pkgDir, "*.goc"))
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range method.FindAllStringSubmatch(string(src), -1) {
			gotCalls = append(gotCalls, m[1]+"."+m[2]+" "+m[3])
		}
	}
	sort.Strings(wantCalls)
	sort.Strings(gotCalls)
	if !slices.Equal(wantCalls, gotCalls) {
		t.Errorf("methods differ: goc has %d, upstream %d", len(gotCalls), len(wantCalls))
	}
	t.Logf("%d endpoints, %d methods, %d parameters", len(want), len(gotCalls), params)
}

// The committed files are what the generator writes now.
func TestUpToDate(t *testing.T) {
	src, out := checkout(t), t.TempDir()
	if err := run(src, out); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(out, "*.goc"))
	for _, f := range files {
		fresh, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		committed, err := os.ReadFile(filepath.Join(pkgDir, filepath.Base(f)))
		if err != nil || !bytes.Equal(fresh, committed) {
			t.Errorf("%s is out of date", filepath.Base(f))
		}
	}
}
