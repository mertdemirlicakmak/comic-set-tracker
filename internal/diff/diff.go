// Package diff computes the line diff behind BitService.DiffBitVersions
// (spec §6.2). Pure function of two bodies: no clock, no context, no
// database, no proto. internal/rpc maps its output onto setlist.v1.
//
// The algorithm is a plain longest-common-subsequence walk over lines, with
// the common prefix and suffix trimmed first. Bodies are capped at 20000 code
// points in the schema, so the quadratic table is affordable and a
// linear-space Myers implementation would buy nothing but risk.
package diff

import "strings"

// ContextLines is how many unchanged lines are kept either side of a change.
// Three is git's default. It is fixed server-side on purpose — there is no
// request field for it, so two clients rendering the same pair of versions
// cannot disagree about what the diff looks like.
const ContextLines = 3

// maxLCSCells caps the dynamic-programming table. 2^20 cells is a 4 MB int32
// table; unguarded, a 20000-line body against another is 4x10^8 cells =
// 1.6 GB, which is an OOM, not a slow request. Above the budget the middle
// region degrades deterministically to "all removed, then all added". It is a
// COUNT, not a deadline, on purpose: identical inputs must produce identical
// hunks regardless of machine load, or the E2E repo's assertions go flaky.
const maxLCSCells = 1 << 20

// LineType tags a diff line. It starts at one rather than zero so a Line that
// was never assigned a type cannot silently pass for context.
type LineType uint8

const (
	LineContext LineType = iota + 1
	LineAdded
	LineRemoved
)

// Line is one line of a diff, without its terminator.
type Line struct {
	Type LineType
	Text string
}

// Hunk is one contiguous region of change plus its context. FromStart and
// ToStart are 1-based and always >= 1 — arithmetically, not by clamping: they
// are running counters of preceding lines, plus one.
type Hunk struct {
	FromStart int
	ToStart   int
	Lines     []Line
}

// Lines returns the line diff from -> to in document order, or nil when the
// bodies are line-identical (both empty included). Every returned hunk holds
// at least one non-context line, and start lines strictly increase across the
// returned slice.
//
// A trailing newline terminates the last line rather than starting an empty
// one, so "a" and "a\n" diff as identical: DiffLine has no "no newline at end
// of file" marker, so the distinction is not expressible on the wire and is
// normalized away rather than rendered as a phantom remove+add of the same
// text. CRLF is NOT normalized — the diff must agree with what is stored.
//
// No context.Context: the work is CPU-bound, bounded by the 20000-code-point
// body cap and by maxLCSCells, and cannot block.
func Lines(from, to string) []Hunk {
	return hunks(script(splitLines(from), splitLines(to)))
}

// splitLines cuts a body into lines, dropping one trailing newline as the
// terminator of the last line. An empty body is zero lines, not one empty
// line: [""] would render a phantom blank line in every diff against an empty
// body, and nothing downstream can tell it apart from a body that really is
// one blank line.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// script returns the full edit script for a -> b — context lines included, in
// document order — or nil when a and b are element-wise equal.
//
// Trimming the common prefix and suffix before the quadratic step is what
// keeps the usual case (one line edited in a long body) linear, and it is
// also what keeps the LCS table inside maxLCSCells for bodies that differ
// only in the middle.
func script(a, b []string) []Line {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}

	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix {
		if a[len(a)-1-suffix] != b[len(b)-1-suffix] {
			break
		}
		suffix++
	}

	// The prefix walk consumed both sides: the bodies are line-identical.
	// Returning nil rather than a run of context lines is what makes
	// Lines(x, x) nil and gives the table tests an unambiguous sentinel.
	if prefix == len(a) && prefix == len(b) {
		return nil
	}

	mid := middle(a[prefix:len(a)-suffix], b[prefix:len(b)-suffix])

	out := make([]Line, 0, prefix+len(mid)+suffix)
	for _, text := range a[:prefix] {
		out = append(out, Line{Type: LineContext, Text: text})
	}
	out = append(out, mid...)
	// The suffix is common, so either side spells it the same way.
	for _, text := range a[len(a)-suffix:] {
		out = append(out, Line{Type: LineContext, Text: text})
	}
	return out
}

// middle diffs the region left after prefix/suffix trimming. A one-sided
// region has no subsequence to find, and an over-budget one is not worth the
// memory, so both degrade to "every removal, then every addition" — the same
// shape lcsScript produces for two regions with nothing in common, so the
// fallback is a coarser answer rather than a differently-shaped one.
func middle(a, b []string) []Line {
	if len(a) > 0 && len(b) > 0 && len(a)*len(b) <= maxLCSCells {
		return lcsScript(a, b)
	}

	out := make([]Line, 0, len(a)+len(b))
	for _, text := range a {
		out = append(out, Line{Type: LineRemoved, Text: text})
	}
	for _, text := range b {
		out = append(out, Line{Type: LineAdded, Text: text})
	}
	return out
}

// lcsScript is the quadratic longest-common-subsequence diff.
//
// The table is suffix-indexed — table[i*stride+j] is the LCS length of a[i:]
// and b[j:] — and filled backwards, so the backtrack is a *forward* walk from
// (0,0) that emits lines in document order with no reversal step.
//
// The tie-break is load-bearing: when removing and adding lead to equally
// long subsequences, REMOVED wins. That is what makes a replaced region read
// as every removal followed by every addition rather than interleaving them,
// and it is what makes the output a deterministic function of the inputs
// instead of an artifact of comparison order.
func lcsScript(a, b []string) []Line {
	n, m := len(a), len(b)
	stride := m + 1
	table := make([]int32, (n+1)*stride)

	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				table[i*stride+j] = table[(i+1)*stride+j+1] + 1
				continue
			}
			if table[(i+1)*stride+j] >= table[i*stride+j+1] {
				table[i*stride+j] = table[(i+1)*stride+j]
				continue
			}
			table[i*stride+j] = table[i*stride+j+1]
		}
	}

	out := make([]Line, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			out = append(out, Line{Type: LineContext, Text: a[i]})
			i++
			j++
		case table[(i+1)*stride+j] >= table[i*stride+j+1]:
			out = append(out, Line{Type: LineRemoved, Text: a[i]})
			i++
		default:
			out = append(out, Line{Type: LineAdded, Text: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, Line{Type: LineRemoved, Text: a[i]})
	}
	for ; j < m; j++ {
		out = append(out, Line{Type: LineAdded, Text: b[j]})
	}
	return out
}

// hunks slices an edit script into the changed regions plus their context.
func hunks(sc []Line) []Hunk {
	if len(sc) == 0 {
		return nil
	}

	// Prefix counters: aSeen[k] is how many from-side lines sc[:k] holds,
	// bSeen[k] how many to-side. A hunk starting at k therefore begins at
	// from line aSeen[k]+1 — a sum of non-negative counts, plus one — which
	// is why the schema's from_start_line >= 1 is a proof here rather than a
	// clamp. Clamping would convert a broken invariant into a wrong answer:
	// the client would be told line 1 for a hunk the server placed at line 0.
	aSeen := make([]int, len(sc)+1)
	bSeen := make([]int, len(sc)+1)
	for k, ln := range sc {
		aSeen[k+1], bSeen[k+1] = aSeen[k], bSeen[k]
		if ln.Type != LineAdded {
			aSeen[k+1]++
		}
		if ln.Type != LineRemoved {
			bSeen[k+1]++
		}
	}

	// Maximal runs of changed lines, coalesced while their context would
	// overlap or touch. git's xdl_get_hunk rule: at a gap of exactly
	// 2*ContextLines the two expanded regions abut, so splitting there would
	// omit no line while doubling the hunk headers. One more line of gap and
	// a split drops exactly one line, which is the point of splitting.
	type region struct{ lo, hi int }
	var regions []region
	for k := 0; k < len(sc); {
		if sc[k].Type == LineContext {
			k++
			continue
		}
		lo := k
		for k < len(sc) && sc[k].Type != LineContext {
			k++
		}
		if last := len(regions) - 1; last >= 0 && lo-regions[last].hi <= 2*ContextLines {
			regions[last].hi = k
			continue
		}
		regions = append(regions, region{lo: lo, hi: k})
	}

	out := make([]Hunk, 0, len(regions))
	for _, r := range regions {
		start := max(0, r.lo-ContextLines)
		end := min(len(sc), r.hi+ContextLines)
		out = append(out, Hunk{
			FromStart: aSeen[start] + 1,
			ToStart:   bSeen[start] + 1,
			// Three-index slice: a caller appending to one hunk's Lines
			// would otherwise overwrite the head of the next one, since
			// every hunk shares the script's backing array.
			Lines: sc[start:end:end],
		})
	}
	return out
}
