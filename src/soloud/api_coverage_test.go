package soloud

// API coverage checker — the port of scripts/checksanity.py's intent
// ("Complains if some API call is not tested").
//
// checksanity.py iterates soloud_codegen.soloud_func (the codegen'd public
// C API), skips *Ex / *destroy / ctor variants, and greps the sanity
// sources for each name, complaining about any API the sanity suite never
// references. This test ports that rule to the Go port:
//
//   - The filtered API list lives in testdata/api_coverage.txt, generated
//     once by testdata/gen_api_list.py from the upstream snapshot's
//     soloud_codegen.py (400 APIs, not counting ctor/dtor/ex). Each line
//     carries the C++ API name, the Go receiver class, and the Go
//     identifier the 1:1 port uses.
//   - Like checkfiles(), the reference corpus is the sanity suite: every
//     *_test.go in this package. An API counts as covered when its Go
//     identifier appears on a word boundary anywhere in the corpus —
//     comments included, exactly like the C++ grep (which is how
//     sanity.cpp's own comment blocks satisfy its checker).
//   - As a drift guard the test also verifies every listed identifier is
//     actually declared in the package (and every receiver class is a
//     declared type), so a renamed method fails here instead of silently
//     passing the coverage scan.
//
// Justified gaps (plan §1/§14): none remain. The Openmpt audiosource — the
// last entry — shipped in Phase 14 with the graceful DLL_NOT_FOUND path and
// is covered by soloud_openmpt_test.go, so its entry was removed from this
// map. sanity.cpp's TODO list (Monotone, Openmpt, Queue) is fully retired:
// Monotone and Queue are covered by the Phase 8/9 suites.

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// justifiedGapClasses lists the classes whose APIs are intentionally
// unimplemented (documented feature gaps), keyed by Go receiver class.
// Empty since Phase 14: Openmpt shipped with its graceful DLL_NOT_FOUND
// path and is covered by soloud_openmpt_test.go.
var justifiedGapClasses = map[string]string{}

type apiEntry struct {
	cpp   string // e.g. "Soloud.play" or "SoLoud::Wav"
	class string // Go receiver class, "" for package-level funcs
	goID  string // Go identifier (method, func, or New<Class> ctor)
}

func loadAPICoverageList(t *testing.T) []apiEntry {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "api_coverage.txt"))
	if err != nil {
		t.Fatalf("api coverage list missing (run testdata/gen_api_list.py): %v", err)
	}
	defer f.Close()

	var entries []apiEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) != 3 {
			t.Fatalf("malformed api_coverage.txt line: %q", line)
		}
		entries = append(entries, apiEntry{cpp: parts[0], class: parts[1], goID: parts[2]})
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("reading api_coverage.txt: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("api_coverage.txt contains no APIs")
	}
	return entries
}

// scanPackageSources concatenates the package's non-test sources (the
// existence-check corpus) and collects declared func identifiers and type
// names.
func scanPackageSources(t *testing.T) (source string, funcs, types map[string]bool) {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	funcs = map[string]bool{}
	types = map[string]bool{}
	funcRe := regexp.MustCompile(`func (?:\([^)]*\) )?([A-Za-z0-9_]+)\(`)
	typeRe := regexp.MustCompile(`type ([A-Za-z0-9_]+) `)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("reading %s: %v", f, err)
		}
		src := string(data)
		source += src
		for _, m := range funcRe.FindAllStringSubmatch(src, -1) {
			funcs[m[1]] = true
		}
		for _, m := range typeRe.FindAllStringSubmatch(src, -1) {
			types[m[1]] = true
		}
	}
	return source, funcs, types
}

// scanTestCorpus concatenates every *_test.go in the package except the
// checker itself — the Go counterpart of checksanity.py's glob over
// ../src/tools/sanity/*.cpp|h (which does not scan checksanity.py either).
func scanTestCorpus(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	var b strings.Builder
	for _, f := range files {
		if f == "api_coverage_test.go" {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("reading %s: %v", f, err)
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	return b.String()
}

// TestAPICoverage is the checksanity.py port: every public API (not
// counting ctor/dtor/Ex variants, like the Python) must be referenced by
// the sanity suite, and every listed API must exist in the package.
func TestAPICoverage(t *testing.T) {
	entries := loadAPICoverageList(t)
	corpus := scanTestCorpus(t)
	_, funcs, types := scanPackageSources(t)

	untested := []string{}
	justified := []string{}
	for _, e := range entries {
		gapClass, isGap := justifiedGapClasses[e.class]
		if isGap {
			// Documented feature gap: the class may not exist in the
			// package at all (openmpt is Phase 14). The gap is retired the
			// moment the class name shows up in the suite corpus.
			re := regexp.MustCompile(`\b` + regexp.QuoteMeta(e.class) + `\b`)
			if re.MatchString(corpus) {
				t.Errorf("API %s is listed as a justified gap but its class %q is now referenced by the suite; drop %q from justifiedGapClasses", e.cpp, e.class, e.class)
			} else {
				justified = append(justified, e.cpp+" — "+gapClass)
			}
			continue
		}

		// Existence drift guard: the identifier must be declared in the
		// package and, when it is a method, the receiver class must be a
		// declared type.
		if !funcs[e.goID] {
			t.Errorf("API %s maps to Go identifier %q which is not declared in the package (stale api_coverage.txt or renamed method)", e.cpp, e.goID)
			continue
		}
		if e.class != "" && !types[e.class] {
			t.Errorf("API %s maps to receiver class %q which is not a declared type", e.cpp, e.class)
			continue
		}

		// The checksanity.py rule: word-boundary reference in the sanity
		// corpus (comments count, exactly like the C++ grep).
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(e.goID) + `\b`)
		if re.MatchString(corpus) {
			continue
		}
		untested = append(untested, e.cpp)
	}

	sort.Strings(untested)
	if len(untested) > 0 {
		t.Errorf("%d / %d APIs untested. Get to work!\n  %s",
			len(untested), len(entries), strings.Join(untested, "\n  "))
		return
	}
	if len(justified) > 0 {
		t.Logf("%d documented gap(s) (not counting ctor/dtor/ex):\n  %s",
			len(justified), strings.Join(justified, "\n  "))
	}
	t.Logf("All good! (%d, not counting ctor/dtor/ex)", len(entries))
}
