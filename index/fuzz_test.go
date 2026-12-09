package index

import "testing"

func FuzzParseWorktreePorcelain(f *testing.F) {
	f.Add([]byte("worktree /repo/main\nHEAD abcdef1234\nbranch refs/heads/main\n\nworktree /repo/wt\nHEAD 1234567890\ndetached\n\n"))
	f.Add([]byte("worktree /repo/bare\nbare\n\n"))
	f.Add([]byte("worktree \nbranch refs/heads/\n"))
	f.Add([]byte("HEAD only\nunknown key value\n"))
	f.Add([]byte(""))

	f.Fuzz(func(t *testing.T, out []byte) {
		entries := parseWorktreePorcelain(out)
		for _, e := range entries {
			if e.Path == "" {
				t.Fatalf("parseWorktreePorcelain returned entry with empty Path: %+v", e)
			}
		}
	})
}

func TestBoundsAndScopeProperties(t *testing.T) {
	for _, d := range []int{-100, -1, 0, 1, 2, 3, 5, 6, 1000} {
		got := ClampTraceDepth(d)
		if got < 1 || got > 5 {
			t.Errorf("ClampTraceDepth(%d) = %d, out of [1, 5]", d, got)
		}
		if ClampTraceDepth(got) != got {
			t.Errorf("ClampTraceDepth not idempotent on %d -> %d", d, got)
		}
	}

	for _, d := range []int{-10, 0, 1, 2, 5, 99} {
		for _, l := range []int{-5, 0, 1, 50, 500} {
			gd, gl := ClampImpactBounds(d, l)
			if gd < 1 || gd > maxImpactDepth {
				t.Errorf("ClampImpactBounds(%d, %d) depth=%d out of [1, %d]", d, l, gd, maxImpactDepth)
			}
			if gl <= 0 {
				t.Errorf("ClampImpactBounds(%d, %d) limit=%d must be positive", d, l, gl)
			}
			gd2, gl2 := ClampImpactBounds(gd, gl)
			if gd2 != gd || gl2 != gl {
				t.Errorf("ClampImpactBounds not idempotent: (%d,%d) -> (%d,%d)", gd, gl, gd2, gl2)
			}
		}
	}

	for _, raw := range []ResolveScope{"", "same", "family", "all", "bogus", "SAME"} {
		norm := NormalizeScope(raw)
		switch norm {
		case ResolveScopeSame, ResolveScopeFamily, ResolveScopeAll:
		default:
			t.Errorf("NormalizeScope(%q) = %q, invalid scope", raw, norm)
		}
		if NormalizeScope(norm) != norm {
			t.Errorf("NormalizeScope not idempotent on %q -> %q", raw, norm)
		}
	}
}
