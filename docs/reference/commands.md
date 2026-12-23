# Commands

All commands support `--json` for structured output. Each repo gets its own database in the OS cache directory, auto-resolved from your working directory (`~/.cache/cymbal/repos/<hash>/index.db` on Linux, `~/Library/Caches/cymbal/repos/<hash>/index.db` on macOS, `%LOCALAPPDATA%\cymbal\repos\<hash>\index.db` on Windows).

Path/language heuristics recognize some special filenames such as `Dockerfile`, `Makefile`, `Jenkinsfile`, and `CMakeLists.txt` even though they are not parseable/indexable languages.

## Global Flags

| Flag | Description |
|------|-------------|
| `-d, --db <path>` | Override path to cymbal database (default: auto-resolved per repo) |
| `--json` | Output as JSON instead of frontmatter+content |

Passive update notices are suppressed automatically for `--json` output. Set `CYMBAL_NO_UPDATE_NOTIFIER=1` to disable passive update notices entirely.

Query commands refresh the index before reading it and exit nonzero if that refresh fails. For a name the index knows, `impact`, `trace`, `refs`, `impls` and `investigate` exit 0 even when the answer is empty, with their usual output and a zero count, such as `total_callers: 0` or an empty `results` list in JSON. A name the index has never seen exits nonzero with `symbol not found: <name>`, as in `show` and `context`. A name that is only referenced, like a call to an external `Println` or an interface such as `io.Reader` named in an `implements` clause or an embedding, is known to `impact`, `trace`, `refs` and `impls`; `investigate` needs a definition. Those four match bare names, so ask for `Reader`, not `io.Reader`. In a batch, all five print the names that resolved and exit nonzero for the rest (`impls --json` and `investigate --json` still list a missing name, with its error), and `outline` keeps the files that worked when another fails, so batch consumers should check the exit status as well as the payload. An empty outline is not an error, and `search` exits nonzero when it has no matches.

Symbol objects in JSON output (`search`, `show`, `outline`, `context`, `investigate`, `structure`) include `body_hash`: the first 16 hex characters of the SHA-256 of the symbol's source lines, `start_line` to `end_line`, with line endings and trailing whitespace removed. It changes when those lines change, and not when the symbol only moves or other code in the file changes, so a script can store `file:Name` with its `body_hash` and later check whether that symbol changed. Symbols with identical source share a hash. An index built by an earlier release reparses every file once on its next refresh to fill it in.

---

## Graph Output

Add `--graph` to `trace`, `impact`, `importers`, or `impls` when you want a
high-level relationship map rather than call-site detail.

- Default format is Mermaid on a TTY and JSON when piped.
- Use `--graph-format mermaid|dot|json` to force a specific format.
- Use `--graph-limit <n>` to cap dense graphs by degree.
- `impact --graph` defaults to depth `1` unless you explicitly pass `--depth`.
- `--include-unresolved` is useful on symbol graphs when external relationships matter.

Stay with the normal text or JSON output when you need exact source lines,
call sites, or detail you will edit against.

---

## `cymbal index`

Index a directory for symbol discovery.

```sh
cymbal index [path] [flags]
```

| Flag | Description |
|------|-------------|
| `--exclude <glob>` | Exclude files whose path matches this glob during indexing (repeatable) |
| `-f, --force` | Force re-index all files |
| `--include-generated` | Index generated files that cymbal skips by default |
| `--include-large-files` | Index large source files that cymbal skips by default |
| `-w, --workers <n>` | Number of parallel workers (0 = NumCPU) |

```sh
# Index current directory
cymbal index .

# Force re-index with 8 workers
cymbal index . --force --workers 8

# Skip an additional generated subtree
cymbal index . --exclude 'src/generated/**'
```

#### `.cymbalignore`

Place an optional `.cymbalignore` file at the repository root to share exclude patterns across git worktrees, clones, and CI runs (CLI `--exclude` flags are stored only in that checkout's local SQLite database).

- One pattern per line, using the same glob and substring matching semantics as `--exclude`.
- Blank lines and lines starting with `#` are ignored; leading/trailing whitespace and CRLF line endings are trimmed.
- Merged with any `--exclude` flags passed to `cymbal index` or stored in the database.
- Read live on every `cymbal index` and query refresh (not copied into SQLite metadata), so adding or removing a pattern takes effect on the next refresh.

```text
# Vendored third-party submodules
third_party/plannotator/**
prototypes/
```

---

## `cymbal version`

Print build/version information and cached release status.

```sh
cymbal version [--json]
```

- Human output includes the current build information and, when available, a suggested update command.
- `--json` adds a structured `update` object with `checked_at`, `cache_stale`, `available`, `latest_version`, `install_type`, `command`, `release_url`, and `source`.
- `cymbal --version` stays terse and only prints the installed version.

---

## `cymbal ls`

Show file tree, repo list, or repo statistics.

```sh
cymbal ls [path|pattern] [flags]
```

| Flag | Description |
|------|-------------|
| `-D, --depth <n>` | Max tree depth (0 = unlimited) |
| `--repos` | List all indexed repositories |
| `--stats` | Show repo overview (languages, file/symbol counts) |
| `--names` | Flat sorted list of indexed file paths (one per line) |
| `--lang <language>` | With `--names`: only files of this language |
| `--null` | With `--names`: NUL-terminate entries (for `xargs -0`) |

```sh
# File tree
cymbal ls

# Top-level only
cymbal ls --depth 1

# Repo stats
cymbal ls --stats

# All indexed repos
cymbal ls --repos

# Indexed file inventory (skip rules applied under default index options)
cymbal ls --names

# Narrow by pattern (same semantics as --path/--exclude) or language
cymbal ls --names 'parser/**'
cymbal ls --names --lang typescript

# Feed batch commands (NUL-safe)
cymbal ls --names --null 'cmd/**' | xargs -0 -n1 cymbal outline
```

---

## `cymbal structure`

Show the structural shape of the indexed codebase. All data is derived from the
existing index. Reports entry points, most referenced symbols, most imported
files, and largest packages. Designed to answer "I've never seen this repo —
where do I start?"

```sh
cymbal structure [flags]
```

| Flag | Description |
|------|-------------|
| `-n, --limit <n>` | Max items per section (default: 10) |

```sh
cymbal structure
cymbal structure --limit 5
cymbal structure --json
```

---

## `cymbal outline`

Show symbols defined in a file.

```sh
cymbal outline <file> [file2 ...] [flags]
```

| Flag | Description |
|------|-------------|
| `-s, --signatures` | Show full parameter signatures |

```sh
cymbal outline internal/auth/handler.go
cymbal outline internal/auth/handler.go --signatures
cymbal outline internal/auth/handler.go internal/auth/service.go --names
```

---

## `cymbal search`

Search symbols by name, or use `--text` for full-text grep. Results are ranked: exact match > prefix > fuzzy.

```sh
cymbal search <query> [path ...] [flags]
```

Trailing path operands are accepted as `--path` filters, which matches common
`rg` usage: `cymbal search --text <pattern> cmd internal/foo.go`.
In symbol mode, multiple query arguments are searched independently:
`cymbal search Foo Bar Baz`.

Text mode accepts a line-oriented Go regular expression, for example `Alpha|Beta` or `(?i)todo`. It searches the indexed file inventory using the same matching rules with or without ripgrep. Generated, large, and explicitly excluded files remain absent unless enabled when indexing. `.gitignore` does not independently change text-search eligibility: an indexed file is eligible even if Git ignores it. Results are ordered by relative path and line, and language/path filters apply before the result limit. Invalid regex patterns and file-read failures produce nonzero exits.

| Flag | Description |
|------|-------------|
| `-t, --text` | Full-text grep across file contents |
| `-e, --exact` | Exact name match only |
| `-k, --kind <type>` | Filter by symbol kind (function, class, method, etc.) |
| `-l, --lang <name>` | Filter by language (go, python, typescript, etc.) |
| `-n, --limit <n>` | Max results (default: 20) |
| `--path <glob>` | Include only results whose path matches this glob or path fragment (repeatable) |
| `--exclude <glob>` | Exclude results whose path matches this glob or path fragment (repeatable) |
| `--stdin` | Read additional symbol queries from stdin |

```sh
# Symbol search
cymbal search handleAuth

# Batch symbol search
cymbal search PatchMulti MultiEdit EditTool PatchTool

# Full-text grep
cymbal search "TODO" --text

# Full-text grep scoped to files/directories, rg-style
cymbal search --text 'os\.WriteFile\(' tools/file.go tools/patch.go

# Only Go functions
cymbal search parse --kind function --lang go
```

---

## `cymbal show`

Read source code by symbol name or file path.

```sh
cymbal show <symbol|file[:L1-L2|:Symbol]> [flags]
```

| Flag | Description |
|------|-------------|
| `-C, --context <n>` | Lines of context around the target |

`file.go:SymbolName` looks up a symbol with a file hint: results are narrowed to files whose path ends with (or contains) the hint, falling back to global results if nothing matches. Otherwise, an argument containing `/` or ending with a known extension is treated as a file path; anything else is a symbol name.

```sh
# Show a symbol's source
cymbal show handleAuth

# Narrow a common name by file hint
cymbal show store.go:SearchSymbols

# Show a file
cymbal show internal/auth/handler.go

# Show specific lines
cymbal show internal/auth/handler.go:80-120

# Show with surrounding context
cymbal show handleAuth -C 5
```

---

## `cymbal context`

Show bundled context for a symbol: source code, callers, and imports of the
defining file (plus referenced types in `--json` output). The single best
command for "I'm about to edit this symbol".

```sh
cymbal context <symbol> [flags]
```

| Flag | Description |
|------|-------------|
| `-n, --callers <n>` | Max callers to show (default: 20) |

```sh
cymbal context OpenStore
cymbal context ParseFile --callers 10
```

---

## `cymbal diff`

Show the git diff for a symbol's line range. Resolves the symbol to a file and
line range, then runs `git diff` filtered to only hunks that overlap the
symbol's definition.

```sh
cymbal diff <symbol> [base] [flags]
```

| Flag | Description |
|------|-------------|
| `--stat` | Show diffstat for the whole defining file (not symbol-filtered) |

```sh
# diff vs HEAD
cymbal diff ParseFile

# diff vs main branch
cymbal diff ParseFile main

# diff vs specific commit
cymbal diff ParseFile abc123

# show diffstat only
cymbal diff --stat ParseFile
```

---

## `cymbal importers`

Find files that import a given file or package.

```sh
cymbal importers <file|package> [flags]
```

| Flag | Description |
|------|-------------|
| `-D, --depth <n>` | Import chain depth (max 3, default: 1) |
| `-n, --limit <n>` | Max results (default: 50) |
| `--graph` | Render target's fan-in as a visual graph |
| `--graph-format <fmt>` | `mermaid`, `dot`, or `json` (implies `--graph`) |
| `--graph-limit <n>` | Cap the graph size by degree (0 for no cap) |

```sh
cymbal importers internal/auth
cymbal importers internal/auth --graph
```

---

## `cymbal impls`

Find types that implement an interface, or elements an explicit type implements.

```sh
cymbal impls <symbol> [flags]
```

| Flag | Description |
|------|-------------|
| `-n, --limit <n>` | Max results (default: 50) |
| `--of <type>` | Inverse: find interfaces that the given `<type>` implements |
| `--unresolved` | Only show external / unresolved targets |
| `--graph` | Render inheritance as a visual graph |
| `--graph-format <fmt>` | `mermaid`, `dot`, or `json` (implies `--graph`) |
| `--include-unresolved`| Graph unresolved external nodes as dashed `ext:` boxes |
| `--graph-limit <n>` | Cap the graph size by degree (0 for no cap) |

```sh
cymbal impls Reader
cymbal impls --of MyStruct --graph --include-unresolved
```

---

## `cymbal refs`

Find references to a symbol across indexed files.

```sh
cymbal refs <symbol> [flags]
```

| Flag | Description |
|------|-------------|
| `-n, --limit <n>` | Max results (default: 50) |
| `--importers` | Find files that import the defining file |
| `--impact` | Transitive impact analysis (`--importers --depth 2`) |
| `-D, --depth <n>` | Import chain depth for `--importers` (max 3, default: 1) |

References are best-effort based on AST name matching, not semantic analysis. Results are deduplicated — identical call sites in the same file are grouped.

```sh
# Direct references
cymbal refs handleAuth

# Who imports this package?
cymbal refs handleAuth --importers

# Transitive impact
cymbal refs handleAuth --impact
```

---

## `cymbal investigate`

Kind-adaptive investigation — returns the right shape of context for whatever a
symbol is, so you don't have to choose between `search`, `show`, `refs`, and
`impact`.

```sh
cymbal investigate <symbol> [symbol2 ...] [flags]
```

| Flag | Description |
|------|-------------|
| `--stdin` | Read additional symbol names (newline-separated) from stdin |
| `--resolve-scope <s>` | `same` \| `family` \| `all` (default: family) |

What you get back depends on the symbol's kind:

- function / method → source + callers + shallow impact
- class / struct / type / interface → source + members + references
- ambiguous name → auto-resolves to the best match and notes the alternatives

Disambiguate with a file or parent hint (`config.go:Config`, `auth.Middleware`),
and pass several names (or pipe newline-separated names via `--stdin`) to
investigate a batch.

```sh
cymbal investigate OpenStore
cymbal investigate config.go:Config     # file hint
cymbal investigate Foo Bar Baz          # batch
cymbal outline svc.go -s --names | cymbal investigate --stdin
```

---

## `cymbal trace`

Downward call trace — what does this symbol call? Complementary to `impact`,
which traces callers upward.

```sh
cymbal trace <symbol> [symbol2 ...] [flags]
```

| Flag | Description |
|------|-------------|
| `--depth <n>` | Max traversal depth (default: 3) |
| `-n, --limit <n>` | Max results per symbol (default: 50) |
| `--kinds <list>` | Comma-separated ref kinds to follow: `call`, `use`, `implements` (default: `call`) |
| `--stdin` | Read additional symbol names (newline-separated) from stdin |
| `--resolve-scope <s>` | `same` \| `family` \| `all` (default: family) |
| `--include-unresolved` | Keep callees that don't resolve to an indexed symbol (stdlib, third-party, builtins); dashed `ext:` nodes under `--graph` |
| `--graph` | Render the call tree as a visual graph |
| `--graph-format <fmt>` | `mermaid`, `dot`, or `json` (implies `--graph`) |
| `--graph-limit <n>` | Cap the graph size by degree (0 for no cap) |

By default `trace` follows only invocation edges (`call`) and drops callees that
don't resolve to an indexed symbol. `--include-unresolved` keeps those external
callees in the text/JSON output (and renders them as dashed `ext:` nodes under
`--graph`). Like `impact`, `trace` reports `truncated` when a per-symbol
`--limit` is hit. Pass several names (or pipe via `--stdin`) for the union of
callees, deduplicated with a `hit_symbols` attribution list.

```sh
cymbal trace handleRegister                      # call chain (depth 3)
cymbal trace handleRegister --depth 5            # deeper trace
cymbal trace Save Load Delete                    # union of callees
cymbal trace handleRegister --include-unresolved # keep stdlib/external calls
cymbal outline svc.go -s --names | cymbal trace --stdin
```

---

## `cymbal impact`

Transitive caller analysis — what is impacted if a symbol changes.

```sh
cymbal impact <symbol> [symbol2 ...] [flags]
```

| Flag | Description |
|------|-------------|
| `-D, --depth <n>` | Max call-chain depth (max 5, default: 2) |
| `-n, --limit <n>` | Max callers per symbol (default: 50) |
| `--no-tests` | Exclude callers in test files (keeps production + unknown) |
| `--test-path <pat>` | Classify matching paths as test code, in addition to the built-in conventions (substring, or glob with `**`; repeatable) |
| `--resolve-scope <s>` | `same` \| `family` \| `all` (default: family) |

Callers are classified by file path as **production**, **test**, or **unknown**,
so the header reports the real blast radius rather than a bare count:

```sh
$ cymbal impact Index --depth 1
total_callers: 29 (5 production, 24 test)
references: 39 (8 production, 31 test) in 12 (4 production, 8 test)
```

- `truncated: true` is shown (and emitted in `--json`) when a per-symbol
  `--limit` was hit, so a partial caller set is never presented as complete.
- The `references` line / JSON `metrics` block are exact, un-truncated counts of
  references to the symbol (reference sites and distinct files, split by class) —
  true breadth even when callers are capped. They are name-scoped: an ambiguous
  name (several definitions) is flagged via `definition_count` / `definitions`.
- `--no-tests` drops test-file callers; classification happens during traversal,
  so test callers never consume the `--limit` budget ahead of production ones.
  In `--graph` mode, hidden test nodes are contracted: a production caller
  reachable only through a test helper stays connected to the seed via a dashed
  edge marked `"indirect": true` in the JSON.
- `--test-path` extends the built-in test classification with repo-specific
  patterns (e.g. `--test-path qa/ --test-path '**/*_it.go'`) for layouts the
  conventions don't cover. It affects the caller split, `--no-tests`, and the
  `metrics` block on both `impact` and `changed`.

```sh
# only the production callers worth inspecting
cymbal impact Index --no-tests

# treat the qa/ tree as test code too
cymbal impact Index --no-tests --test-path qa/
```

`trace` likewise reports `truncated` when its `--limit` is hit.

---

## `cymbal affected-tests`

Select relevant test files with ranked, explainable evidence. This command is
**advisory**: it does not prove that unselected tests are safe to skip, and it
does not run tests or replace required full-suite validation.

```sh
cymbal affected-tests                     # unstaged working tree vs index
cymbal affected-tests --staged            # index vs HEAD
cymbal affected-tests --base main         # working tree vs one ref
cymbal affected-tests src/foo.ts src/bar.ts
git diff --name-only | cymbal affected-tests --stdin
cymbal affected-tests --quiet              # paths on stdout; advice on stderr
cymbal affected-tests --json
```

| Flag | Description |
|------|-------------|
| `--staged` | Attribute changes from staged blobs, even when disk content differs |
| `--base <ref>` | Compare against one ref; ranges and option-like refs are rejected |
| `--stdin` | Read additional file paths, one per line |
| `-D, --depth <n>` | Symbol and reverse-import depth (default 2, maximum 5) |
| `-n, --limit <n>` | Selected test-file limit, applied after ranking (default 50) |
| `--max-symbols <n>` | Seed definition limit (default 40, 0 = unlimited) |
| `--max-evidence <n>` | Global examined dependency-record limit (default 500, 0 = unlimited) |
| `--test-path <pat>` | Additional test path pattern; substring or glob with `**`, repeatable |
| `--resolve-scope <s>` | `same`, `family` (default), or `all` |
| `--quiet` | Only selected paths on stdout, one per line; suppress passive update notices |

Depth and result limits must be positive. Seed and evidence limits must not be
negative. `--staged` and `--base` are mutually exclusive. File arguments and
stdin can be combined, but cannot be combined with either diff flag.
`--quiet` and `--json` are mutually exclusive.

Diff attribution reuses `changed`: new lines use the new blob, deleted lines use
the old blob. The graph always comes from the current working-tree index.
Deleted or absent definitions remain explicit limitations; name matches for a
deleted symbol are low-confidence leads, not a live dependency proof.
Default diff mode excludes untracked files. Pass them as file arguments to
analyze them. Explicit files and stdin select every indexed definition in each
file, so they report less precise `file` input rather than `hunk` input.

Paths are relative to the current directory on input and repository-relative
with `/` separators on output. Backslashes are accepted as separators. Duplicate
paths are combined. Stdin accepts CRLF, preserves spaces and leading `#`, skips
empty lines, and reports read errors (maximum line size 1 MiB). Empty stdin
means empty input; it does not switch to diff mode. Newline-separated input and
quiet output cannot represent filenames containing newlines without ambiguity.
Directories, outside-repository paths, and indexes for a different repository
are rejected. The command requires a Git repository and never searches sibling
worktree indexes.

### Ranking and evidence

Candidates rank by evidence strength:

1. The changed test file itself (`changed_test`, distance 0).
2. A direct call or use of a changed name in a test (`direct_reference`).
3. A reference chain through production or unknown-class helpers
   (`transitive_reference`). Top-level test references are included.
4. A direct raw import match (`direct_import`).
5. An existing colocated counterpart (`colocated`). Naming rules cover Go
   `_test.go`, JS/TS-family `.test.*` and `.spec.*`, and Python `test_*.py` and
   `*_test.py` in the same directory. This evidence has no dependency distance.
6. Reverse import traversal (`reverse_import`) when symbol evidence is absent,
   or when changed content outside symbols needs independent file analysis.

Within a strength class, shorter paths rank first, then unambiguous paths,
then more independent evidence, then lexical file path. Repeated discovery does
not increase support. Imports cannot outrank symbol evidence through fan-out.
Each independent terminal reference/import site and changed seed retains its
canonical shortest explanation. Reference steps retain `call`, `use`, or
`implements`; import steps retain the raw import and matched target.

Confidence describes evidence strength, not coverage probability. A changed test
or unambiguous direct hunk reference is `high`. A transitive reference or direct
whole-file reference is `medium`. Ambiguous references, imports, and naming-only
matches are `low`. The best retained evidence determines confidence.

Traversal stops at the first path classified as test by the shared classifier,
including custom `--test-path` patterns. Thus `tests/helpers.ts`, `testdata/*`,
and `conftest.py` can be selected without following their consumers. These are
test-code paths, not a runnable-test inventory. Unknown-class helpers such as
`testutil/*` remain traversable.

Symbol references are name-based, not fully resolved by type or receiver. Import
matching uses raw-path suffixes, basename substrings, and package-directory
suffixes. It can include unrelated same-basename files. Static JS/TS re-exports
with a source contribute import edges; dynamic imports and callback dispatch
are not resolved. Every result retains the static-analysis warning.

### Status, fallback, and JSON stability

- `complete`: all of these conditions are true:
  - the supported static scan finished with no detected gap;
  - every analyzed changed definition reached a test through symbol evidence
    (a direct or transitive reference);
  - no analyzed changed definition is a constant or variable;
  - every changed path and definition is in a validated language: Go,
    JavaScript, TypeScript, TSX, or Python (index languages `go`, `javascript`,
    `typescript`, `tsx`, and `python`).

  `complete` does **not** mean full test coverage. An empty diff is complete
  with no tests.
- `partial`: analysis found an input, precision, traversal, or inference gap,
  an analyzed definition without symbol test evidence, a changed constant or
  variable, or an unvalidated language.
- `unavailable`: nonempty input had no analyzable seed or applicable evidence.
  An analyzed definition that reaches no test is `partial` with
  `no_test_evidence`, not `unavailable`.

A language is validated only when the multi-language bench (`go run ./bench run`)
has cases for it that pass. Other languages still get ranked tests and evidence.
Their results are always `partial` with `unvalidated_language`, so they always
recommend the full suite. Tests in the same file as the code, data-driven tests,
and shell-script tests do not reference code through symbols that the index can
follow. These two rules stop such missed tests from producing `complete`.

The index records calls, composite literals, and type uses. It does not record
reads of constants or variables. A reference that matches a changed constant or
variable by name can be a call to another symbol, such as `math.Max` for a
changed `const Max`. Thus a changed constant or variable always gets
`untracked_value_reads`, and the result is `partial`.

Limits, ambiguity, deleted/missing definitions, skipped blobs, renames, conflicts,
unsupported files, content outside symbols, file precision, heuristic imports or
naming, encountered indirect dispatch, definitions without symbol test evidence,
changed constants or variables, and unvalidated languages appear in
`limitations`. Every cutoff
is explicit; reaching a bound with no omitted work is not truncation. Partial
and unavailable results set `fallback.recommended: true` and say to run the full
suite. All statuses warn that other tests are not proven safe to skip.

Advisory results exit 0, including partial or unavailable results. Bad arguments,
Git failures, failed refreshes, and database errors exit nonzero without a success
JSON payload. Quiet stdout contains only paths; advice goes to stderr. Consumers
must check the exit status and analysis status, not just the path count.

JSON uses the shared envelope `{ "version": "0.1", "results": ... }`.
The new result has **`schema_version: 1`**. Field meanings remain compatible
within this schema version; fields can be added, and consumers must tolerate
unknown fields. Breaking changes require a new schema version. Ranking can change
between releases. Identical repository state, options, and implementation produce
the same ordered result.

The result contains:

| Field | Meaning |
|-------|---------|
| `status`, `input_precision` | Analysis status and `hunk` or `file` precision |
| `bounds`, `examined_evidence` | Effective options and examined dependency-record count |
| `tests` | Ranked test objects; empty results are `[]` |
| `limitations` | Structured `code`, `message`, optional `path` and `seed` |
| `fallback` | `recommended`, `reason`, `advisory`, and `static_analysis` |

Each test contains `path`, 1-based `rank`, `confidence`, shortest actual dependency
`distance` (null for naming-only selection), `changed_symbols`, and `evidence`.
Changed symbols are identity objects with path, name, kind, language, source
range, and optional deletion marker, not just names. File-only evidence has an
empty changed-symbol list. Each evidence object contains `kind`, `seed`, nullable
`distance`, ordered `steps`, `confidence`, and `ambiguous`. Steps contain actual
source locations or file facts, reference kinds, and targets as applicable.
A reference step's `target` is the referenced name; an import step's `target` is
the matched file path.

Stable reason codes include `seed_limit`, `evidence_limit`, `result_limit`,
`depth_limit`, `ambiguous_definitions`, `ambiguous_container`,
`ambiguous_blob_identity`, `missing_live_seed`, `deleted_seed`,
`missing_file`, `no_symbol_seed`, `file_precision`, `heuristic_import`,
`heuristic_naming`, `indirect_dispatch`, `renamed`, `metadata_only`, `binary`,
`conflicted`, `unsupported`, `oversized`, `unreadable`, `parse_failed`,
`outside_symbols`, `uncontained_reference`, `no_test_evidence`,
`untracked_value_reads`, and `unvalidated_language`. Messages explain the specific gap; consumers should use
codes rather than parse message text. New reason codes can be added.

- `no_test_evidence`: an analyzed live changed definition reached no test
  through a direct or transitive reference. Its `seed` names the definition.
  Import or naming matches can still select tests for it.
- `untracked_value_reads`: an analyzed live changed definition is a constant or
  variable. The index does not record reads of it, so references cannot show
  which tests use it. Its `seed` names the definition.
- `unvalidated_language`: a changed path or definition is in a language outside
  the validated set. Its `path` names the changed file.

Requirement source: [issue #77](https://github.com/1broseidon/cymbal/issues/77).

---

## `cymbal changed`

Diff-scoped impact — map a git diff to the symbols it touches and report each
one's references and transitive impact in a single call.

```sh
cymbal changed [flags]
```

| Flag | Description |
|------|-------------|
| `--staged` | Diff the staged changes (index vs HEAD) instead of the working tree |
| `--base <ref>` | Diff the working tree against another single ref (e.g. `main`) |
| `-D, --depth <n>` | Max call-chain depth for impact (max 5, default: 2) |
| `-n, --limit <n>` | Max callers per changed symbol (default: 50) |
| `--max-symbols <n>` | Max changed symbols to analyze (default: 40, 0 = unlimited) |
| `--max-impact <n>` | Soft cap on total caller rows across symbols (default: 500) |
| `--no-tests` | Exclude callers in test files from impact |
| `--test-path <pat>` | Classify matching paths as test code, in addition to the built-in conventions (substring, or glob with `**`; repeatable) |
| `--resolve-scope <s>` | `same` \| `family` \| `all` (default: family) |

Defaults to **unstaged** working-tree changes (`git diff`). Changed symbols are
attributed by parsing the actual diffed blobs on both sides: added/modified lines
map to symbols in the new version, deleted lines to symbols in the old version.
So whole-symbol deletions are **named** (listed under `deleted`), `--staged`
attribution matches the staged content even with unstaged edits present, and
each changed line maps to its enclosing navigable definition.

```sh
# what does my uncommitted edit affect?
$ cymbal changed
changed_symbols: 1
base: working tree
---
# ClassifyPath  (index/classify.go)
  references: 6 (4 production, 2 test) in 6 (4 production, 2 test)
  impact: 14 (12 production, 2 test) callers
```

```sh
cymbal changed --staged        # staged changes (index vs HEAD)
cymbal changed --base main     # working tree vs your branch point
cymbal changed --json          # full structured payload for agents
```

Operates only on the current worktree. Counts are name-scoped (cymbal resolves
references by name); arbitrary commit ranges (`a..b`) and deleted-symbol impact
are out of scope. Deleted/binary/unsupported files are reported, not silently
dropped.

---

## `cymbal hook`

Agent-integration helpers for session reminders, shell nudges, and supported
agent installers.

```sh
cymbal hook <subcommand> [flags]
```

### `cymbal hook remind`

Print the short persistent guidance block agents should treat as system
context.

```sh
cymbal hook remind [flags]
```

| Flag | Description |
|------|-------------|
| `--format <fmt>` | `text` (default), `json`, or `claude-code` |
| `--update <mode>` | `cache` (default) or `if-stale` |

- `--update=cache` uses cached update status only.
- `--update=if-stale` performs a bounded live update check only when cache is stale or missing.
- Reminder output can surface update guidance, but cymbal still never self-updates by default.

### `cymbal hook notify`

Emit a structured update notification payload for agent plugins that want to
surface update notices outside hidden system context.

```sh
cymbal hook notify [flags]
```

| Flag | Description |
|------|-------------|
| `--format <fmt>` | `json` (default) or `text` |
| `--update <mode>` | `cache` (default) or `if-stale` |

- Returns `{"notify": true, ...}` with version and command when an update is available and the notification throttle allows it.
- Returns `{"notify": false}` when no update is available or the user was already notified recently.
- `text` format prints a plain notice; empty output when no notice is due.
- Respects `CYMBAL_NO_UPDATE_NOTIFIER`.
- Uses cymbal's per-version notification throttle (24h TTL).

### `cymbal hook nudge`

Inspect a would-be shell command and, if it looks like code navigation through
`rg`, `grep`, `find`, or `fd`, emit a cymbal suggestion.

```sh
cymbal hook nudge [--format <fmt>] [-- <command> [args...]]
```

| Flag | Description |
|------|-------------|
| `--format <fmt>` | `claude-code` (default), `text`, or `json` |

- Exit code is always `0`.
- `text` writes the suggestion to stderr.
- `json` emits a generic `suggest` / `why` payload for non-Claude integrations.

### `cymbal hook install`

Install cymbal-managed integration for a supported agent.

```sh
cymbal hook install <agent> [flags]
```

| Flag | Description |
|------|-------------|
| `--scope <scope>` | `user` (default) or `project` |
| `--dry-run` | Print the target path and intended managed content without writing |

Supported agents:

- `opencode`
- `claude-code`

Examples:

```sh
cymbal hook install opencode
cymbal hook install opencode --scope project
cymbal hook install opencode --scope project --dry-run
cymbal hook install claude-code
```

For `opencode`, re-running install upgrades the existing cymbal-managed plugin
file in place. The managed plugin works with both OpenCode 1.x and 2.x from one
file, and nudges code-search tool calls toward cymbal-first code navigation:
Bash, Grep, and Glob on 1.x, the shell tool on 2.x. If a non-cymbal file already
exists at cymbal's target path, install refuses to overwrite it.

Only one cymbal-managed OpenCode scope is supported at a time. If a managed
plugin already exists in the other scope, install refuses until that scope is
uninstalled.

### `cymbal hook uninstall`

Remove cymbal-managed integration for a supported agent.

```sh
cymbal hook uninstall <agent> [flags]
```

The same `--scope` and `--dry-run` flags apply.

For `opencode`, uninstall removes only the cymbal-managed plugin file and
leaves unrelated user-owned files untouched.
