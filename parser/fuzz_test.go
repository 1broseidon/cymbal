package parser

import (
	"bytes"
	"strings"
	"testing"
)

var fuzzLanguages = []struct {
	lang string
	file string
}{
	{"go", "fuzz.go"},
	{"javascript", "fuzz.js"},
	{"typescript", "fuzz.ts"},
	{"python", "fuzz.py"},
	{"kotlin", "fuzz.kt"},
	{"hcl", "fuzz.tf"},
	{"rust", "fuzz.rs"},
	{"swift", "fuzz.swift"},
}

func FuzzParseBytes(f *testing.F) {
	f.Add(uint8(0), []byte("package p\nfunc Foo() {}\n"))
	f.Add(uint8(1), []byte("export function bar(x) { return x + 1 }\n"))
	f.Add(uint8(2), []byte("interface A { x: number }\nclass B implements A { x = 1 }\n"))
	f.Add(uint8(3), []byte("def hello(name):\n    return name\n"))
	f.Add(uint8(4), []byte("data class User(val id: Int)\nfun broken( {\nclass Recovered\n"))
	f.Add(uint8(5), []byte("resource \"aws_s3_bucket\" \"b\" {}\n"))
	f.Add(uint8(6), []byte("pub struct S; impl S { pub fn f() {} }\n"))
	f.Add(uint8(7), []byte("struct Widget { func render() {} }\n"))
	f.Add(uint8(0), []byte("package p\nfunc Keep() {}\n\x00binary\x00junk"))
	f.Add(uint8(4), []byte("@Ann(x)\npublic sealed class X {\n"))

	f.Fuzz(func(t *testing.T, langIdx uint8, src []byte) {
		// Guard against huge adversarial payloads slowing down fuzz iterations.
		if len(src) > 16*1024 {
			return
		}
		target := fuzzLanguages[int(langIdx)%len(fuzzLanguages)]
		res, err := ParseBytes(src, target.file, target.lang)
		if err != nil {
			t.Fatalf("ParseBytes(%s) returned unexpected error: %v", target.lang, err)
		}

		// Line bounds and BodyHash invariants for every extracted symbol.
		effectiveSrc := src
		if i := bytes.IndexByte(src, 0); i >= 0 {
			effectiveSrc = src[:i]
		}
		maxLine := bytes.Count(effectiveSrc, []byte("\n")) + 1
		for _, sym := range res.Symbols {
			if sym.StartLine < 1 || sym.EndLine < sym.StartLine {
				t.Fatalf("%s symbol %q has invalid line span %d..%d", target.lang, sym.Name, sym.StartLine, sym.EndLine)
			}
			if sym.EndLine > maxLine+1 {
				t.Fatalf("%s symbol %q EndLine %d exceeds maxLine %d", target.lang, sym.Name, sym.EndLine, maxLine)
			}
			if len(sym.BodyHash) != bodyHashBytes*2 {
				t.Fatalf("%s symbol %q BodyHash %q len=%d, want %d", target.lang, sym.Name, sym.BodyHash, len(sym.BodyHash), bodyHashBytes*2)
			}
		}

		// NUL-truncation invariant: appending a NUL byte and arbitrary tail must
		// produce the exact same symbols as parsing the prefix before NUL.
		if bytes.IndexByte(src, 0) < 0 {
			withNul := append(append([]byte(nil), src...), 0, 'f', 'u', 'n', 'c', ' ', 'Z', '(', ')', '{', '}')
			resNul, err := ParseBytes(withNul, target.file, target.lang)
			if err != nil {
				t.Fatalf("ParseBytes(%s) with NUL tail failed: %v", target.lang, err)
			}
			if len(resNul.Symbols) != len(res.Symbols) {
				t.Fatalf("%s NUL tail changed symbol count: %d vs %d", target.lang, len(res.Symbols), len(resNul.Symbols))
			}
		}
	})
}

func TestBodyHashProperties(t *testing.T) {
	base := "package p\n\nfunc Alpha(x int) int {\n\treturn x + 1\n}\n"
	shifted := "package p\n\n// leading comment\n// another line\n\nfunc Alpha(x int) int {\n\treturn x + 1\n}\n"
	crlfTrailing := "package p\r\n\r\nfunc Alpha(x int) int {   \r\n\treturn x + 1\t\r\n}\r\n"
	edited := "package p\n\nfunc Alpha(x int) int {\n\treturn x + 2\n}\n"

	parseHash := func(src string) string {
		t.Helper()
		res, err := ParseBytes([]byte(src), "p.go", "go")
		if err != nil {
			t.Fatalf("ParseBytes: %v", err)
		}
		for _, s := range res.Symbols {
			if s.Name == "Alpha" {
				return s.BodyHash
			}
		}
		t.Fatalf("symbol Alpha not found in %q", src)
		return ""
	}

	hBase := parseHash(base)
	if hShifted := parseHash(shifted); hShifted != hBase {
		t.Errorf("BodyHash changed when function moved lines: %s vs %s", hBase, hShifted)
	}
	if hCRLF := parseHash(crlfTrailing); hCRLF != hBase {
		t.Errorf("BodyHash changed under CRLF / trailing whitespace: %s vs %s", hBase, hCRLF)
	}
	if hEdited := parseHash(edited); hEdited == hBase {
		t.Errorf("BodyHash did not change when body changed: both %s", hBase)
	}

	// bodyHash clamps out-of-range lines safely without panicking.
	lines := bytes.Split([]byte(strings.TrimSpace(base)), []byte("\n"))
	if got := bodyHash(lines, -5, 999); len(got) != bodyHashBytes*2 {
		t.Errorf("bodyHash clamped len = %d, want %d", len(got), bodyHashBytes*2)
	}
}
