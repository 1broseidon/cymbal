package parser

import (
	"bytes"
	"regexp"
	"sort"
	"strings"

	"github.com/1broseidon/cymbal/symbols"
)

// Glimmer templates in .gts/.gjs files are strict mode: every name a template
// uses is a keyword, a block param, `this`, an @arg, or a binding from the
// surrounding JS scope. The last two are what other code can reference, so
// they are recorded as refs; the rest are skipped.
//
// Component tags (<Card>, <ui.Button>, <this.Panel>) and the head of a
// mustache or subexpression ({{formatDate x}}, (fn this.open)) are
// invocations and become call refs. In a mustache, a dotted head such as
// `this.x` or `Kind.Primary` becomes a call only when arguments follow, since
// {{this.count}} is usually a property read; a subexpression head is always
// called. Other names, such as this.open passed as an argument, become use
// refs. As in the TS/JS parse, a call is named by its last segment
// (`h.label` -> label) and a use by its first (`this.a.b` -> a). `this.args.x`
// is the same as @x and is skipped.

// glimmerKeywords are the built-in template keywords, which never refer to a
// JS binding.
var glimmerKeywords = map[string]bool{
	"if": true, "unless": true, "each": true, "each-in": true, "let": true,
	"with": true, "yield": true, "else": true, "as": true,
	"has-block": true, "has-block-params": true, "outlet": true,
	"component": true, "helper": true, "modifier": true, "in-element": true,
	"debugger": true, "log": true, "mount": true, "mut": true,
	"readonly": true, "unbound": true, "unique-id": true,
	"true": true, "false": true, "null": true, "undefined": true, "this": true,
}

var glimmerBlockParamsRE = regexp.MustCompile(`\bas\s*\|([^|]*)\|`)

// glimmerTemplateRefs returns the refs made inside the given template blocks
// of src, with lines counted in src.
func glimmerTemplateRefs(src []byte, blocks []glimmerBlock, lang string) []symbols.Ref {
	if len(blocks) == 0 {
		return nil
	}
	lineStarts := []int{0}
	for i, c := range src {
		if c == '\n' {
			lineStarts = append(lineStarts, i+1)
		}
	}
	lineAt := func(off int) int {
		return sort.Search(len(lineStarts), func(i int) bool { return lineStarts[i] > off })
	}

	var refs []symbols.Ref
	for _, b := range blocks {
		start := b.start + len(glimmerOpen)
		end := b.end
		if bytes.HasSuffix(src[:end], glimmerClose) {
			end -= len(glimmerClose)
		}
		if start >= end {
			continue
		}
		body := blankTemplateComments(src[start:end])
		params := templateBlockParams(body)
		emit := func(off int, path []byte, kind string) {
			name, ok := templatePathRef(path, kind == symbols.RefKindCall, params)
			if !ok {
				return
			}
			refs = append(refs, symbols.Ref{Name: name, Line: lineAt(start + off), Language: lang, Kind: kind})
		}
		scanTemplateTags(body, emit)
		scanTemplateMustaches(body, emit)
	}
	return refs
}

// blankTemplateComments returns a copy of body with {{!-- --}}, {{! }} and
// <!-- --> comments overwritten by spaces, newlines kept.
func blankTemplateComments(body []byte) []byte {
	out := append([]byte(nil), body...)
	blank := func(from, to int) {
		for j := from; j < to && j < len(out); j++ {
			if out[j] != '\n' {
				out[j] = ' '
			}
		}
	}
	for i := 0; i < len(out); i++ {
		var closer string
		switch {
		case bytes.HasPrefix(out[i:], []byte("{{!--")):
			closer = "--}}"
		case bytes.HasPrefix(out[i:], []byte("{{!")):
			closer = "}}"
		case bytes.HasPrefix(out[i:], []byte("<!--")):
			closer = "-->"
		default:
			continue
		}
		end := len(out)
		if k := bytes.Index(out[i+3:], []byte(closer)); k >= 0 {
			end = i + 3 + k + len(closer)
		}
		blank(i, end)
		i = end - 1
	}
	return out
}

// templateBlockParams returns every name bound by `as |…|` in the template.
// Scope is ignored: a name bound anywhere in the block is skipped everywhere
// in it, which only drops a ref when a block param shadows a JS binding.
func templateBlockParams(body []byte) map[string]bool {
	params := map[string]bool{}
	for _, m := range glimmerBlockParamsRE.FindAllSubmatch(body, -1) {
		for _, name := range bytes.Fields(m[1]) {
			params[string(name)] = true
		}
	}
	return params
}

// scanTemplateTags emits a call ref for each component opening tag. Plain
// lowercase tags are HTML elements, and named blocks (<:footer>) and @arg
// tags name nothing in JS.
func scanTemplateTags(body []byte, emit func(off int, path []byte, kind string)) {
	for i := 0; i+1 < len(body); i++ {
		if body[i] != '<' || !isTemplatePathStart(body[i+1]) {
			continue
		}
		j := i + 1
		for j < len(body) && isTemplatePathByte(body[j]) {
			j++
		}
		name := body[i+1 : j]
		head, _, dotted := bytes.Cut(name, []byte("."))
		if head[0] == '@' || head[0] == ':' {
			i = j - 1
			continue
		}
		if dotted || (head[0] >= 'A' && head[0] <= 'Z') {
			emit(i, name, symbols.RefKindCall)
		}
		i = j - 1
	}
}

// scanTemplateMustaches emits refs for the names used in each {{…}}.
func scanTemplateMustaches(body []byte, emit func(off int, path []byte, kind string)) {
	for i := 0; i+1 < len(body); i++ {
		if body[i] != '{' || body[i+1] != '{' {
			continue
		}
		j := i + 2
		for j < len(body) && (body[j] == '{' || body[j] == '~') {
			j++
		}
		if j < len(body) && body[j] == '/' {
			if k := bytes.Index(body[j:], []byte("}}")); k >= 0 {
				i = j + k + 1
				continue
			}
			return
		}
		if j < len(body) && (body[j] == '#' || body[j] == '^') {
			j++
		}
		i = scanMustacheBody(body, j, emit) - 1
	}
}

// scanMustacheBody emits refs for the tokens of one mustache starting at j
// and returns the offset just past its closing braces.
func scanMustacheBody(body []byte, j int, emit func(off int, path []byte, kind string)) int {
	head := mustacheHead
	for j < len(body) {
		c := body[j]
		switch {
		case bytes.HasPrefix(body[j:], []byte("}}")):
			return j + 2
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '~' || c == '=' || c == '}':
			j++
		case c == '"' || c == '\'':
			j = skipQuoted(body, j)
			head = notHead
		case c == '(':
			head = parenHead
			j++
		case c == ')':
			head = notHead
			j++
		case c == '|':
			if k := bytes.IndexByte(body[j+1:], '|'); k >= 0 {
				j += k + 2
			} else {
				j = len(body)
			}
		case isTemplatePathStart(c):
			k := j
			for k < len(body) && isTemplatePathByte(body[k]) {
				k++
			}
			emitMustacheToken(body, j, k, head, emit)
			if string(body[j:k]) == "else" {
				head = mustacheHead
			} else {
				head = notHead
			}
			j = k
		default:
			j++
		}
	}
	return len(body)
}

// headMode says whether a mustache token is an invocation head, and of what.
type headMode int

const (
	notHead headMode = iota
	mustacheHead
	parenHead
)

func emitMustacheToken(body []byte, start, end int, head headMode, emit func(off int, path []byte, kind string)) {
	tok := body[start:end]
	next := end
	for next < len(body) && (body[next] == ' ' || body[next] == '\t' || body[next] == '\n' || body[next] == '\r') {
		next++
	}
	if next < len(body) && body[next] == '=' {
		return // hash key
	}
	if tok[0] >= '0' && tok[0] <= '9' {
		return
	}
	dotted := bytes.IndexByte(tok, '.') >= 0
	hasArgs := next < len(body) && !bytes.HasPrefix(body[next:], []byte("}}")) && body[next] != ')' && body[next] != '~'
	kind := symbols.RefKindUse
	switch {
	case head == parenHead:
		kind = symbols.RefKindCall
	case head == mustacheHead && (!dotted || hasArgs):
		kind = symbols.RefKindCall
	}
	emit(start, tok, kind)
}

// templatePathRef returns the name a template path refers to, and false when
// it names nothing in JS scope: an @arg, `this` or `this.args.…`, a keyword,
// or a path rooted at a block param.
func templatePathRef(path []byte, call bool, params map[string]bool) (string, bool) {
	segs := strings.Split(string(path), ".")
	if segs[0] == "" || segs[0][0] == '@' {
		return "", false
	}
	if segs[0] == "this" {
		segs = segs[1:]
		if len(segs) == 0 || segs[0] == "args" {
			return "", false
		}
	} else if params[segs[0]] || glimmerKeywords[segs[0]] {
		return "", false
	}
	name := segs[0]
	if call {
		name = segs[len(segs)-1]
	}
	return name, name != ""
}

func isTemplatePathStart(c byte) bool {
	return c == '@' || c == '_' || c == '$' || c == ':' || c >= 0x80 ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func isTemplatePathByte(c byte) bool {
	return isTemplatePathStart(c) || c == '.' || c == '-'
}
