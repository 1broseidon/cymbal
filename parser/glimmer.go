package parser

import (
	"bytes"
	"path/filepath"
	"strings"
)

// Ember's .gts and .gjs files are TypeScript and JavaScript with embedded
// Glimmer <template> blocks, which the TS/JS grammars cannot parse. Before
// parsing, each block is overwritten in place so the rest of the file parses
// as plain TS/JS. Every byte keeps its offset and every newline stays put, so
// symbol lines, columns and byte ranges still point into the original file.

var (
	glimmerOpen  = []byte("<template>")
	glimmerClose = []byte("</template>")
)

// glimmerBlock is one top-level <template>…</template> in a Glimmer file:
// src[start:end] is the whole block, tags included. expr is set when the block
// sits in expression position and was closed.
type glimmerBlock struct {
	start, end int
	expr       bool
}

// isGlimmerFile reports whether filePath is an Ember .gts or .gjs file, the
// only files whose <template> blocks are blanked and scanned for refs.
func isGlimmerFile(filePath string) bool {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".gts", ".gjs":
		return true
	}
	return false
}

// blankGlimmerTemplates blanks every <template> block in src; see
// blankGlimmerBlocks.
func blankGlimmerTemplates(src []byte) []byte {
	return blankGlimmerBlocks(src, findGlimmerBlocks(src))
}

// blankGlimmerBlocks overwrites each top-level <template>…</template>
// block with spaces, keeping newlines. A block in expression position
// (`const Foo = <template>…`, `export default <template>…`) is a template-only
// component and becomes an arrow function returning a template literal, of the
// same length, so the expression still parses and `const Foo` is indexed as a
// function the way other arrow-bound consts are. A block in statement or
// class-member position becomes whitespace.
//
// Any other "<template>" opens a block: code without semicolons leaves no
// reliable token to tell a block from a comparison like `a <template> b`,
// and in a Glimmer file the block is what it means. Strings, template
// literals and comments are skipped so markup inside them is left alone.
// A `/` where an operand is expected starts a regex literal, which is skipped
// the same way.
func blankGlimmerBlocks(src []byte, blocks []glimmerBlock) []byte {
	if len(blocks) == 0 {
		return src
	}
	out := append([]byte(nil), src...)
	for _, b := range blocks {
		for j := b.start; j < b.end; j++ {
			if out[j] != '\n' && out[j] != '\r' {
				out[j] = ' '
			}
		}
		if b.expr {
			copy(out[b.start:], "()=>`")
			out[b.end-1] = '`'
		}
	}
	return out
}

// findGlimmerBlocks returns the top-level <template> blocks in src, skipping
// any "<template>" inside strings, template literals and comments.
func findGlimmerBlocks(src []byte) []glimmerBlock {
	if !bytes.Contains(src, glimmerOpen) {
		return nil
	}
	var blocks []glimmerBlock
	last := byte(0) // last significant byte; 0 is start of file
	lastWord := ""  // when last is 'w', the identifier or keyword it ended
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			i = skipLineComment(src, i)
			continue
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			i = skipBlockComment(src, i)
			continue
		case c == '/' && regexCanStart(last, lastWord):
			i = skipRegex(src, i)
			last, lastWord = ')', ""
			continue
		case c == '\'' || c == '"' || c == '`':
			i = skipQuoted(src, i)
			last, lastWord = c, ""
			continue
		case c == '<' && bytes.HasPrefix(src[i:], glimmerOpen):
			end, closed := glimmerBlockEnd(src, i)
			expr := closed && templateIsExpression(last, lastWord)
			blocks = append(blocks, glimmerBlock{start: i, end: end, expr: expr})
			if expr {
				last, lastWord = '`', ""
			} else {
				last, lastWord = ';', ""
			}
			i = end
			continue
		case isIdentByte(c):
			j := i
			for j < len(src) && isIdentByte(src[j]) {
				j++
			}
			last, lastWord = 'w', string(src[i:j])
			i = j
			continue
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
		case c == '>' && last == '=' && src[i-1] == '=':
			// arrowToken keeps `=>` apart from the `>` closing a type argument
			// list, which can end a semicolon-less field before a class member.
			last, lastWord = arrowToken, ""
		default:
			last, lastWord = c, ""
		}
		i++
	}
	return blocks
}

// templateIsExpression reports whether a block after the given token is a
// value, as opposed to a statement or class member. Only tokens that must be
// followed by an expression count: ASI means a field, import or call ending
// a line without a semicolon is followed by a new statement.
func templateIsExpression(last byte, lastWord string) bool {
	if last == 'w' {
		switch lastWord {
		case "return", "default", "yield":
			return true
		}
		return false
	}
	return last == arrowToken || strings.IndexByte("=(,:?[&|", last) >= 0
}

// arrowToken stands for `=>` as the last significant token.
const arrowToken = 'A'

// regexCanStart reports whether a `/` after the given token begins a regex
// literal rather than a division: only where an operand is expected.
func regexCanStart(last byte, lastWord string) bool {
	if last == 'w' {
		switch lastWord {
		case "return", "typeof", "instanceof", "in", "of", "new", "delete", "void",
			"throw", "case", "do", "else", "yield", "await":
			return true
		}
		return false
	}
	return last == 0 || last == arrowToken || strings.IndexByte("(,=:[!&|?{};+-*%<>~^", last) >= 0
}

// skipRegex returns the offset just past the regex literal and flags that
// start at i. A `/` inside a character class does not end it, and a newline
// does, since a regex literal cannot span lines.
func skipRegex(src []byte, i int) int {
	inClass := false
	for i++; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '\n':
			return i
		case '/':
			if !inClass {
				for i++; i < len(src) && isIdentByte(src[i]); i++ {
				}
				return i
			}
		}
	}
	return len(src)
}

// glimmerBlockEnd returns the offset just past the </template> that closes the
// block opened at start, counting nested HTML <template> elements. Tags inside
// Handlebars and HTML comments or mustache strings are not counted. If the
// block never closes it returns len(src) and false.
func glimmerBlockEnd(src []byte, start int) (int, bool) {
	depth := 0
	for i := start; i < len(src); {
		rest := src[i:]
		switch {
		case bytes.HasPrefix(rest, []byte("{{!--")):
			i = skipPast(src, i+5, "--}}")
		case bytes.HasPrefix(rest, []byte("{{!")):
			i = skipPast(src, i+3, "}}")
		case bytes.HasPrefix(rest, []byte("<!--")):
			i = skipPast(src, i+4, "-->")
		case bytes.HasPrefix(rest, []byte("{{")):
			i = skipMustache(src, i+2)
		case bytes.HasPrefix(rest, glimmerClose):
			depth--
			i += len(glimmerClose)
			if depth == 0 {
				return i, true
			}
		case bytes.HasPrefix(rest, []byte("<template")) && len(rest) > len("<template") && isTagNameEnd(rest[len("<template")]):
			depth++
			i += len("<template")
		default:
			i++
		}
	}
	return len(src), false
}

// skipPast returns the offset just past the first end at or after i, or
// len(src) if there is none.
func skipPast(src []byte, i int, end string) int {
	if j := bytes.Index(src[i:], []byte(end)); j >= 0 {
		return i + j + len(end)
	}
	return len(src)
}

// skipMustache returns the offset just past the "}}" closing a mustache whose
// body starts at i, skipping string literals so a "}}" inside one does not end
// it.
func skipMustache(src []byte, i int) int {
	for i < len(src) {
		switch c := src[i]; {
		case c == '"' || c == '\'':
			i = skipQuoted(src, i)
		case c == '}' && i+1 < len(src) && src[i+1] == '}':
			return i + 2
		default:
			i++
		}
	}
	return len(src)
}

func isTagNameEnd(c byte) bool {
	return c == '>' || c == '/' || c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func skipLineComment(src []byte, i int) int {
	for i < len(src) && src[i] != '\n' {
		i++
	}
	return i
}

func skipBlockComment(src []byte, i int) int {
	if end := bytes.Index(src[i+2:], []byte("*/")); end >= 0 {
		return i + 2 + end + 2
	}
	return len(src)
}

// skipQuoted returns the offset just past the string or template literal that
// starts at i. Template literals with nested backticks inside ${…} end early,
// which only risks missing a <template> later on that line.
func skipQuoted(src []byte, i int) int {
	q := src[i]
	for i++; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case q:
			return i + 1
		case '\n':
			if q != '`' {
				return i
			}
		}
	}
	return len(src)
}
