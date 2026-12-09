package lang

import "testing"

func FuzzForShebang(f *testing.F) {
	seeds := [][]byte{
		[]byte("#!/usr/bin/env python3\nprint('hi')\n"),
		[]byte("#!/usr/bin/env -S python3.12 -u\n"),
		[]byte("#!/usr/bin/env --split-string=node --experimental\n"),
		[]byte("#!/usr/bin/env -u FOO BAR=1 ruby\n"),
		[]byte("#!/bin/bash\necho hi\n"),
		[]byte("#!/usr/bin/perl6\n"),
		[]byte("#!\n"),
		[]byte("#!   \t\r\n"),
		[]byte("not a shebang"),
		[]byte("#!/usr/bin/env -u"),
		[]byte("#!/usr/bin/env\x00python"),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, head []byte) {
		got := Default.ForShebang(head)
		if got != nil && !Default.Known(got.Name) {
			t.Fatalf("ForShebang(%q) returned unregistered language %q", head, got.Name)
		}
		// Any input that does not start with "#!" must return nil.
		if len(head) < 2 || head[0] != '#' || head[1] != '!' {
			if got != nil {
				t.Fatalf("ForShebang(%q) = %q without #! prefix", head, got.Name)
			}
		}
	})
}

func TestForShebangProperties(t *testing.T) {
	// Versioned interpreters resolve to their base language.
	for _, line := range []string{
		"#!/usr/bin/env python3.12\n",
		"#!/usr/bin/python3.11\n",
		"#!/usr/bin/env -S python3 -u\n",
	} {
		got := Default.ForShebang([]byte(line))
		if got == nil || got.Name != "python" {
			t.Errorf("ForShebang(%q) = %v, want python", line, got)
		}
	}

	// perl6 is explicitly unversioned (Raku != Perl).
	if got := Default.ForShebang([]byte("#!/usr/bin/env perl6\n")); got != nil && got.Name == "perl" {
		t.Errorf("ForShebang(perl6) = %q, must not alias perl", got.Name)
	}

	// Trailing lines after the first newline must not affect classification.
	a := Default.ForShebang([]byte("#!/usr/bin/env node\nconsole.log(1)\n"))
	b := Default.ForShebang([]byte("#!/usr/bin/env node\n#!/bin/bash\n"))
	if a == nil || b == nil || a.Name != b.Name {
		t.Errorf("second line affected ForShebang: %v vs %v", a, b)
	}
}
