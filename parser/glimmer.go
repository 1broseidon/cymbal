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

// glimmerSource returns src with its <template> blocks blanked, and those
// blocks, when filePath is a .gts or .gjs file; otherwise src unchanged and
// no blocks.
func glimmerSource(src []byte, filePath string) ([]byte, []glimmerBlock) {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".gts", ".gjs":
		blocks := findGlimmerBlocks(src)
		return blankGlimmerBlocks(src, blocks), blocks
	}
	return src, nil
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
// Regex literals are not recognised, so one containing "<template>" would be
// misread, which is rare enough not to warrant a full JS lexer.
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
	return strings.IndexByte("=(,:?>[&|", last) >= 0
}

// glimmerBlockEnd returns the offset just past the </template> that closes the
// block opened at start, counting nested HTML <template> elements. If the
// block never closes it returns len(src) and false.
func glimmerBlockEnd(src []byte, start int) (int, bool) {
	depth := 0
	for i := start; i < len(src); {
		rest := src[i:]
		switch {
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
