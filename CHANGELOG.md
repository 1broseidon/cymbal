# Changelog

All notable changes to cymbal are documented here.

Each version's section is its release notes: what changed for the person
using cymbal, written as prose, not a list of commits. The section is
published verbatim on the GitHub release.

## [Unreleased]

**Ember `.gts` and `.gjs` files are indexed.** Glimmer component files were skipped because their embedded `<template>` blocks don't parse as TypeScript or JavaScript. cymbal now blanks those blocks in place before parsing, keeping every line and column, so a component's class, methods, imports and the calls in its code are indexed as TypeScript or JavaScript at their real positions. A template-only component bound to a const (`const Badge = <template>…</template>`) is indexed like an arrow function. Templates are scanned for references too: component tags (`<Badge />`, `<this.Panel />`) and helper or modifier invocations (`{{formatDate …}}`, `{{on …}}`, `(fn …)`) are recorded as calls, so `refs`, `impact` and `trace` see where a component or helper is used, and names passed as values (`this.open`, `Kind.Primary`) as uses. As in TypeScript, a call is named by its last segment (`{{h.label …}}` is a call to `label`). Keywords, block params, `@args` and `this.args.…` are skipped. `affected-tests` never reports a selection as complete for a changed `.gts` or `.gjs` file, since no bench case covers them yet. The next refresh of an existing index picks the files up as new.

## [0.19.0] - 2026-12-10

**`cymbal affected-tests` selects ranked, explainable tests for a change.** Run it against the working tree, `--staged`, `--base <ref>`, explicit file paths, or `--stdin`, with `--json` for the versioned result schema and `--quiet` for bare paths (which also suppresses passive update notices). Each selected test comes with dependency evidence and a `high`, `medium`, or `low` confidence rating alongside structured limitations and fallback advice. Selection is advisory rather than proof that other tests are safe to skip: `status: complete` requires a clean static scan, symbol evidence reaching a test for every analyzed live changed definition, no changed constants or variables (which report `untracked_value_reads`), and validated languages (Go, JavaScript, TypeScript, TSX, and Python); otherwise results are `partial` or `unavailable` and recommend the full suite. Thanks to @gandazgul ([#103](https://github.com/1broseidon/cymbal/pull/103)).

**JS/TS static re-exports are indexed.** `export ... from` statements are now recorded as imports so barrel files participate in importer and affected-test traversal. The first refresh after upgrading reparses every file once, with a one-line note on stderr, and only marks the format upgrade complete after a full run with no parse or write errors.

**Queries work inside indexed non-git workspaces.** When run inside an indexed directory outside Git (or any of its subdirectories), query commands now walk up to the nearest indexed parent instead of falling back to an empty database and failing ([#107](https://github.com/1broseidon/cymbal/issues/107), [#108](https://github.com/1broseidon/cymbal/pull/108)). Git sub-repositories inside an indexed workspace still resolve to their own repo index, and unindexed non-git directories, missing `--db` paths, and `show` reads against unindexed external repos no longer create empty database files on disk.

**For library users,** `index.FindAffectedTests` (with `DefaultAffectedTestsOptions`, `AffectedTestsInput`, `AffectedTestsOptions`, and `AffectedTestsResult`) exposes ranked affected-test selection directly without invoking Git, and `index.RepoRootFromDB` now checks that the database file exists before opening it.

## [0.18.1] - 2026-12-09

**cymbal is on winget.** Install on Windows with `winget install 1broseidon.cymbal` and upgrade with `winget upgrade 1broseidon.cymbal` ([microsoft/winget-pkgs#449575](https://github.com/microsoft/winget-pkgs/pull/449575)). Tagged releases now open winget update PRs automatically.

**Built with Go 1.26.11.** Addresses `GO-2026-6859` in the Go standard library ([#106](https://github.com/1broseidon/cymbal/pull/106)). Building from source needs Go 1.26.11 or newer.

**Tighter indexing and CLI edge cases.** SQLite schema migrations now surface real database errors instead of silently ignoring failures beyond already-applied columns, HCL block classification no longer breaks out after the first child, live update checks preserve `source: "live"` even when the cache file cannot be written, `cymbal hook install opencode --uninstall` distinguishes an absent plugin from a removed one, and the bundled `SKILL.md` description is shortened so agent UIs do not truncate it ([#105](https://github.com/1broseidon/cymbal/pull/105)).

## [0.18.0] - 2026-11-08

**The OpenCode plugin works with OpenCode 2.x.** OpenCode 2.x dropped the 1.x plugin API, so the plugin `cymbal hook install opencode` wrote had no effect there: no reminder, no nudge. The installer now writes one plugin that serves both: OpenCode 1.x runs it as before, and 2.x adds cymbal's reminder to the system prompt before each model request and nudges code searches run through its shell tool. On 2.x, Grep and Glob calls are not nudged, because 2.x tool hooks can only change a tool's input. The path, the user and project scopes, and uninstall are unchanged, and the same file keeps working when you move between OpenCode majors. An existing install is not updated by itself: run `cymbal hook install opencode` again (with `--scope project` if that is where it lives) to replace it. Thanks to @albert118 for the 2.x port ([#94](https://github.com/1broseidon/cymbal/pull/94)).

**cymbal is in homebrew-core.** Install with `brew install cymbal`, no tap needed. Releases no longer publish a formula to `1broseidon/tap`; its `cymbal` formula is gone, and a tap migration moves an existing tap install to homebrew-core on the next `brew update`. Update notices for a Homebrew install now suggest `brew upgrade cymbal`.

Update notices for a winget install suggest `winget upgrade 1broseidon.cymbal`.

**Excluded oversized scripts are counted.** An oversized file whose language is sniffed from its `#!` line was dropped while walking but never added to the walk stats, so the `cymbal index` summary under-counted the files and bytes it skipped. It now counts toward `FilesExcluded` / `BytesExcluded`, matching how an oversized file with an extension is already counted.

**Built with Go 1.26.10.** It fixes a set of standard library advisories `govulncheck` reports against 1.26.7, including GO-2026-6617 in `net/http`, and distrusts a set of compromised intermediate certificates in `crypto/x509` ([GO-2026-6809](https://pkg.go.dev/vuln/GO-2026-6809)), which every HTTPS request cymbal makes, such as the update check, goes through. Building from source needs Go 1.26.10 or newer; Go 1.21 and later fetch it automatically.

## [0.17.0] - 2026-09-23

**Empty results are results.** `impact` on a symbol nothing calls used to fail with "no callers found", the same thing it printed for a name that doesn't exist. Now it exits 0 with its usual header and `total_callers: 0`, or an empty `results` list in `--json`. `trace`, `refs` and `refs --importers` do the same when they have nothing to show, and `trace --json` prints JSON instead of a plain-text note. A name the index has never seen exits 1 with `symbol not found: X` in all four commands, as in `show` and `context`, so a typo no longer looks like an empty answer. `investigate --json` still lists that name, with the error.

**What counts as a known name.** `impact`, `trace` and `refs` know any name the index has a definition of or a reference to, including external calls like `fmt.Println`. They match bare names, so a dotted name like `Worker.Run`, which used to come back empty, now reports not found. `investigate` needs a definition, as `show` does. In a batch, the names that resolve still print and a missing one makes the exit status nonzero. A script that read a failing `impact` as "no callers" should check the count instead.

**`impls` follows the same rules.** On a type nothing implements, or with `--of` on a type that implements nothing, `impls` used to print a note on stderr and exit 0, the same as for a name that doesn't exist, and printed no JSON with `--json`. Now it prints its usual header with `implementor_count: 0` or `edges: 0`, or an empty `results` list, and a name the index has never seen exits 1 with `symbol not found: X`, in text, `--json` and graph output. An interface from outside the repo that a type embeds or implements, like `io.Reader`, is still known, by its bare name: `impls Reader`. With several names, `--json` still returns a map keyed by name, and a missing name keeps its key, with the error. A query error now fails the command instead of being printed with exit 0. A script that read `impls`' exit status or its stderr note should check the count instead.

**`impls` finds more implementors in Java, Kotlin, Scala, Dart and PHP.** A generic or qualified supertype is now recorded under its bare name, as in other languages, so `impls Base` finds `class H extends Base<String>` and `class I extends a.b.Base` in Java, which used to record no edge at all. Kotlin stored `class E : kotlinx.coroutines.Job` under `kotlinx` instead of `Job`, Scala dropped a qualified mixin like `with a.b.Mix`, Dart added a stray `a` for `implements a.Iface` and dropped a `with` mixin after `extends`, and PHP stored `\A\B\Base` whole, so `impls Base` missed it. The first refresh after upgrading reparses every file once, with a one-line note on stderr.

**Fixed** `investigate` printing all of a long Swift protocol or actor or C# record. Like other types, they now stop at 60 lines with a pointer to `cymbal show`, since their members are listed separately.

**For library users,** `Index` no longer computes a file hash that nothing read, so `Store.FileHash` is empty for the files it writes. Freshness is still mtime plus size.

## [0.16.2] - 2026-09-23

**Symbols carry a `body_hash`.** Every symbol in `search`, `show`, `outline`, `context`, `investigate` and `structure` JSON now has a 16-character hash of its own source lines. It stays the same when other code in the file changes or the symbol moves, and changes when the symbol's own lines do, including a modifier like `public` on its first line. An agent can store `file:Name` with its hash and later check in one call whether that symbol changed. Text output is unchanged. The first refresh after upgrading reparses every file once, with a one-line note on stderr.

**Extensionless scripts are indexed.** A file with no extension, like `bin/deploy`, is now classified by its `#!` line when it names a known interpreter: shell, Python, Node, ts-node, Ruby, Lua, PHP, Elixir or Perl, including `/usr/bin/env` forms. Only regular files are read, at most 256 bytes each, and excluded files are never opened. `cymbal changed` detects them the same way. Address a root-level script as `./deploy:Name` in `show`.

**Queries that show many snippets are faster.** `refs`, `impact`, `investigate` and `context` read each file once for all the snippets they need from it, instead of once per snippet. `impact` finds the enclosing function for every call in a file with one lookup, and graph queries load only the symbols they visit, in bounded batches.

**Files with a binary tail no longer stall indexing.** A self-extracting installer, or any source file with binary data appended, used to go through the parser whole: a Python file with a 1 MB random tail took over 120 s to index. It now takes about 0.1 s, because cymbal parses only up to the first NUL byte. The text part keeps its symbols and line numbers and no longer picks up bogus functions from inside the archive.

**Text search gives the same answer with or without ripgrep.** Both paths now search the same indexed files with the same Go regular expressions, filters and output format. Ripgrep only speeds up literal queries, and it no longer pulls in files the index skipped.

**Failures now fail.** If the index cannot be refreshed, query commands exit nonzero instead of answering from stale data, and a failed file scan no longer prunes files it had not reached. `outline`, `refs` and `investigate` still print the results that worked in a batch and report the rest in the exit status. An invalid regex or an unreadable file is an error, not "no matches".

**Fixed** path filters being applied after result limits, which could hide a match just past the cutoff; `trace` dropping real one- and two-letter callees like `Do`; and `--db ./custom.db` changing the permissions of the folder it lives in.

**For library users,** `index.EnsureFreshWithError` returns refresh errors on their own, `SearchQuery.Paths`, `FindReferencesWithPaths` and `TextSearchWithOptions` add path filtering and regex text search, and `symbols.Symbol.BodyHash`, `index.SymbolResult.BodyHash` and `lang.Registry.ForShebang` expose the new features.

**v0.16.0 and v0.16.1 were tagged but never published.** Tests that failed only on macOS and Windows stopped their release builds. 0.16.2 is the same release with those tests fixed, and CI now runs the tests on macOS and Windows too.

## [0.15.0] - 2026-09-05

This release includes the changes merged after v0.14.0 in PRs #66–#76. Integrators using `investigate --json` should update their result traversal as described under **Changed**.

### Added

- **`--test-path` on `impact` / `changed`** — layer repo-specific test-path patterns over the built-in classification conventions (e.g. `--test-path qa/ --test-path '**/*_it.go'`). Patterns use the same semantics as the CLI `--path`/`--exclude` filters (plain substring, or glob with `**`), and affect the production/test caller split, `--no-tests`, and the exact `metrics` reference counts. Library side: `index.NewClassifier` / `Classifier.Classify`, `index.ImpactOptions` + `FindImpactWithOptions`, and `FoldReferenceCountsWith`.
- **`impact --no-tests` now works in `--graph` mode** — previously the graph path silently ignored `--no-tests` and rendered test callers anyway. Test-classified nodes are now contracted out of the graph with hide-but-traverse semantics: a production caller reachable only through a test helper stays connected to the seed via a synthesized dashed edge marked `"indirect": true`, instead of being orphaned or silently kept.
- **Graphs report edge-fetch truncation** — `--graph` output built from more rows than the internal per-direction fetch cap (1000) now sets `edges_truncated: true` in JSON instead of silently rendering an incomplete graph. The trace core's truncation detection now also covers the graph's unresolved-exempt mode.
- **New test-filename conventions recognised** — `.test.cjs`/`.spec.cjs`, `.test.mts`/`.spec.mts`, `.test.cts`/`.spec.cts` (module-flavoured JS/TS), PHPUnit `*Test.php`, Kotest `*Spec.kt`, and Django `tests.py`.
- **JS/TS/TSX arrow-function assignments and hook-wrapped bindings** — `const`/`let`/`var` arrows (`const handleSubmit = async (data) => …`) and first-argument wrappers (`useCallback`, `useMemo`, `memo`, `forwardRef`, and other bare-identifier functions) become function symbols with the wrapped function's signature, nested under their parent so `outline` / `search` / `show` / `refs` can see them. Unwrapping follows only the first argument, so trailing-callback utilities (`sortBy(items, fn)`) stay non-functions, and recurses through composed wrappers (`memo(forwardRef((props, ref) => …))`). First-argument callbacks such as `setTimeout(() => work(), ms)` and `useMemo(() => value)` also classify as functions. For a double-arrow factory such as `useMemo(() => (rows) => …)`, the reported signature is the outer thunk's `()`, not the returned function's `(rows)`. (#68, #76)
- **Namespace-qualified JS/TS/TSX hooks and wrappers** — `React.useCallback`, `MyHooks.useDebounce`, and namespace-qualified `memo` / `forwardRef` / `lazy` unwrap when the receiver is a bare identifier. Hook names must start with `use` followed by an uppercase ASCII letter. Calls such as `arr.map`, `emitter.on`, `styled.button`, `this.useThing`, chained `App.Hooks.useThing`, and computed `React["useCallback"]` remain excluded. (#76)
- **`cymbal ls --names`** — the indexed file inventory the Glob nudge has advertised since #47 but that never existed (`unknown flag: --names`). Prints a sorted, repo-relative list from the `files` table — the code inventory after skip rules (generated/vendored/large files absent). An optional pattern uses the same `--path`/`--exclude` semantics (plain substring, or glob with `**`); `--lang` filters by indexed language (names as shown by `ls --stats`); `--null` NUL-terminates for `xargs -0`; `--json` emits `results: []`, never null. The Glob nudge now passes the original pattern through (`cymbal ls --names '**/*.go'`), stays silent when the Glob call has an explicit path root (except `.`), and brace patterns (`**/*.{go,ts}`) suggest the unfiltered inventory because `pathmatch` has no brace expansion. Library: `index.ListFileNames`.

### Changed

- **BREAKING: `investigate --json` now returns one stable payload shape for any symbol count** — inside the existing `{version, results}` JSON envelope, a single-symbol payload used to be an object and a batch payload an array. Both now use `{symbols, resolve_scope, results: [...]}`, and each per-symbol entry carries its own `symbol` key. Consumers should iterate `.results.results[]` for either input mode; read a successful entry's `.result` or an unsuccessful entry's `.error`. For a single result, `.results.result` moves to `.results.results[0].result`; batch entries move from `.results[]` to `.results.results[]`. The outer envelope still reports `"version": "0.1"`, so upgrade consumers together with the CLI. (#66)
- **`trace` reports the effective (clamped) depth** — `trace --depth 10` used to echo `depth: 10` in frontmatter/JSON while actually traversing the maximum of 5; the reported depth now matches the traversal (`index.ClampTraceDepth`).
- **`cymbal hook remind` covers the full command set** — reorganized around tasks (orientation, reading source, following relationships, assessing change risk, finding things) so agents pick the right verb without the manual. Adds `context`, `changed`, `diff`, `structure`, `outline`, `refs`, `importers`, and qualified-name `show Parent.child`.
- **`cymbal hook nudge` uses per-tool templates for Read and Glob** — the single search-oriented template ("ranked results with file:line") was misleading when Claude's Read or Glob tools fired the hook. Read now suggests `cymbal outline <file>` (with Why pointing at `show <file>:<Symbol>` and line ranges); Glob frames `ls --names` as the indexed inventory. Each template keeps an explicit "ignore this if your original tool was right" branch (whole-file Read, exact glob / non-code files).
- **Bumped Go toolchain floor to 1.26.7** — 1.26.5 closed the `crypto/tls` Encrypted Client Hello privacy leak (GO-2026-5856) reached from the update checker; 1.26.7 covers four later stdlib findings that `govulncheck` flagged on main. CI uses `go-version-file: go.mod`; local builds with Go 1.21+ auto-fetch the new toolchain.

### Fixed

- **File hints narrow duplicate symbols correctly on Windows** — `show` and `investigate` normalize path separators when matching hints such as `alpha/dup.go:Dup` against indexed Windows paths. Both slash-separated and native Windows hints retain the existing substring matching and global fallback behavior.

- **JS/TS/TSX function bindings survive casts and expression wrappers** — `as`, `satisfies`, parentheses, and non-null assertions are peeled before classification and signature extraction. Bindings such as `const h = useCallback((value) => value) as Handler` retain their function symbol and signature; wrapping a non-function value does not make it a function. (#76)
- **`changed`: in-hunk lines starting with `-- `/`++ ` are no longer misparsed as file headers** — a deleted line whose content begins with `-- ` renders in a unified diff as `--- …` (every deleted Lua comment; any block-comment content), which the parser previously treated as a `---` file header: it clobbered the file's paths and silently dropped the rest of the hunk's changed symbols. Hunk-body lines are now matched before header prefixes, which git only emits before a file's first hunk.
- **`changed`: filenames containing spaces are now analyzed** — git appends a tab separator after unquoted header paths containing a space (`--- a/my file.go\t`); the parser kept the tab, so both blob reads failed and the file was miscounted as "no parseable symbols". Exactly one trailing tab is now stripped (safe: a filename with a real tab is always C-quoted).
- **`changed`: user git config can no longer silently empty the results** — `diff.mnemonicPrefix=true` (headers become `i/`/`w/`), `diff.noprefix`, `diff.srcPrefix`/`dstPrefix`, `color.diff=always` (ANSI codes even when piped), and textconv drivers each broke the diff contract the parser assumes, producing "No changed symbols found" with no error. The git invocation now pins all of them (`-c` overrides plus `--no-color --no-textconv`).
- **`changed`: real `git diff` failures now surface as errors** — a failure without stderr (or a non-exit error) was previously swallowed, and the run proceeded on empty output as a false "no changed symbols".
- **`changed`: pure renames and mode-only changes are no longer miscounted** as "changed file(s) had no parseable symbols"; merge-conflict (unmerged) files, previously invisible, are now counted and warned about (`conflicted_files` in JSON).
- **`changed --base <ref>`**: the ref is now separated from paths with `--`, so a file named like the ref (e.g. `main`) no longer makes git fail with "ambiguous argument"; `--json` emits `"results": []` instead of `null` when no symbols changed.
- **Path classification now works on Windows** — the index stores rel paths with native separators, so every anchored pattern (`/tests/`, `src/test/java`, …) silently failed to match on Windows: `--no-tests` hid nothing, the production/test splits reported test code as production, and `search` ranking's test-file penalty never applied. `ClassifyPath` now normalizes `\` to `/` (and the bare-convention guard no longer inverts on `src\Test.java`).
- **Impact/trace BFS no longer re-queries duplicate frontier entries** — a caller reached via several files (or a callee reached from several callers) was enqueued once per encounter and re-queried at the next depth; results were already deduplicated, so this was pure wasted SQL on hot symbols.
- **`show file:Symbol` no longer misroutes names that start with `L`** — `isFilePath` treated any `:L…` suffix as a line range, so `cymbal show index.go:ListRepos` or `store.go:Load` failed with "file not found". Only a numeric suffix (optional leading `L`) is a line range now. The `file:Symbol` hint — already in `flexResolve` — is documented in help as narrowing (suffix/contains match, so `store.go` also matches `mystore.go`) and falls back to global results when the hint matches nothing. Not-found errors name both the symbol and the file hint when nothing matched before `--path`/`--exclude` filtering.
- **`index --force <subdir>` wrote to an orphaned DB** — the DB path was hashed from the subdirectory instead of the git root, so the indexed data was invisible to every query command, and a scoped walk could prune files outside the subtree. Indexing now resolves the git root (via `EvalSymlinks` first, so a symlink into a subtree also lands in the right DB), walks and prunes only within the scope, and keeps `rel_path` repo-relative. A scope outside the repo root is rejected; a scope equal to the root is a full unscoped index. A first-ever scoped index persists `--exclude`/`--include-*` so the next auto-refresh completes the repo with the same flags; scoped runs over an existing DB print a note that filter flags are run-local.

## [0.14.0] - 2026-06-20

### Added

- **Cross-language resolution scope for `trace` / `impact` / `investigate` / `changed`** — cymbal resolves references by name only (no receiver/type/import resolution), so a call could mis-resolve to a same-named symbol in an unrelated language. A new `--resolve-scope` flag (`same` | `family` | `all`, default `family`) constrains which languages a name resolves to, defaulting to the interop family of the symbol it resolves from so legitimate cross-language calls still resolve. Families: `jvm` (java/kotlin/scala), `js` (javascript/typescript/tsx), `c` (c/cpp); every other language scopes to itself. In `--graph` mode, an out-of-scope name collision is surfaced as a new `scope_filtered` entry in the `unresolved` diagnostics list (distinct from `external`), so the reason no edge was drawn is explicit. The active scope is reported as `resolve_scope` in frontmatter and JSON. An unknown `--resolve-scope` value is a hard error.
- **`trace` filters unresolved callees by default** — callees that don't resolve to an indexed symbol (stdlib, third-party, builtins) are dropped by default; pass `--include-unresolved` to keep them in text/JSON (and as dashed `ext:` nodes in `--graph`). Graph mode still records all unresolved callees in the `unresolved` diagnostics list regardless.
- **Ambiguous graph nodes are annotated** — because resolution is name-only, two distinct symbols with the same name (e.g. `Dup` in different packages, or a Go `App` and a TSX `App`) collapse into a single `--graph` node. Such a node now carries `definition_count` and a `definitions` list (`path`, `language`, `start_line`) in JSON, and a `Name (N defs)` cue in mermaid/dot, so a consumer can see the conflation and investigate each definition rather than trusting one merged node.
- **`trace` / `impact` flag a starting symbol that exists in more than one language** — if the name you ask about is defined in several languages, the output now lists those languages as `symbol_languages` (e.g. `App=go,tsx`). It tells you the results cover every language's version of that name, since `--resolve-scope` decides how a call resolves, not which same-named symbol you meant.
- **`impact` and `trace` split callers/callees and flag truncation** — `impact`'s header/JSON now report `total_callers: N (P production, T test[, U unknown])` so you can triage production blast radius separately from test fan-out at a glance. Both `impact` and `trace` gain a `truncated` field (frontmatter line + JSON boolean), set when a per-symbol `--limit` was hit, so partial result sets are never presented as complete (detected by over-fetching one row past the limit). Callers are classified by file path with anchored patterns (`/tests/`, `_test.go`, `*Test.java`, `*.spec.ts`, …) — never bare `test`/`spec` substrings, so production code like C# `*Specification.cs` or Rails `tests_controller.rb` is not mis-flagged; genuinely ambiguous paths (`/testing/`, `/fixtures/`, `/examples/`) classify as `unknown`. Validated across 8 repos / 7 languages.
- **`impact --no-tests`** — excludes callers in test files (keeps `production` and `unknown`). Classification happens during traversal, so test callers never consume the `--limit` budget ahead of production callers; test nodes are hidden from output but still traversed so production code reachable through a test isn't lost.
- **`cymbal changed` — diff-scoped impact in one call** — maps a git diff to the symbols it touches and reports each one's references and transitive impact, so reviewing "what does this change affect?" is a single command instead of parsing the diff and running `impact` per symbol. Defaults to **unstaged** working-tree changes (`git diff`); `--staged` diffs the staged changes, `--base <ref>` diffs the working tree against another single ref (e.g. your branch point — ranges like `a..b` are rejected, since their new side isn't the working tree). Changed symbols are attributed by parsing the actual diffed blobs on **both** sides — added/modified lines map to symbols in the new version, deleted lines to symbols in the old version — so whole-symbol deletions are named (not mis-attributed to a neighbour), `--staged` attribution matches the staged content even with unstaged edits present, and each changed line maps to its enclosing navigable definition (function/method/type, including Python/Rust methods) rather than a function-local. Per symbol it prints exact, un-truncated `references` counts (`reference_rows` / `referencing_files`, split production/test/unknown) and a capped `impact` caller summary with its own `truncated` flag; deleted symbols are listed separately, and ambiguous (multi-definition) names carry `definition_count` + a `definitions` list. Bounded by `--max-symbols` (default 40) and a `--max-impact` soft cap on total caller rows (default 500), with `--limit`/`--depth` per symbol and `--no-tests` passthrough. Impact and references are name-scoped (cymbal resolves by name), so counts for a name with several definitions may span them (reported as `definition_count`); `--resolve-scope` (`same` | `family` | `all`, default `family`) constrains cross-language resolution as on `trace`/`impact`, and the active scope is echoed as `resolve_scope` in frontmatter and JSON. Operates only on the current worktree; arbitrary commit ranges whose new side isn't the working tree are unsupported.
- **`index.ReferenceCountsWithScope`** — library API returning complete (un-truncated) name-scoped reference counts split by production/test/unknown file class, for `changed` and other callers.
- **`investigate` accepts `--stdin` for piped batch lookups** — `cymbal investigate` already took multiple symbol names as positional args; it now also reads newline-separated names from stdin (`--stdin`), matching `search` / `show` / `refs` / `impact` / `trace` / `impls`. This makes the standard pipe work — `cymbal outline svc.go -s --names | cymbal investigate --stdin` — and closes a gap where the SessionStart hook already advertised piped batching for `investigate`. Names from args and stdin are merged and deduped (first-seen order), with `#`-prefixed and blank lines skipped.
- **`impact` now reports exact reference metrics and completeness context** — alongside the (limit-capped) caller analysis, `impact` adds a `metrics` block: the exact, un-truncated count of references to the symbol (`reference_rows` / `referencing_files`, split production/test/unknown), so you get true reference breadth even when callers are truncated. JSON also gains `depth`, `limit`, `definition_count`, and — for ambiguous names — a `definitions` list of locations; lookup failures surface as `references_error` / `definition_count_error` rather than a misleading zero. When a name has more definitions than were requested, `definition_count` is shown in the header too. No categorical risk label is emitted — raw, inspectable metrics are surfaced instead. References are name-scoped (exact for uniquely-named symbols, a conflated over-count for colliding names) and count reference sites, a distinct and larger metric than the deduplicated caller count.

### Changed

- **BREAKING: single-symbol `trace --json` / `impact --json` now return the same object shape as multi-symbol** — previously a single symbol emitted a bare JSON array while multiple symbols emitted `{symbols, …, results}`. Both now emit the object form (`{symbols, …, resolve_scope, results: [{row, hit_symbols}]}`), so agent consumers parse one consistent shape regardless of symbol count. Scripts that parsed the top-level array must read `.results[].row` instead.

### Fixed

- **`--graph` no longer mislabels class-nested methods as external** — the graph builder's symbol metadata was restricted to top-level (`depth=0`) symbols, while `trace`/`impact` resolve against symbols at any depth. As a result, in class-based languages (Java, Python, TypeScript, …) a real method calling another method showed up in `trace --graph` / `impact --graph` as an `external` (stdlib/third-party) node with no resolved edge — even though `trace` text and `refs` correctly identified it. Graph metadata now covers all depths, so nested methods resolve as real nodes/edges. Go was largely unaffected (its functions/methods are top-level).
- **`--graph` keeps a name that's in scope under one definition but excluded under another** — when a name had several definitions, `--graph-scope` / `--exclude` were judged against a single arbitrary definition, so a node could be dropped even when an in-scope definition existed. Visibility now considers every definition of the name and displays an in-scope one.
- **OpenCode hook installs now target the plugin directory OpenCode actually loads** — user-scope `cymbal hook install opencode` now writes to `~/.config/opencode/plugins/cymbal-opencode.js` instead of the Windows-native `%APPDATA%\opencode\plugins` path that OpenCode 1.15.9 ignores. The installer also honors `OPENCODE_CONFIG_DIR` by writing to `$OPENCODE_CONFIG_DIR/plugins/cymbal-opencode.js`, matching OpenCode's custom config directory behavior.
- **OpenCode's managed plugin now loads on OpenCode 1.15.13** — the generated plugin exposes a single `CymbalPlugin` export instead of extra module exports that OpenCode tried to load as plugins, and it now nudges OpenCode's Bash, Grep, and Glob tools toward cymbal-first code navigation. Fixes [#63](https://github.com/1broseidon/cymbal/issues/63).

## [0.13.5] - 2026-05-19

### Fixed

- **`cymbal hook nudge` now fires on Claude Code's Grep, Glob, and Read tools** ([#47](https://github.com/1broseidon/cymbal/issues/47)) — the matcher previously only knew the Bash schema (`tool_input.command`), so Claude's dedicated code-search tools hit the hook and exited silently. The dispatcher now reads each tool's structured input (`pattern` + optional `glob`/`type` for Grep, `pattern` for Glob, `file_path` for Read) and emits a `cymbal search` / `cymbal ls` / `cymbal show` suggestion when the target is a code file. A non-code extension deny list (md, json, yaml, toml, log, csv, env, …) keeps the nudge quiet when the agent is reading data. All existing v0.13.3 / v0.13.4 gates (literal-text shape, regex signals, explicit file paths) still apply across every tool. Recommended `matcher` becomes `"Bash|Grep|Glob|Read"`.
- **Update notifications now refresh after multi-day staleness** ([#58](https://github.com/1broseidon/cymbal/issues/58)) — `GetStatus` honored the 6h failure backoff even for caches that were days stale, so a single failed live fetch followed by repeated runs could pin the user on whichever version was cached at the last successful check — indefinitely. The failure backoff is now capped at `checkTTL + failedRetryTT` (~30h), past which a live retry is always attempted. Worst-case staleness is now bounded.
- **Worktree integration tests now portable on Windows** — the `RepoCommonDir` / `EnumerateWorktrees` test fixtures created their seed file via `exec.Command("sh", "-c", ...)`, which silently failed on Windows runners and blocked the release pipeline for v0.13.3 and v0.13.4. Switched to `os.WriteFile`.

## [0.13.4] - 2026-05-19

### Added

- **Worktree federation for symbol lookup** ([#44](https://github.com/1broseidon/cymbal/issues/44)) — when cwd is inside a git worktree, `cymbal search` / `show` / `investigate` / `impact` / `trace` / `impls` / `refs` automatically include indexed sibling worktrees of the same logical repo, so symbols added in one worktree are visible from any other worktree's cwd. Results from non-current worktrees carry a `worktree` label (`[worktree:foo (feat/foo)]` in text output, `"worktree"` JSON field). Federation respects per-worktree DB boundaries — graph traversal (impact/trace/impls/refs) stays within whichever worktree owns the seed symbol, so no cross-branch graph leakage. Pass `--no-federate` to opt out, or set `--db` / `$CYMBAL_DB` to pin a single DB. Unindexed sibling worktrees are skipped with a one-line stderr note (run `cymbal index .` inside each to include them). Federation fan-out is capped at 32 worktrees.

## [0.13.3] - 2026-05-18

### Fixed

- **TS/TSX export signature precedence bug** — `extractSignature` had an operator-precedence bug at `parser/parser.go:2511` where `&&` bound tighter than `||`, so TSX and JavaScript callers silently bypassed the empty-signature guard. A function with no parameter list and a type_annotation could end up with a signature that was just the leading `:` return type. The dead `e.lang == "jsx"` arms at `:2475` and `:2511` are also removed (`.jsx` registers as `"javascript"`). Adds `TestFeatureTSXExportFunctionsRetainSignature` with a starts-with-colon bug-catcher.
- **`cymbal hook nudge` false positives on grep/rg calls that were already correct** — the PreToolUse nudge fired on string-value lookups (`grep '"jsx"'`), line-number searches in named files (`grep Foo parser.go`), and regex queries with `|` or `^…$` anchors, pushing agents to switch to `cymbal search` when they shouldn't. Three new gates close the false positives: literal-text shape (embedded quotes, whitespace, non-identifier punctuation), explicit file targets (`name.ext` shape in args), and single-char regex signals. The nudge template is also rewritten as advisory rather than declarative, giving agents an explicit "ignore this if your original tool was right" branch instead of an implicit correction.

## [0.13.2] - 2026-05-08

### Added

- **OpenCode plugins now surface update notices through native OS notifications** — when a newer cymbal version is available, the OpenCode plugin shows a platform-native notification (macOS Notification Center via `osascript`, Linux via `notify-send`, Windows via PowerShell) so users see updates regardless of TUI or Desktop mode. Respects `CYMBAL_NO_UPDATE_NOTIFIER` and cymbal's per-version notification throttle. ([#23](https://github.com/1broseidon/cymbal/issues/23))
- **New `cymbal hook notify` command** — emits a structured JSON payload with update availability, version, and install command for agent plugins that want to surface update notices outside hidden system context. Supports `--format=json|text` and `--update=cache|if-stale`.

### Changed

- **Bumped Go toolchain floor to 1.26.3** — resolves 10 stdlib vulnerabilities reported by `govulncheck`, including callable traces in `net` and `net/http` reached from the update notifier. CI uses `go-version-file: go.mod`; local builds with Go 1.21+ auto-fetch the new toolchain. ([#54](https://github.com/1broseidon/cymbal/pull/54))

### Fixed

- **`cymbal investigate` no longer leaks references across languages** — when a name resolves to a single symbol, refs and transitive impact are filtered to the resolved symbol's language, so investigating a Go `App` struct in a polyglot repo no longer returns call sites from a TSX function with the same name. `cymbal refs` keeps its documented best-effort name-only behavior.
- **`.tsx` files are now parsed with the TSX grammar** — anonymous arrow functions inside JSX props (`onClick={async () => ...}`) were being indexed as phantom `method async` symbols because the plain TypeScript grammar can't see JSX boundaries. `.tsx` is now its own language entry using `tree-sitter-typescript`'s TSX grammar; `.ts`/`.mts`/`.cts` continue to use the TypeScript grammar.
- **Swift field and property accesses now record references** — `cymbal refs <fieldName>` previously returned zero hits because `extractRefSwift` only handled call expressions and named type uses. Member access through `navigation_expression` (e.g. `self.field`, `field.method()`, `self.a.b = x`) now produces refs. `cymbal refs` is still best-effort and name-only.
- **TypeScript `export function` declarations now retain their signature** — exported functions and `export const fn = (x) => …` arrow forms were emitting an empty `signature` field because signature extraction looked for parameters on the outer wrapper node. The extractor now descends through `export_statement` and `lexical_declaration` wrappers before reading parameters and return type.
- **Swift symbol ranges anchor at the keyword, not at preceding attributes** — protocols / classes / functions decorated with `@MainActor`, `@objc`, `public`, etc. previously had their start line absorbed into the leading attributes block, so `cymbal show` and `cymbal outline` reported a range one line above the actual `protocol` / `class` / `func` keyword.

## [0.13.1] - 2026-05-06

### Changed

- **Migrated from smacker to the official tree-sitter Go bindings** — cymbal now uses `github.com/tree-sitter/go-tree-sitter` and official grammar modules, with parser/tree lifetimes closed explicitly and symbol extraction updated for the official node and position APIs. ([#50](https://github.com/1broseidon/cymbal/pull/50))
- **Vendored grammar packaging is now safe for Go library consumers** — Dart, Elixir, and Swift grammars live under `internal/tsgrammars` with upstream metadata, avoiding non-propagating `replace` directives for downstream `go get` users.
- **Path filtering is shared across commands and indexing** — include/exclude matching now uses `internal/pathmatch` with normalized slash paths and recursive `**` glob support.

### Fixed

- **Generated tree-sitter parser tables are skipped during indexing** — the walker ignores vendored `internal/tsgrammars/**/src/parser*.c` files so initial indexing does not spend time parsing generated grammar sources.
- **Release tests now pass on Windows for the official tree-sitter release line** — CLI JSON path assertions use platform-native separators, and index facade tests close cached SQLite stores before temporary database cleanup.

## [0.12.5] - 2026-05-06

### Fixed

- **Release tests now pass on macOS arm64 runners** — repository and file paths are canonicalized at the index, outline, and diff boundaries, so macOS `/var/...` and `/private/var/...` temp-directory spellings use the same per-repo database and git-relative diff paths.
- **Release tests now pass on Windows runners** — CLI path assertions now compare canonical repository roots, and facade tests close cached SQLite stores before temporary database cleanup so Windows can remove test DB files cleanly.
- **OpenCode project-scope tests no longer depend on the developer's user config** — tests now isolate config roots, and the managed plugin symlink guard still rejects symlinks inside the OpenCode plugin path without rejecting normal platform-level aliases like macOS `/var -> /private/var`.
- **Makefile builds now embed the requested version** — `make build VERSION=vX.Y.Z` now passes `$(VERSION)` through ldflags instead of the stale hardcoded `v0.12.1` value.

## [0.12.2] - 2026-05-02

### Added

- **Regression coverage now reaches the 80% product target** — coverage excludes the internal `bench/` evaluation harness from the product denominator and now covers parser/walker behavior, command-facing workflows, public index facade APIs, diff output, and update-notifier state transitions. `CGO_CFLAGS="-DSQLITE_ENABLE_FTS5" make test-coverage` reports 80%+ total product coverage.
- **Codecov now uses the same product coverage denominator as CI** — CI converts Go's block coverprofile into LCOV line hits before upload, `codecov.yml` ignores the internal bench harness plus non-executable test, entrypoint, type, and registry files, and command entrypoint regression tests keep Codecov's line-oriented calculation above the threshold.
- **OpenCode now has a first-class installer path** — `cymbal hook install opencode` installs a cymbal-managed OpenCode plugin in the documented plugin directory for user or project scope, making OpenCode the main supported cymbal integration path instead of relying on `AGENTS.md` bootstrap text. The managed plugin refreshes guidance through `cymbal hook remind --update=if-stale`, so update guidance stays fresh automatically while cymbal still never self-updates by default.

### Fixed

- **Elixir and Scala parser coverage exposed real extraction gaps** — Elixir function/macro symbols now use the callable name instead of including arguments, and Scala now has dedicated symbol/ref extraction for classes, traits, objects, methods, fields, and call expressions.
- **Agent reminder text leads with the Grep/Glob/Read tools Claude Code actually routes through** — the `cymbal hook remind` trailing line previously compared cymbal to `rg`/`grep`/`find`/`fd`, but Claude Code's system prompt directs the model away from shelling out to those tools. The reminder now leads with Grep/Glob/Read and keeps shell tools in parens for shell-style agents (Cursor, Aider, Cline, etc.). Fixes [#46](https://github.com/1broseidon/cymbal/issues/46).
- **`cymbal` no longer dumps full Usage text on every RunE error** — Cobra's default behavior printed the entire help block whenever a command returned an error (e.g. `cymbal search` with no matches), drowning the real error and confusing AI agents that re-read it as a hint to retry. The root command now sets `SilenceUsage`, so the error message itself still prints but the Usage/Flags block stays out of the way. `--help` and unknown-flag paths continue to show Usage as expected.

## [0.12.1] - 2026-04-23

### Added

- **`cymbal search` accepts batched symbols and rg-style path operands** — `cymbal search Foo Bar` now searches each symbol independently instead of joining the words into one query, and `--stdin` works for newline-separated symbol batches. `cymbal search <query> [path ...]` also treats trailing files, directories, and globs as `--path` filters, so scoped text searches like `cymbal search --text 'os\.WriteFile\(' tools/file.go tools/patch.go` work without translating the command shape. `--file` is accepted as an alias for `--path`, and agent hook guidance now distinguishes symbol navigation from literal/regex text search.

### Fixed

- **Agent reminders can refresh stale update status** — `cymbal hook remind --update=if-stale` keeps the default cache-only behavior unless explicitly requested, then performs a bounded live update check only when the cache is stale or missing. Claude Code installs now use the stale-aware reminder command, and Opencode docs now describe the bootstrap as best effort with Windows path guidance. Fixes [#40](https://github.com/1broseidon/cymbal/issues/40).
- **SQLite WAL files are checkpointed on close** — `Store.Close` now runs `PRAGMA wal_checkpoint(TRUNCATE)` before releasing the database handle, so committed index rows are folded back into the main `index.db` artifact at process exit. This makes DBs created on Windows less likely to appear empty when later read from WSL through `/mnt/c/...`. Fixes [#16](https://github.com/1broseidon/cymbal/issues/16).
- **Python private functions are indexed again** — underscore-prefixed Python functions such as `_parse_token` and `__helper` are no longer silently dropped from the symbol index. This restores `search`, `outline`, `show`, `refs`, `trace`, `impact`, and `investigate` coverage for Python codebases that keep most implementation logic behind module-private helper functions. Fixes [#41](https://github.com/1broseidon/cymbal/issues/41).

## [0.12.0] - 2026-04-22

### Added

- **Visual graph output for relationship commands.** `trace`, `impact`, `importers`, and `impls` can now render Mermaid (TTY default), DOT, or JSON graphs directly from the existing verbs.
  ```bash
  cymbal trace <symbol> --graph
  cymbal impact <symbol> --graph
  cymbal importers <file> --graph
  cymbal impls <symbol> --graph
  ```
  - **Shared Graph Flags:**
    - `--graph` — triggers graph mode instead of standard text output.
    - `--graph-format mermaid|dot|json` — overrides the format.
    - `--graph-limit N` — caps output at the top-N most-connected nodes (preserving roots and adding a `_truncated` sentinel).
    - `--include-unresolved` — visualizes external/unindexed relationships (like stdlib imports or conformance to unindexed protocols) as dashed nodes, prefixed with `ext:`.

- **Tightened rendering UX:**
  - Mermaid output automatically caps at 500 nodes to prevent UI rendering lockups, truncating by degree severity and alerting via stderr. You can use `--graph-limit` to dial this in manually.
  - `impact --graph` defaults to a depth of `1` (rather than `impact`'s normal text default of `2`), significantly improving visual readability on hot functions. You can still explicitly pass `--depth 2` to override.

### Fixed

- **Repo boundaries are now enforced for direct file reads and indexing.** `cymbal show <file>` now resolves symlinks, refuses paths outside the indexed repository, and rejects `.git` reads instead of opening arbitrary local files. The walker also skips symlinked files entirely, so a repo can no longer smuggle external source into the index via `foo.go -> /private/path`.
- **JIT freshness now catches normal in-place edits again.** The old directory-mtime shortcut could miss ordinary file saves and return stale `search` / `show` / `refs` / `trace` results until some later directory-level change happened. `EnsureFresh` now falls back to the existing file-level incremental path, so ordinary edits, touches, and deletions refresh correctly.
- **Text search now respects global limits without racing.** The pure-Go fallback had a shared-slice race and only weakly enforced `--limit`; the ripgrep path buffered all stdout in memory. `TextSearch` now cancels promptly once the global limit is reached, and the `rg` fast path streams matches instead of slurping the whole result set first.
- **Frontmatter, cache files, and settings writes are safer for agent workflows.** Frontmatter metadata now quotes unsafe scalar values instead of interpolating raw newlines/control characters, update-check state no longer persists arbitrary cached update commands, index/update-cache files are created with private permissions, and JSON settings/cache writes now use temp-file + rename semantics.
- **Long-line and cache-path edge cases are handled correctly.** File-reading paths now raise the scanner buffer so minified/generated single-line files do not fail with `token too long`, and `cymbal ls --repos` now scans the actual cache root (including `CYMBAL_CACHE_DIR`) rather than the stale legacy `~/.cymbal/repos/...` location.

## [0.11.8] - 2026-04-22

### Added

- **Cached update notifications with install-specific guidance** — cymbal now checks the latest GitHub release on a throttled cache, then shows a small passive notice on interactive non-JSON commands when a newer version is available. The suggested upgrade command is tailored to how cymbal was installed (`brew upgrade 1broseidon/tap/cymbal`, rerun the PowerShell installer, `docker pull`, `go install`, or the releases page), with environment overrides for custom setups via `CYMBAL_INSTALL_METHOD` and `CYMBAL_UPDATE_COMMAND`. Passive notices can be disabled entirely with `CYMBAL_NO_UPDATE_NOTIFIER=1`.
- **Update status in `cymbal version` and agent reminders** — `cymbal version` now includes cached release status in human and JSON output, and `cymbal hook remind` appends the exact update command when the cache already knows a newer release exists. Reminder output stays cache-only, so agent session startup does not trigger extra network checks; agents that can run shell commands are instructed to run the suggested update command immediately, otherwise to tell the user what to run.

### Fixed

- **GitHub releases now publish changelog notes automatically.** The tag workflow now checks out the tagged source, extracts the matching `## [X.Y.Z]` section from `CHANGELOG.md`, and uses it as the GitHub Release body. Releases now fail fast if the changelog entry for the tag is missing, which makes release notes part of the tag workflow instead of a manual post-step.
- **Update-notifier cache now has a cross-platform override.** `updatecheck.cymbalDir()` honors a new `CYMBAL_CACHE_DIR` environment variable before falling back to `os.UserCacheDir()` / the home directory. This unblocks reminder tests on macOS (where `os.UserCacheDir()` returns `~/Library/Caches` regardless of `XDG_CACHE_HOME`) and gives users a way to relocate the update-check cache on custom installs.

## [0.11.6] - 2026-04-20

### Fixed

- **Claude Code `PreToolUse` nudge hook no longer fails JSON validation.** The `claude-code` output shape emitted the deprecated top-level `decision` + `systemMessage` fields, which Claude Code's current schema rejects with `Hook JSON output validation failed — (root): Invalid input`. Nudge now emits `hookSpecificOutput.{hookEventName,permissionDecision,permissionDecisionReason,additionalContext}` per the current hooks schema, and the suggestion is injected as `additionalContext` (visible to the model) rather than `systemMessage` (user-facing warning only). The `remind` hook's `claude-code` format got the same treatment for `SessionStart`. Generic `json` format (`{"systemMessage":"..."}`) is unchanged for non–Claude Code agents.

## [0.11.5] - 2026-04-20

### Fixed

- **Lua function/method `start_line` now points at the `function` keyword**, not the preceding whitespace. tree-sitter-lua (smacker fork) folds leading whitespace from the previous statement into the next `function_statement` node, so `node.StartPoint().Row` was landing 1–3 lines early. The parser now anchors Lua function/method start lines to the name node, which matches what users `grep` for. Caught by running `./bench check` on the newly-added lazy.nvim corpus entry — `cymbal show headless` pointed at the correct line, but `search`'s reported line diverged from the file.

### Added

- **Four new bench corpus entries** for the languages that gained dedicated coverage in 0.11.4 — `dapper` (C#), `monolog` (PHP), `lazy.nvim` (Lua), and `nvm` (Bash). Pinned to tagged refs for reproducibility. Each repo supplies 1–3 canonical symbols plus a footgun scenario (common method name, stdlib collision, or cross-file name reuse) to exercise ranking and grep-style noise avoidance. Full suite still reports zero accuracy failures and no regressions vs baseline.

## [0.11.4] - 2026-04-20

### Fixed

- **C# `using` extraction now uses AST fields instead of text trimming** (follow-up to [#35](https://github.com/1broseidon/cymbal/pull/35); Codex review P1). The previous implementation stripped `"using"` / `"static"` prefixes from the directive's raw text, which produced malformed paths on `global using System.Text;` (→ `"global System.Text"`) and `using Alias = System.IO.Path;` (→ `"Alias = System.IO.Path"`). The extractor now walks `using_directive` / `global_using_directive` children, detects the alias form via a trailing `=`, and returns the real `qualified_name` / `identifier` target. Tests added for both shapes, plus a negative assertion that the old malformed outputs never appear.
- **PHP `use` extraction now handles grouped and comma-separated imports.** Previously only the first clause of `use Foo\Bar, Baz\Qux;` was emitted, and group form `use My\{A, B as C, D};` / `use function Foo\helper;` / `use const Foo\MAX;` produced nothing at all. The extractor now appends one `Import` per resolved path (prefixing group leaves with their common namespace) and relies on `phpUseClausePath` to strip `as Alias` suffixes. Tests cover all three shapes.
- **PHP `new \Fully\Qualified\Name()` refs now resolve to the leaf name.** `extractCallName` strips `.` separators but PHP uses `\` for namespaces, so the previous ref was emitted as `"\\Fully\\Qualified\\Name"`. It now collapses to `"Name"` so downstream commands (`refs`, `impact`) match the same symbol.

### Added

- **Dedicated parser coverage for C#, PHP, Lua, and Bash** (part of [#22](https://github.com/1broseidon/cymbal/issues/22)) — these four languages were parseable by tree-sitter but still falling through to generic symbol extraction, which left them with missing kinds and empty import/reference graphs. Each now has proper `classify` / `extractImport` / `extractRef` paths:
  - **C#** — `namespace`, `class`, `struct`, `interface`, `enum`, `record`, `delegate`, `method`, `constructor`, `destructor`, `property`, `field`; `using` / `using static` imports; `invocation_expression` and `object_creation_expression` refs.
  - **PHP** — `namespace`, `class`, `interface`, `trait`, `enum`, `function`, `method`, `const_element`, `enum_case`; `namespace_use_declaration` imports; `function_call_expression`, `member_call_expression`, `scoped_call_expression`, `nullsafe_member_call_expression`, and `object_creation_expression` refs.
  - **Lua** — `function` / `method` symbols from `function_statement` (including `M.foo` and `M:new` forms); `require("x")` / `require "x"` / `require 'x'` imports; call refs for flat `util.debug(...)` / `M:new(...)` shapes.
  - **Bash** — `function` symbols from `function_definition`; `source x.sh` / `. x.sh` imports; command-invocation refs with a small ignore list for control-flow builtins (`if`/`for`/`set`/`local`/etc.) so real call signal isn't drowned by keywords.

  This directly improves `cymbal refs`, `cymbal depends` (PR #18), and `cymbal dead` (PR #17) accuracy on these languages. YAML is intentionally left in the generic path — its semantic model (no functions, no imports, no calls) doesn't fit cymbal's indexed shape. Swift, which was listed in #22, already had dedicated coverage before this change.

- **`cymbal refs --stdin`** — `refs` now accepts newline-separated symbol names on stdin, matching `show` / `impact` / `trace` / `impls`. This finishes the documented pipe idiom (`cymbal outline big.go -s --names | cymbal refs --stdin`) that was previously rejected as `unknown flag: --stdin`.

## [0.11.3] - 2026-04-20

### Added

- **`cymbal version` and `--version`** (fixes [#26](https://github.com/1broseidon/cymbal/issues/26)) — print the binary version, commit, build date, and Go toolchain. Release builds embed the tag, commit, and timestamp via `-ldflags`; `go install`-style builds fall back to `debug.ReadBuildInfo()` so module version and VCS stamp still surface. JSON mode is available via `--json`.
- **`cymbal outline --names`** (fixes [#28](https://github.com/1broseidon/cymbal/issues/28)) — emit one deduplicated symbol name per line. This flag was already documented in the `impact`/`trace`/`show` help text and earlier CHANGELOG entries for pipe-driven multi-symbol workflows (`cymbal outline big.go -s --names | cymbal show --stdin`), but the flag itself had never been wired up.
- **Example Agent Skill for cymbal** (fixes [#23](https://github.com/1broseidon/cymbal/issues/23)) — added `examples/skills/cymbal/{SKILL.md,README.md}` as a ready-to-install skill for Claude Code and other runtimes that read the same format. The skill encodes the “use cymbal first” rule, a command decision tree, path-filter / stdin / JSON usage, and field-manual guidance (pivot rule, stop rules, anti-patterns, real constraints) so the behavior survives long-context drift better than a one-off prompt.

### Fixed

- **`cymbal trace --help` example shorthand** — corrected the help text to stop implying a nonexistent `--depth` shorthand. `-d` is the global DB flag; depth remains long-form only.

### Changed

- **PR body validation is now proportional to PR size** — trivial PRs (small diffs or docs/trivial/dependencies labels) skip the checklist gate, larger PRs require only a real `## Summary`, and unchecked checklist boxes are surfaced as warnings instead of hard failures. This removes boilerplate friction for one-line fixes while still preserving signal on larger changes.

## [0.11.2] - 2026-04-18

### Changed

- **`cymbal hook install claude-code` wires the reminder to `SessionStart` instead of `UserPromptSubmit`** — the reminder now injects once per session (its intended purpose, per `cymbal hook remind --help`) rather than on every user prompt. Users saw the ~730-byte primer re-injected every turn, paying thousands of tokens over a long session for content that only changes meaning at session boundaries. `SessionStart` primes the agent once and stays out of the way after.
- **Re-running the installer migrates pre-0.11.2 installs automatically** — `mergeClaudeHooks` now strips any prior cymbal-marked entries (including old `UserPromptSubmit` ones) before adding the new `SessionStart` entry. Unrelated hooks in either location are preserved via the marker-based filter.

### Fixed

- **`cymbal impls` on Rust** — `impl Trait for Type { }` edges now resolve the implementer name instead of returning `(anonymous)`, and `cymbal impls --of Type` now walks through separate `impl` blocks to find conformances. Previously the SQL that resolves the owning symbol of an implements-ref excluded Rust's `impl` kind, so `cymbal impls Error` in mini-redis returned `(anonymous) (anonymous)` and `cymbal impls --of Frame` returned no edges at all.
- **`cymbal impls --of <outer>` no longer over-reports conformances from nested types** — in Swift (and any language where types nest), a big outer class like Alamofire's `Session` was attributing conformances of nested private types (e.g. `struct RequestConvertible: URLRequestConvertible`) to the outer. `--of Session` now correctly returns only the outer's direct conformances (just `Sendable`), matching `FindImplementors`' existing smallest-enclosing-symbol logic.
- **Rust `impl Foo<T>` blocks now index under the bare name `Foo`** — the parser previously stored the generic form verbatim (`impl Foo<T, U>`), so `cymbal impls --of Foo` missed blocks with generic parameters. Stripping generics at classification time means ripgrep's `impl Sink for JSONSink<'p, 's, M, W>` now correctly resolves under `JSONSink`.

### Changed

- **Stricter bench ground truth** — added trait-impls cases for ripgrep (`Sink` with 9 implementors across 3 crates including blanket impls on `&mut S` and `Box<S>`; `Matcher` with 3 same-named `RegexMatcher` types across pcre2/regex/testutils; `JSONSink` inverse `--of` direction). Pushed total ground-truth checks from 59 to 61; cymbal passes all 61. Also tightened existing `JSONSink` and `SearchWorker` search expectations to include their bare-named `impl` blocks.
- **Bench internals refactored** — `executeBench`, `generateReport`, and `tunedGrepScore` split into per-phase / per-section / per-concern helpers. All three dropped from 32–39 cyclomatic complexity to single-digit (under the repo's pre-commit threshold of 30).

## [0.11.0] - 2026-04-18

### Added

- **`cymbal impls <symbol>`** — find types that implement / conform to / extend a protocol, interface, trait, or base class. Language-agnostic: Swift protocol conformance, Go interface embedding, Java/C#/Kotlin/TypeScript implements clauses, Scala extends/with, Rust `impl Trait for Type`, Dart interfaces/mixins, Python base classes, Ruby `include`/`extend`/`<`, PHP implements, and C++ base classes all register as implements-kind refs. External framework targets (e.g. `LiveActivityIntent` from ActivityKit) are stored by name and returned with `resolved=false`. Supports `--of <type>` for the inverse direction ("what does this type implement?"), `--resolved` / `--unresolved` filters, plus the standard `--lang`, `--path`, `--exclude`, `--json` flags.
- **Implements / Implementors sections in `investigate` and `context`** — when a symbol is a type-like kind (class, struct, interface, protocol, trait, enum, record, object, mixin, actor, extension), the output now includes who implements it and what it implements. External vs. local targets are marked inline.
- **Typed refs** — refs now carry a `Kind` field (`call`, `implements`, `use`). This is the foundation for the implements graph and for trace noise reduction.
- **Multi-symbol invocation for `show`, `impls`, `impact`, `trace`** — every symbol-taking command now accepts N names in a single turn. Human output groups results under `═══ <name> ═══` headers; JSON mode returns a map keyed by the requested name. For `impact` and `trace`, identical call sites are deduplicated across inputs and each surviving row carries a `hit_symbols` attribution list (rendered inline as `[sym1,sym2]`, returned as structured data in JSON). Per-symbol "not found" is a warning, not a hard failure — agents get partial results back.
- **`--stdin` flag on `show`, `impls`, `impact`, `trace`** — read newline-separated symbol names from stdin, so `cymbal outline big.go -s --names | cymbal show --stdin` works cleanly. Comment lines (`#`) and blanks are skipped; positional args and stdin input are merged and deduplicated in first-seen order.
- **`cymbal hook` — agent integration hooks** (fixes [#23](https://github.com/1broseidon/cymbal/issues/23)). Two small, agent-agnostic subcommands that keep coding agents using cymbal instead of sliding back to raw `grep`/`find` as context grows:
  - `cymbal hook nudge` reads a would-be shell command (from argv or a Claude Code-style JSON payload on stdin) and, if it looks like a code search on source-like input, emits a short suggestion for the cymbal equivalent. Never blocks. Output formats: `claude-code` (default JSON for `PreToolUse`), `text` (stderr), `json` (generic). Detection is deliberately narrow: `rg`/`grep`/`egrep`/`fgrep`/`ack`/`ag`/`find -name`/`fd`, skipping short queries, heavy regexes, and non-source globs to avoid false-positive nagging.
  - `cymbal hook remind` prints a tone-calibrated reminder block an agent can inject at session start or on demand. Formats: `text`, `json`, `claude-code`.
  - `cymbal hook install claude-code` / `uninstall claude-code` — one-liner installer for Claude Code. Merges `PreToolUse` (matcher=Bash) + `UserPromptSubmit` entries into `~/.claude/settings.json` with `--scope user|project` and `--dry-run`. Idempotent, marker-tagged, preserves unrelated user config.
  - For other agents (Cursor, Windsurf, aider, Cline, Continue, Zed, Codex/OpenAI Agents SDK, generic shell), see [`docs/AGENT_HOOKS.md`](https://github.com/1broseidon/cymbal/blob/main/docs/AGENT_HOOKS.md) — the two subcommands are the whole surface and each integration is one or two lines of rules-file or config-file glue.

### Changed

- **`cymbal trace` defaults to call-only edges** — previously `trace` surfaced every identifier seen inside a symbol's line range, which made Swift output noisy with type annotations (`UUID`, `Date`, `Sendable`, `@escaping`, etc.) that weren't actually callees. Trace now filters to `kind='call'` by default. Use `--kinds call,use` (or `--kinds call,use,implements`) to opt back into the wider behavior.
- **`symbols.Ref.Kind`** — new field on the public `symbols.Ref` type. Empty is treated as `use` by the store, so older callers keep working without changes.
- **`--limit` on `impls`, `impact`, `trace`** — now documented as per-symbol, not a total cap across a multi-symbol call. Single-symbol behavior is unchanged.

### Migration

- **`refs.kind` column added via `ALTER TABLE`** — existing databases are migrated automatically on first open; no action needed. Re-index (`cymbal index`) once to populate `kind` values for existing rows. Until you do, new commands (`impls`, investigate/context implements sections) will be empty while `trace` will correctly filter to the new default.
- **`index.FindTrace` signature is now variadic** — `FindTrace(db, name, depth, limit, kinds...)`. Existing calls without `kinds` keep working and get the new call-only default.
- **Single-symbol output is unchanged** — all multi-symbol rendering (banners, `symbols:` frontmatter, `hit_symbols` attribution, JSON map shape) only activates when more than one name is passed or `--stdin` is set.

## [0.10.1] - 2026-04-17

### Fixed

- **Swift references, impact, and trace now work** — Swift files were parsed for symbols but had no reference-extraction dispatch, so `refs`, `impact`, and `trace` always returned empty on Swift code. The new `extractRefSwift` emits refs for call expressions (including `x.y.z()` navigation-expression callees) and named type usages (`FeedingStore`, `BabyTrackingService`, `Formatter`, etc.) across annotations, inheritance clauses, generics, parameters, and return types.
- **Swift declaration classification is now accurate** — tree-sitter-swift collapses `struct`, `class`, `enum`, `extension`, and `actor` into shared declaration node families. cymbal now disambiguates these by inspecting the leading keyword, so outlines and search results correctly label Swift declarations instead of misclassifying them as generic `class` nodes.
- **Swift `actor` declarations are recognized explicitly** — actor types now surface as `actor` symbols instead of falling back to `class`, and members nested inside actor bodies keep the correct parent symbol.
- **`search -i` / `--ignore-case` now implies `--exact`** — case-insensitive symbol search now matches the CLI UX and changelog docs: `-i` upgrades symbol lookup to an exact case-insensitive match, while `--text -i` remains unsupported.

### Added

- **`search -i` / `--ignore-case`** — case-insensitive exact match for symbol search. `-i` now implies `--exact`, and remains unsupported with `--text`. Backed by a `COLLATE NOCASE` predicate; leaves FTS5 prefix/fuzzy search (already case-insensitive) untouched. Exposed on `index.SearchQuery` as `IgnoreCase`.
- **Swift feature coverage tests** — parser and store tests now cover Swift declaration classification, actor members, Swift reference extraction, and case-insensitive exact search behavior.

## [0.10.0] - 2026-04-15

### Highlights

**Canonical ranking** — `search` and `show` now return the most relevant definition first, not whatever SQLite happened to store first. A `SymbolScore` ranker penalises test, playground, docs, vendor, generated-code, and mirror-tree paths while boosting well-known source roots. Before: `show createServer` in Vite opened a playground copy. After: the real implementation ranks #1 across all benchmark repos (100% canonical @1, 1.00 MRR).

**Faster freshness checks** — `EnsureFresh` now checks directory mtimes before doing a full file walk. If nothing changed since the last index, the check completes in microseconds instead of hashing every file (~500 dir stats on a 10k-file repo instead of ~10k file hashes).

**Process-scoped DB** — all queries in a single command invocation share one SQLite connection instead of opening and closing it per function call. `investigate` went from 5+ DB opens to 1.

### Added

- **`--path` and `--exclude` glob filters** on `search`, `refs`, and `show` — scope results to specific directories or exclude test/vendor/generated paths. Composable with `--kind`, `--lang`, `--exact`.
- **`show --all`** — emit every matched definition, not just the top-ranked one. Useful when the agent needs to see all overloads or cross-module variants.
- **`refs --file <fragment>`** — restrict reference results to files whose path contains the given fragment. Useful for scoping `refs Context` to files that actually import `context.go`.
- **Structured alternatives in JSON** — `show` JSON responses include `match_count` and `also: []SymbolResult`; `context` JSON responses include `match_count` and `matches: []SymbolResult`. Agents can follow up on alternatives without string-parsing frontmatter.
- **`search --text` delegates to `rg`** — when ripgrep is on `PATH`, text search shells out to `rg` for full SIMD/mmap speed. Falls back to the pure-Go implementation when `rg` is absent.
- **Generated code ranking penalties** — symbols in `.pb.go`, `_generated.go`, `_gen.go`, `.gen.ts`, `_pb2.py`, `__generated__`, `.g.dart`, `/generated/`, `/gen/` paths are ranked below hand-written code.
- **Ground-truth precision/recall benchmark** — the bench harness validates cymbal output against curated expected-definition and expected-reference sets per symbol across 7 corpus repos (43 checks, 100% pass rate).
- **Canonical ranking hard-mode benchmark** — measures search@1 accuracy, MRR, and show-exactness against 9 hand-picked disambiguation cases with a tuned-grep baseline for fair comparison.
- **Grep footgun benchmark** — explicit test cases proving cymbal's advantage on common names (e.g. `Context`: 915 grep hits → 5 cymbal results; `FastAPI`: 11k → 8).

### Fixed

- **`context` no longer errors on ambiguous symbols** — ranks all candidates and picks the top result instead of returning `AmbiguousError`. Output includes `matches: N` metadata so agents know alternatives exist.
- **Ranking before SQL LIMIT** — search over-fetches a wider candidate window, applies canonical ranking, then truncates. Canonical definitions are never silently dropped by DB row order. Exact-match queries fetch all rows (candidate set is inherently bounded); FTS queries over-fetch `min(limit×5, 500)` rows and rank within tier boundaries (exact > prefix > fuzzy).
- **Improved signature extraction** — `extractSignature` now captures `return_type` nodes for Go, Python, Rust, and TypeScript/JavaScript. Python signatures show `-> ReturnType`.

### Breaking (library API)

- **`index.SymbolContext` no longer returns `*AmbiguousError`** — it ranks all candidates and returns the top match. Callers that checked for `AmbiguousError` should instead inspect `ContextResult.MatchCount` and `ContextResult.Matches`.

### Changed

- **Process-scoped store pool** — all public index functions share a cached `*Store` per `dbPath` via `openCached`. `CloseAll()` is deferred in `main.go` so handles flush on both success and error paths.
- **EnsureFresh directory-mtime fast path** — records `last_index_ns` after each index run. On subsequent commands, walks only directories (skipping `.git`, `node_modules`, `vendor`, etc.) and checks mtimes. If no directory is newer, skips the full file-walk entirely.
- **DRY output rendering** — extracted shared `renderJSONOrFrontmatter` into `cmd/render.go`, deduplicating the json-or-frontmatter pattern across 6 commands.
- **Benchmark corpus enriched** — all 7 corpus repos carry tier/complexity/tags metadata, full ground-truth specs, and 9 canonical disambiguation cases with prefer/avoid path annotations.

## [0.9.3] - 2025-04-14

### Added

- **Unified language registry** — added a new `lang` package as the single source of truth for language names, file extensions, special filenames, and tree-sitter grammar availability.
- **Broader file recognition** — cymbal now recognizes additional source/config variants during file classification, including `.mjs`, `.cjs`, `.mts`, `.cts`, `.pyw`, `.cxx`, `.hxx`, `.hh`, `.kts`, `.rake`, `.gemspec`, `.sc`, and `.tfvars`.
- **Recognition for non-parseable file types** — cymbal can now classify additional file types for CLI/path heuristics even when they are not indexed, including `Dockerfile`, `Makefile`, `Jenkinsfile`, `CMakeLists.txt`, JSON, TOML, Markdown, SQL, Vue, Svelte, Zig, Erlang, Haskell, OCaml, R, and Perl.

### Changed

- **Shared language resolution across indexing and parsing** — `walker`, `parser`, and `index` now all use the same registry-backed language lookup and parseable-language filtering, reducing drift between file discovery and parser support.
- **Recognized vs parseable languages are now explicit** — indexing walks the parseable subset, while file classification can still identify recognized-but-non-indexable file types.

### Docs

- Updated README agent-integration guidance to reference `AGENTS.md` instead of `agent.md`.

## [0.9.2] - 2026-04-13

### Fixed

- **Go composite literal & JS/TS `new` expression ref extraction** — `refs`, `trace`, `impact`, and `investigate` now detect references from Go composite literals (`Config{}`, `http.Client{}`, `map[K]V{}`, `[]T{}`, `[N]T{}`), including qualified types (`pkg.Type`), and from JavaScript/TypeScript `new` expressions (`new Foo()`, `new pkg.Bar()`) (PR #14).

## [0.9.1] - 2026-04-11

### Added

- **C/C++ call-site reference extraction** — `refs`, `trace`, `impact`, and `investigate` now return call-graph data for C and C++ files. Includes normalization for dot, arrow (`->`), and scope-resolution (`::`) separators, plus C++ template call stripping (`std::max<int>` → `max`) (PR #12, @Phototonic).

### Changed

- **Library usage guide** — added `docs/library.md` and a README section covering how to import cymbal as a Go library.
- **Test helper dedup** — extracted shared `debugParseResult` helper from duplicated closures in C/C++ feature tests.

## [0.9.0] - 2026-04-09

### Changed

- **Library-ready package layout** — moved all four `internal/` packages to top-level importable packages: `symbols/`, `parser/`, `index/`, `walker/`. External Go projects can now import cymbal as a library (e.g., `import "github.com/1broseidon/cymbal/index"`). The CLI (`cmd/`) continues to work unchanged. This is a **breaking change** for any code that imported `internal/` paths directly (which was not possible for external consumers, but affects forks).

### Added

- **MIT license file**.
- **README badges** — GitHub stars, Go Reference, Go Report Card, latest release.

## [0.8.8] - 2026-04-08

### Added

- **Multi-language benchmark corpus and regression detection** for the bench harness.

### Removed

- **Deprecated unused LLM summarization feature** — removed `--summarize`, `--backend`, and `--model` flags from `cymbal index`. The feature was underdeveloped (summaries only surfaced in `outline`, not in `search`, `investigate`, or other commands) and added significant indexing latency for minimal value. Removed upstream dependency on `oneagent`.

## [0.8.7] - 2026-04-07

### Added

- **Salesforce Apex language support** — classes, methods, fields, constructors, interfaces, and enums via `classifyJavaLike` reuse (PR #6, @lynxbat).
- **Dart language support** — classes, enums, mixins, extensions, type aliases, functions, methods, getters, setters, constructors, imports, and refs (PR #11, @Phototonic).

### Fixed

- **investigate member bleed across files** — `investigate` no longer mixes members from different symbols that share the same parent name across files or languages. Member lookup is now scoped to the resolved symbol's file. Fixes #9.

## [0.8.6] - 2026-04-06

### Added

- **Elixir language support** — modules (`defmodule`), functions (`def`/`defp`), macros (`defmacro`), protocols (`defprotocol`), imports (`alias`/`import`/`use`/`require`), and cross-module refs.
- **HCL/Terraform language support** — resources, variables, outputs, data sources, modules, providers, and locals blocks with synthesized names (e.g., `aws_instance.web`).
- **Protobuf language support** — messages, enums, services, RPCs, and proto imports.
- **Kotlin language support** — proper symbol extraction for classes, interfaces, objects, enums, methods, and companion objects (merged PR #7).
- **CI workflows** — build, lint, test, security (`govulncheck`), and dependency review checks on PRs and main branch.
- **PR template** — required structure with summary, testing checklist, security notes, and rollout risk.
- **PR body validation** — CI check that enforces template usage and completed checklist items on non-draft PRs.

### Changed

- **Go version** — bumped from 1.25.7 to 1.25.8 to resolve stdlib vulnerability flagged by new security check.
- **Makefile** — added `build-check`, `vulncheck`, and `ci` targets.

## [0.8.5] - 2026-04-05

### Changed

- **Smart truncation for type symbols** — `show` and `investigate` now cap class/struct/interface/enum output at 60 lines instead of dumping the entire body (e.g., FastAPI class went from 170KB to 1.8KB). Full source remains available via `cymbal show file:L1-L2`. Members are listed separately in `investigate`.
- **Truncated member signatures** — multi-line signatures in `investigate` member listings are collapsed to the first line, preventing huge docstring-heavy parameter lists from bloating output.

### Fixed

- **README accuracy** — removed unsupported languages (HCL, Dockerfile, TOML, HTML, CSS) from supported list, corrected benchmark numbers to match actual RESULTS.md, fixed "Go, Python, and TypeScript" to "Go and Python" (no TS corpus repo).
- **Benchmark token efficiency** — `show` and `investigate` for large types now dramatically outperform ripgrep instead of losing badly (FastAPI show: -1413% → 84% savings; APIRouter agent workflow: -248% → 95% savings).

## [0.8.4] - 2026-04-04

### Added

- **Auto-index on first query** — no more manual `cymbal index .` step. The first command in a repo automatically builds the index, with a progress indicator for large repos. Subsequent queries continue to refresh incrementally. Closes #3. (@Ismael)
- **Git worktree support** — `FindGitRoot` now detects `.git` files (used by worktrees) in addition to `.git` directories, so all commands work correctly inside `git worktree` checkouts.
- **Intel Mac builds** — release pipeline now produces `darwin_amd64` binaries and the Homebrew formula includes Intel Mac support. Closes #4. (@alec-pinson)

### Fixed

- **Correct index path documentation** — README now documents the actual OS cache directory paths (`~/.cache/cymbal/` on Linux, `~/Library/Caches/cymbal/` on macOS, `%LOCALAPPDATA%\cymbal\` on Windows) instead of the stale `~/.cymbal/` reference. Closes #5. (@candiesdoodle)
- **Proper error propagation** — commands no longer call `os.Exit(1)` on "not found" or "ambiguous" results. Errors now flow through cobra's error handling for consistent `Error:` prefixed output and proper exit codes.
- **Non-git-repo warning** — running cymbal outside a git repository now prints a clear warning (`not inside a git repository — results may be empty`) instead of silently returning empty results.

## [0.8.3] - 2026-04-02

### Added

- **GHCR container** — pre-built multi-arch Docker image (linux/amd64, linux/arm64) published to `ghcr.io/1broseidon/cymbal` on every release, tagged with version and `latest`.

## [0.8.2] - 2026-04-02

### Added

- **Docker support** — Dockerfile, docker-compose.yml, and `CYMBAL_DB` environment variable for running cymbal from a container with no local Go/CGO setup. Index stored at `.cymbal/index.db` in the repo root. (@VertigoOne1)
- PowerShell uninstall script (`uninstall.ps1`) with optional `-Purge` flag to remove index data. (@VertigoOne1)

### Fixed

- Windows binary no longer requires MinGW DLLs (`libgcc_s_seh-1.dll`, `libstdc++-6.dll`). Release workflow now statically links the C runtime on Windows. Fixes #1.
- Quoted `$(pwd)` in all Docker documentation examples to handle paths with spaces.

## [0.8.1] - 2026-03-27

### Fixed

- `cymbal structure` "Try" suggestions now deduplicated by symbol name — no more repeated suggestions when the same symbol appears in multiple files.

## [0.8.0] - 2026-03-27

### Added

- **`cymbal structure`** — structural overview of an indexed codebase. Shows entry points, most-referenced symbols (by call-site count), largest packages, and most-imported files. All derived from existing index data — no AI, no guessing. Answers "I've never seen this repo, where do I start?" Supports `--json`.
- **Batch mode** for symbol commands — `investigate`, `show`, `refs`, `context`, and `impact` now accept multiple symbols: `cymbal investigate Foo Bar Baz`. One invocation, one JIT freshness check, multiple results. Reduces agent round-trips.
- **Benchmark harness v2** — `go run ./bench run` now measures speed, accuracy (37/37 ground-truth checks), token efficiency vs ripgrep, JIT freshness overhead, and agent workflow savings across gin, kubectl, and fastapi.

## [0.7.3] - 2026-03-27

### Added

- **JIT freshness** — every query command (search, show, investigate, refs, importers, impact, trace, context, outline, diff, ls --stats) now automatically checks for changed files and reindexes them before returning results. No manual `cymbal index` needed between edits. The index is always correct.
  - Hot path (nothing changed): ~2ms overhead on small repos, ~14ms on 3000-file repos
  - Dirty path (files edited): only changed files are reparsed — 5 touched files on a 770-file repo adds ~40ms
  - Deleted files are automatically pruned from the index
  - No watch daemons, no hooks, no flags — it just works
- `index.EnsureFresh(dbPath)` public API for programmatic use.

## [0.7.2] - 2026-03-26

### Added

- PowerShell install script for Windows (`install.ps1`) — `irm .../install.ps1 | iex` fetches the latest release, extracts to `%LOCALAPPDATA%\cymbal`, and adds to PATH.

### Fixed

- Database file created inside the project directory on Windows when `%USERPROFILE%` is unset. Now uses `os.UserCacheDir()` (`%LOCALAPPDATA%` on Windows) as the primary data directory, with safe fallbacks that never produce a relative path.

## [0.7.1] - 2026-03-26

### Added

- Windows (amd64) binary in release pipeline — builds with Cgo on `windows-latest`, packaged as `.zip`.

## [0.7.0] - 2026-03-25

### Added

- Flexible symbol resolution pipeline (`flexResolve`) — shared by `show`, `investigate`, and `context`:
  - **Ambiguity auto-resolve**: picks best match by path proximity and kind priority, notes alternatives in frontmatter (`matches: 2 (also: path:line)`)
  - **Dot-qualified names**: `config.Load` resolves by filtering parent/path. Works for `pkg.Function` and `Class.method` patterns.
  - **Fuzzy fallback**: exact → case-insensitive (`COLLATE NOCASE`) → FTS prefix match. Marks results with `fuzzy: true`.
- `SearchSymbolsCI` store method for case-insensitive exact name match.
- `InvestigateResolved` for investigating pre-resolved symbols.

### Changed

- `show` and `investigate` no longer error on ambiguous symbols — they auto-resolve and return the best match with disambiguation hints in frontmatter.

## [0.6.0] - 2026-03-25

### Added

- `cymbal trace <symbol>` — downward call graph traversal. Follows what a symbol calls, what those call, etc. (BFS, depth 3 default, max 5). Filters stdlib noise to surface project-defined symbols. Complementary to `impact` (upward) and `investigate` (adaptive).

### Changed

- Agent integration guide (README, CLAUDE.md, AGENTS.md) restructured around three core commands: `investigate` (understand), `trace` (downward), `impact` (upward). Based on real-world observation of an agent making 22 sequential calls that trace + investigate handled in 4.

## [0.5.1] - 2026-03-25

### Fixed

- `show` and `investigate` now accept `file:Symbol` syntax to disambiguate when multiple symbols share a name (e.g., `cymbal show config.go:Config`, `cymbal investigate internal/config/config.go:Config`).
- `show` line range parser accepts `L`-prefixed ranges (`file.go:L119-L132`) — was advertised in README but broken.

## [0.5.0] - 2026-03-25

### Added

- `cymbal investigate <symbol>` — kind-adaptive symbol exploration. Returns the right shape of information based on what a symbol is: functions get source + callers + shallow impact; types get source + members + references; ambiguous names get ranked candidates. Eliminates the agent's decision loop of choosing between search/show/refs/impact.
- `ChildSymbols` store method for querying methods/fields by parent type name.
- Benchmark suite now tracks output size (bytes + approximate tokens) and includes ripgrep refs/show equivalents for fair token efficiency comparison.

### Fixed

- TypeScript/JavaScript `export` statement dedup — exported functions, classes, interfaces, types, and enums no longer appear twice in the index (same pattern as the Python decorator fix in v0.4.1).

### Changed

- README rewritten with workflow-centric agent integration guide. `investigate` is the recommended default, specific commands are escape hatches.

## [0.4.1] - 2026-03-24

### Added

- Benchmark suite now tracks output size (bytes + approximate tokens) per query, comparing token efficiency across tools. Ripgrep refs and show equivalents added for fair comparison.

### Fixed

- Python decorated functions and classes no longer appear twice in outline/search/show. Tree-sitter's `decorated_definition` wrapper was causing double emission — inner `function_definition`/`class_definition` nodes are now skipped when their parent already emitted them.

## [0.4.0] - 2026-03-24

### Changed

- **Indexing 2x faster** — separated parse workers (parallel, CPU-bound) from serial writer with batched transactions, eliminating goroutine contention on SQLite's writer lock. Cold index dropped from 2.4s to 1.05s on cli/cli (729 files).
- **Reindex 4x faster** — mtime_ns + file size skip check with pre-loaded map avoids reading files or querying DB per-file. Reindex dropped from 57ms to 14ms on cli/cli.
- **Prepared statement reuse** — statements prepared once per batch (5 per batch vs 5 per file), reducing cgo overhead on large repos.
- **Read-once parse+hash** — workers read each file once and pass bytes to both parser and hasher, eliminating duplicate I/O.
- **Row-based batch flushing** — flush at 100 files OR 50k rows (symbols+imports+refs), preventing pathological batches from symbol-dense repos.
- **Robust change detection** — mtime stored as nanosecond integer + file size; skip only when both match exactly. Catches coarse FS timestamps and tools that preserve mtime.
- **Walker language filtering** — unsupported languages (.json, .md, .toml) filtered before stat, reducing channel traffic and allocations.

### Added

- Benchmark suite (`bench/`) comparing cymbal vs ripgrep vs ctags across Go, Python, and TypeScript repos with reproducible pinned corpus.
- Progress indicator on stderr after 10s for large repos (e.g., kubernetes at 16k files).
- `ParseBytes` function for parsing from pre-read byte slices.

### Fixed

- **Stale file pruning** — deleted/renamed files are removed from the index on reindex by diffing walker paths against stored paths.
- **Savepoint-per-file in batch writer** — a single file write failure no longer corrupts the entire batch; partial data is rolled back cleanly.
- **Accurate stats after commit** — indexed/found counts published only after successful tx.Commit(), preventing inflation on commit failure.
- **Split error types** — skip reasons separated into unchanged, unsupported, parse_error, write_error; CLI shows non-zero counts conditionally.

## [0.3.0] - 2026-03-24

### Changed

- **Per-repo databases** — each repo gets its own SQLite DB at `~/.cymbal/repos/<hash>/index.db`, eliminating cross-repo symbol bleed. Searching in repo A no longer returns results from repo B.
- Removed `repos` table and `repo_id` column — no longer needed since each DB is one repo
- Added `meta` table storing `repo_root` path per database
- `cymbal ls --repos` lists all indexed repos with file/symbol counts
- `--repo` flag removed (repo identity comes from DB path now)
- `--db` flag still works as override for all commands

### Added

- `refs` and `impact` now show surrounding call-site context (1 line above/below by default, adjustable with `-C`)
- VitePress docs site at chain.sh/cymbal with chain.sh design language

### Fixed

- Stale symbol entries from moved/deleted repos no longer pollute search results

## [0.2.0] - 2026-03-23

### Changed

- All commands now output agent-native frontmatter+content format by default (YAML metadata + content body, optimized for LLM token efficiency)
- `refs` and `impact` deduplicate identical call sites — grouped by file with site count
- `context` callers section uses the same dedup
- `search` results ranked by relevance: exact name match first, then prefix, then contains
- Default limits lowered: refs 50→20, impact 100→50, search 50→20
- `refs`, `impact`, and `context` now show actual source lines at call sites, not just line numbers

## [0.1.0] - 2026-03-23

### Added

- Core indexing engine with tree-sitter parsing, SQLite FTS5 storage, and AI summaries via oneagent
- Batched summarization with diff tracking and model selection
- `cymbal index` — index a codebase
- `cymbal ls` — list files and repo stats
- `cymbal outline` — show file structure
- `cymbal search` — symbol and text search
- `cymbal show` — display symbol source
- `cymbal refs` — find references to a symbol
- `cymbal importers` — reverse import lookup
- `cymbal impact` — transitive caller analysis
- `cymbal diff` — git diff scoped to a symbol
- `cymbal context` — bundled source, callers, and imports in one call

### Fixed

- Overlapping sub-repo detection prevents duplicate symbol indexing
