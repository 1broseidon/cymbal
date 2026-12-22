package parser

import (
	"bytes"
	"strings"
	"testing"

	"github.com/1broseidon/cymbal/lang"
	"github.com/1broseidon/cymbal/symbols"
)

func TestBlankGlimmerTemplatesPreservesLayout(t *testing.T) {
	src := []byte("import Component from '@glimmer/component';\n" +
		"export default class Greeting extends Component {\n" +
		"  <template>\n" +
		"    <h1>Hello {{@name}}</h1>\n" +
		"  </template>\n" +
		"}\n")
	got := blankGlimmerTemplates(src)
	if len(got) != len(src) {
		t.Fatalf("length changed: got %d, want %d", len(got), len(src))
	}
	if bytes.Count(got, []byte("\n")) != bytes.Count(src, []byte("\n")) {
		t.Fatalf("newline count changed:\n%s", got)
	}
	for i := range src {
		if src[i] == '\n' && got[i] != '\n' {
			t.Fatalf("newline at byte %d moved", i)
		}
	}
	if bytes.Contains(got, []byte("template")) || bytes.Contains(got, []byte("{{")) {
		t.Fatalf("template content survived:\n%s", got)
	}
	if !bytes.HasPrefix(got, []byte("import Component from '@glimmer/component';\nexport default class Greeting extends Component {\n")) {
		t.Fatalf("code outside the template changed:\n%s", got)
	}
}

func sp(n int) string { return strings.Repeat(" ", n) }

// lit is what a template of n bytes in expression position becomes.
func lit(n int) string { return "()=>`" + sp(n-6) + "`" }

func TestBlankGlimmerTemplatesCases(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "no template is returned unchanged",
			src:  "export const a = 1;\n",
			want: "export const a = 1;\n",
		},
		{
			name: "class member becomes whitespace",
			src:  "class A {\n  <template>hi</template>\n}\n",
			want: "class A {\n" + sp(25) + "\n}\n",
		},
		{
			name: "expression position becomes a template literal",
			src:  "const Foo = <template>hi</template>;\n",
			want: "const Foo = " + lit(23) + ";\n",
		},
		{
			name: "export default template-only component",
			src:  "export default <template>\n  hi\n</template>\n",
			want: "export default ()=>`" + sp(5) + "\n" + sp(4) + "\n" + sp(10) + "`\n",
		},
		{
			name: "bare top-level template",
			src:  "<template>hi</template>\n",
			want: sp(23) + "\n",
		},
		{
			name: "after return and arrow",
			src:  "const f = () => <template>a</template>;\nfunction g() { return <template>b</template>; }\n",
			want: "const f = () => " + lit(22) + ";\nfunction g() { return " + lit(22) + "; }\n",
		},
		{
			name: "nested html template element stays inside",
			src:  "class A {\n<template><template>x</template></template>\n}\n",
			want: "class A {\n" + sp(43) + "\n}\n",
		},
		{
			name: "after a semicolon-less class field",
			src:  "class A {\n  @service logout!: LogoutService\n\n  <template>x</template>\n}\n",
			want: "class A {\n  @service logout!: LogoutService\n\n" + sp(24) + "\n}\n",
		},
		{
			name: "after a semicolon-less field initialiser",
			src:  "class A {\n  items = []\n  n = foo()\n  <template>x</template>\n}\n",
			want: "class A {\n  items = []\n  n = foo()\n" + sp(24) + "\n}\n",
		},
		{
			name: "after a semicolon-less import",
			src:  "import X from 'y'\n<template><X /></template>\n",
			want: "import X from 'y'\n" + sp(26) + "\n",
		},
		{
			name: "inside an object literal and call arguments",
			src:  "const m = { a: <template>a</template> }\nrender(<template>b</template>)\n",
			want: "const m = { a: " + lit(22) + " }\nrender(" + lit(22) + ")\n",
		},
		{
			name: "template text in strings and comments is ignored",
			src:  "const s = '<template>';\n// <template>\n/* <template> */\nconst t = `<template>`;\n",
			want: "const s = '<template>';\n// <template>\n/* <template> */\nconst t = `<template>`;\n",
		},
		{
			name: "comparison is not a template",
			src:  "if (a <template) {}\n",
			want: "if (a <template) {}\n",
		},
		{
			name: "template tag in a handlebars comment does not nest",
			src:  "class A {\n  <template>{{!-- a <template> --}}{{! <template> }}</template>\n}\nfunction f() {}\n",
			want: "class A {\n" + sp(len("  <template>{{!-- a <template> --}}{{! <template> }}</template>")) + "\n}\nfunction f() {}\n",
		},
		{
			name: "template tags in an html comment and a mustache string are ignored",
			src:  "class A {\n  <template><!-- <template> -->{{t \"</template>\"}}</template>\n}\nfunction f() {}\n",
			want: "class A {\n" + sp(len("  <template><!-- <template> -->{{t \"</template>\"}}</template>")) + "\n}\nfunction f() {}\n",
		},
		{
			name: "regex containing a comment opener",
			src:  "const r = /\\/*$/\nclass A {\n  <template>x</template>\n}\n",
			want: "const r = /\\/*$/\nclass A {\n" + sp(24) + "\n}\n",
		},
		{
			name: "regex containing a backtick or a slash in a class",
			src:  "s.replace(/`/g, '').split(/[/]/)\nclass A {\n  <template>x</template>\n}\n",
			want: "s.replace(/`/g, '').split(/[/]/)\nclass A {\n" + sp(24) + "\n}\n",
		},
		{
			name: "division is not a regex",
			src:  "const x = a / 2 /* <template> */\nconst y = f() / g\n<template>x</template>\n",
			want: "const x = a / 2 /* <template> */\nconst y = f() / g\n" + sp(22) + "\n",
		},
		{
			name: "after a semicolon-less field with a generic type",
			src:  "class A {\n  items: Array<Item>\n  <template>x</template>\n}\n",
			want: "class A {\n  items: Array<Item>\n" + sp(24) + "\n}\n",
		},
		{
			name: "unterminated template blanks to end of file",
			src:  "class A {\n  <template>\n  oops\n",
			want: "class A {\n" + sp(12) + "\n" + sp(6) + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(blankGlimmerTemplates([]byte(tt.src)))
			if got != tt.want {
				t.Errorf("got\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

const gtsComponent = `import Component from '@glimmer/component';
import { service } from '@ember/service';
import { action } from '@ember/object';
import FormatDate from '../helpers/format-date';
import type BookService from '../services/book';

interface Signature {
  Args: { title: string };
}

export class BookCard extends Component<Signature> {
  @service declare book: BookService;

  get subtitle(): string {
    return this.book.describe(this.args.title);
  }

  @action
  open(): void {
    this.book.open(this.args.title);
  }

  <template>
    <div class="card" {{on "click" this.open}}>
      <h2>{{@title}}</h2>
      <small>{{FormatDate this.subtitle}}</small>
    </div>
  </template>
}

export const Badge = <template><span>{{@label}}</span></template>;

export function shout(text: string): string {
  return text.toUpperCase();
}
`

func TestFeatureGTSComponent(t *testing.T) {
	result, err := ParseSource([]byte(gtsComponent), "app/components/book-card.gts", "typescript", lang.Default.TreeSitter("typescript"))
	if err != nil {
		t.Fatal(err)
	}

	card := findSymbolKind(result.Symbols, "BookCard", "class")
	if card == nil {
		debugParseResult(t, result)
		t.Fatal("expected BookCard class")
	}
	if card.StartLine != 11 || card.EndLine != 29 {
		t.Errorf("BookCard lines = %d-%d, want 11-29", card.StartLine, card.EndLine)
	}

	for _, name := range []string{"subtitle", "open", "shout", "Signature"} {
		if findSymbol(result.Symbols, name) == nil {
			debugParseResult(t, result)
			t.Errorf("expected symbol %s", name)
		}
	}
	if open := findSymbol(result.Symbols, "open"); open != nil && open.StartLine != 19 {
		t.Errorf("open starts on line %d, want 19", open.StartLine)
	}
	if shout := findSymbol(result.Symbols, "shout"); shout != nil && shout.StartLine != 33 {
		t.Errorf("shout starts on line %d, want 33", shout.StartLine)
	}
	if badge := findSymbol(result.Symbols, "Badge"); badge == nil || badge.StartLine != 31 {
		debugParseResult(t, result)
		t.Error("expected Badge, a template-only component bound to a const")
	}

	for _, imp := range []string{"@glimmer/component", "@ember/service", "../helpers/format-date", "../services/book"} {
		if findImport(result.Imports, imp) == nil {
			t.Errorf("expected import %s", imp)
		}
	}

	if findRef(result.Refs, "describe") == nil {
		debugParseResult(t, result)
		t.Error("expected a ref to describe from the class body")
	}

	for _, s := range result.Symbols {
		if strings.Contains(s.Name, "template") {
			t.Errorf("template markup leaked into a symbol: %+v", s)
		}
	}
}

func TestFeatureGJSComponent(t *testing.T) {
	src := []byte(`import Component from '@glimmer/component';

export default class Counter extends Component {
  increment() {
    this.count += 1;
  }

  <template>
    <button {{on "click" this.increment}}>{{this.count}}</button>
  </template>
}
`)
	result, err := ParseSource(src, "counter.gjs", "javascript", lang.Default.TreeSitter("javascript"))
	if err != nil {
		t.Fatal(err)
	}
	if findSymbolKind(result.Symbols, "Counter", "class") == nil {
		debugParseResult(t, result)
		t.Fatal("expected Counter class")
	}
	if findSymbol(result.Symbols, "increment") == nil {
		debugParseResult(t, result)
		t.Fatal("expected increment method")
	}
}

func TestIsGlimmerFile(t *testing.T) {
	for p, want := range map[string]bool{
		"x.gts": true, "x.gjs": true, "dir/X.GTS": true,
		"x.ts": false, "x.js": false, "x.gts.bak": false, "gts": false,
	} {
		if got := isGlimmerFile(p); got != want {
			t.Errorf("isGlimmerFile(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestTemplateBlankingOnlyAppliesToGlimmerFiles(t *testing.T) {
	src := []byte("export class A {\n  <template>x</template>\n}\n")
	for path, wantA := range map[string]bool{"a.ts": false, "a.gts": true, "a.gjs": true} {
		langName := "typescript"
		if strings.HasSuffix(path, "js") {
			langName = "javascript"
		}
		r, err := ParseSource(src, path, langName, lang.Default.TreeSitter(langName))
		if err != nil {
			t.Fatal(err)
		}
		if got := findSymbol(r.Symbols, "A") != nil; got != wantA {
			t.Errorf("%s: class A indexed = %v, want %v", path, got, wantA)
		}
	}
}

func TestGTSTemplateEditChangesClassBodyHash(t *testing.T) {
	parse := func(markup string) string {
		src := []byte("export class A extends Component {\n  <template>" + markup + "</template>\n}\n")
		r, err := ParseSource(src, "a.gts", "typescript", lang.Default.TreeSitter("typescript"))
		if err != nil {
			t.Fatal(err)
		}
		a := findSymbolKind(r.Symbols, "A", "class")
		if a == nil {
			t.Fatal("expected class A")
		}
		return a.BodyHash
	}
	if parse("<p>one</p>") == parse("<p>two</p>") {
		t.Error("editing the template left the class body hash unchanged")
	}
}

const gtsTemplateRefs = `import Component from '@glimmer/component';
import { on } from '@ember/modifier';
import { fn } from '@ember/helper';
import Badge from './badge';
import Card from './card';
import formatDate from '../helpers/format-date';

export class List extends Component {
  get rows() { return []; }
  open(row) {}

  <template>
    {{!-- <Hidden /> {{hidden}} --}}
    <!-- <AlsoHidden /> -->
    {{#if @show}}
      <Card @title={{formatDate @date format="short"}} as |card|>
        <card.Body />
        <Badge @onClick={{fn this.open @row}} />
      </Card>
    {{else if (isEmpty this.rows)}}
      {{#each this.rows as |row index|}}
        <li {{on "click" (fn this.open row)}}>{{row.name}} {{index}}</li>
      {{/each}}
    {{/if}}
    <this.Panel />
    <:footer>{{yield}}</:footer>
    {{{rawHtml}}}
  </template>
}
`

func TestFeatureGTSTemplateRefs(t *testing.T) {
	result, err := ParseSource([]byte(gtsTemplateRefs), "app/components/list.gts", "typescript", lang.Default.TreeSitter("typescript"))
	if err != nil {
		t.Fatal(err)
	}
	type key struct {
		name string
		line int
		kind string
	}
	got := map[key]int{}
	for _, r := range result.Refs {
		if r.Line >= 12 {
			got[key{r.Name, r.Line, r.Kind}]++
		}
	}
	want := map[key]int{
		{"Card", 16, symbols.RefKindCall}:       1,
		{"formatDate", 16, symbols.RefKindCall}: 1,
		{"Badge", 18, symbols.RefKindCall}:      1,
		{"fn", 18, symbols.RefKindCall}:         1,
		{"open", 18, symbols.RefKindUse}:        1,
		{"isEmpty", 20, symbols.RefKindCall}:    1,
		{"rows", 20, symbols.RefKindUse}:        1,
		{"rows", 21, symbols.RefKindUse}:        1,
		{"on", 22, symbols.RefKindCall}:         1,
		{"fn", 22, symbols.RefKindCall}:         1,
		{"open", 22, symbols.RefKindUse}:        1,
		{"Panel", 25, symbols.RefKindCall}:      1,
		{"rawHtml", 27, symbols.RefKindCall}:    1,
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("ref %+v: got %d, want %d", k, got[k], n)
		}
	}
	for k, n := range got {
		if want[k] == 0 {
			t.Errorf("unexpected ref %+v (x%d)", k, n)
		}
	}
}

func TestGTSTemplateRefsInExpressionPosition(t *testing.T) {
	src := []byte(`import Badge from './badge';
export const Wrapper = <template><Badge @label={{@label}} /></template>;
test('it renders', async () => {
  await render(<template>
    <Badge />
  </template>);
});
`)
	result, err := ParseSource(src, "tests/badge-test.gts", "typescript", lang.Default.TreeSitter("typescript"))
	if err != nil {
		t.Fatal(err)
	}
	lines := []int{}
	for _, r := range result.Refs {
		if r.Name == "Badge" && r.Kind == symbols.RefKindCall {
			lines = append(lines, r.Line)
		}
	}
	if len(lines) != 2 || lines[0] != 2 || lines[1] != 5 {
		t.Errorf("Badge call refs on lines %v, want [2 5]", lines)
	}
}

func TestGTSTemplateDottedPathKinds(t *testing.T) {
	src := []byte(`import { Kind } from './kind';
import * as h from './helpers';
<template>
  <Button @kind={{Kind.Primary}} @label={{h.label @x}} @y={{h.version}} @z={{(h.wrap)}} @a={{this.args.foo}} />
  <h.Panel />
</template>
`)
	result, err := ParseSource(src, "x.gts", "typescript", lang.Default.TreeSitter("typescript"))
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string][]string{}
	for _, r := range result.Refs {
		kinds[r.Name] = append(kinds[r.Name], r.Kind)
	}
	if got := kinds["Kind"]; len(got) != 1 || got[0] != symbols.RefKindUse {
		t.Errorf("Kind.Primary refs = %v, want [use]", got)
	}
	if got := kinds["h"]; len(got) != 1 || got[0] != symbols.RefKindUse {
		t.Errorf("h refs = %v, want [use] from h.version", got)
	}
	for _, name := range []string{"label", "wrap", "Panel"} {
		if got := kinds[name]; len(got) != 1 || got[0] != symbols.RefKindCall {
			t.Errorf("%s refs = %v, want [call]", name, got)
		}
	}
	if got := kinds["args"]; len(got) != 0 {
		t.Errorf("this.args.foo produced refs %v, want none", got)
	}
	if got := kinds["foo"]; len(got) != 0 {
		t.Errorf("this.args.foo produced refs to foo %v, want none", got)
	}
}

func TestTemplateRefsOnlyForGlimmerFiles(t *testing.T) {
	src := []byte("const s = `<template><Badge /></template>`;\n")
	result, err := ParseSource(src, "x.ts", "typescript", lang.Default.TreeSitter("typescript"))
	if err != nil {
		t.Fatal(err)
	}
	if findRef(result.Refs, "Badge") != nil {
		t.Error("a .ts file must not get template refs")
	}
}
