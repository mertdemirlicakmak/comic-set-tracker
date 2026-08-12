// White-box on purpose: splitLines and script are the two places where a
// wrong answer is cheapest to produce and hardest to see from the outside,
// and the exported surface is one function.
package diff

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Constructors for the expected tables below. Written out in full, every
// case, so that reading the table tells you what the diff is rather than
// how it was computed.
func ctx(text string) Line { return Line{Type: LineContext, Text: text} }
func add(text string) Line { return Line{Type: LineAdded, Text: text} }
func del(text string) Line { return Line{Type: LineRemoved, Text: text} }

func TestSplitLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want []string
	}{
		{name: "empty body is zero lines, not one blank line", in: "", want: nil},
		{name: "a bare newline is one blank line", in: "\n", want: []string{""}},
		{name: "one line, unterminated", in: "a", want: []string{"a"}},
		{name: "one line, terminated", in: "a\n", want: []string{"a"}},
		{name: "two lines, unterminated", in: "a\nb", want: []string{"a", "b"}},
		{name: "two lines, terminated", in: "a\nb\n", want: []string{"a", "b"}},
		{name: "only the last newline is a terminator", in: "a\n\n", want: []string{"a", ""}},
		{name: "two blank lines", in: "\n\n", want: []string{"", ""}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// reflect.DeepEqual, not slices.Equal: nil and []string{} are
			// the same to slices.Equal, and the empty-body case is exactly
			// the distinction being pinned.
			if got := splitLines(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("splitLines(%q) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}

// linesTests is shared by TestLines, TestScript_ReconstructsBothSides and
// FuzzLines' seed corpus, so a case added for one of them is exercised by
// all three.
var linesTests = []struct {
	name string
	from string
	to   string
	want []Hunk
}{
	{
		name: "identical single line",
		from: "a",
		to:   "a",
		want: nil,
	},
	{
		name: "identical multiline",
		from: "a\nb\nc",
		to:   "a\nb\nc",
		want: nil,
	},
	{
		name: "both empty",
		from: "",
		to:   "",
		want: nil,
	},
	{
		name: "both a bare newline",
		from: "\n",
		to:   "\n",
		want: nil,
	},
	{
		name: "trailing newline is not a difference",
		from: "a\nb",
		to:   "a\nb\n",
		want: nil,
	},
	{
		name: "trailing newline is not a difference, reversed",
		from: "a\nb\n",
		to:   "a\nb",
		want: nil,
	},
	{
		name: "from empty",
		from: "",
		to:   "a\nb",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{add("a"), add("b")},
		}},
	},
	{
		name: "to empty",
		from: "a\nb",
		to:   "",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{del("a"), del("b")},
		}},
	},
	{
		name: "empty gains a blank line",
		from: "",
		to:   "\n",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{add("")},
		}},
	},
	{
		name: "blank line removed down to empty",
		from: "\n",
		to:   "",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{del("")},
		}},
	},
	{
		name: "one blank line becomes two",
		from: "\n",
		to:   "\n\n",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{ctx(""), add("")},
		}},
	},
	{
		name: "two blank lines become one",
		from: "\n\n",
		to:   "\n",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{ctx(""), del("")},
		}},
	},
	{
		name: "single line replaced",
		from: "a",
		to:   "b",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{del("a"), add("b")},
		}},
	},
	{
		name: "pure prepend at line 1",
		from: "b\nc",
		to:   "a\nb\nc",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{add("a"), ctx("b"), ctx("c")},
		}},
	},
	{
		name: "pure append at EOF",
		from: "a\nb",
		to:   "a\nb\nc",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{ctx("a"), ctx("b"), add("c")},
		}},
	},
	{
		name: "delete the first line",
		from: "a\nb\nc",
		to:   "b\nc",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{del("a"), ctx("b"), ctx("c")},
		}},
	},
	{
		name: "delete the last line",
		from: "a\nb\nc",
		to:   "a\nb",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{ctx("a"), ctx("b"), del("c")},
		}},
	},
	{
		name: "delete a line mid-file",
		from: "a\nb\nc",
		to:   "a\nc",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{ctx("a"), del("b"), ctx("c")},
		}},
	},
	{
		name: "insert a blank line mid-file",
		from: "a\nb",
		to:   "a\n\nb",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{ctx("a"), add(""), ctx("b")},
		}},
	},
	{
		name: "remove two blank lines",
		from: "a\n\n\nb",
		to:   "a\nb",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{ctx("a"), del(""), del(""), ctx("b")},
		}},
	},
	{
		name: "single-line change mid-file",
		from: "a\nb\nc",
		to:   "a\nB\nc",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{ctx("a"), del("b"), add("B"), ctx("c")},
		}},
	},
	{
		// The tie-break case. Removing and adding tie at (0,0), REMOVED
		// wins, and the moved line reappears as an addition after the
		// context — never as two context lines in swapped order.
		name: "transposition",
		from: "a\nb\nc",
		to:   "b\na\nc",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{del("a"), ctx("b"), add("a"), ctx("c")},
		}},
	},
	{
		name: "complete rewrite",
		from: "a\nb\nc",
		to:   "x\ny\nz",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines: []Line{
				del("a"), del("b"), del("c"),
				add("x"), add("y"), add("z"),
			},
		}},
	},
	{
		// CRLF is stored as written and diffed as written: the carriage
		// return rides along on the from-side text.
		name: "CRLF is not normalized",
		from: "a\r\nb",
		to:   "a\nb",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines:     []Line{del("a\r"), add("a"), ctx("b")},
		}},
	},
	{
		// Closer to the start of the file than ContextLines: the leading
		// context is short, and the start lines stay at 1 by arithmetic.
		name: "change near the start of the file",
		from: "1\n2\nX\n4\n5\n6\n7",
		to:   "1\n2\nx\n4\n5\n6\n7",
		want: []Hunk{{
			FromStart: 1,
			ToStart:   1,
			Lines: []Line{
				ctx("1"), ctx("2"),
				del("X"), add("x"),
				ctx("4"), ctx("5"), ctx("6"),
			},
		}},
	},
	{
		// Closer to EOF than ContextLines: trailing context runs out, and
		// the start lines are 3, not 1. This is the case that catches an
		// off-by-one in the prefix counters.
		name: "change near EOF",
		from: "1\n2\n3\n4\n5\nX",
		to:   "1\n2\n3\n4\n5\nx",
		want: []Hunk{{
			FromStart: 3,
			ToStart:   3,
			Lines: []Line{
				ctx("3"), ctx("4"), ctx("5"),
				del("X"), add("x"),
			},
		}},
	},
	{
		// Six unchanged lines between the two changes: the expanded regions
		// abut exactly, so splitting would omit no line. Coalesce.
		name: "two changes with a gap of exactly 6 coalesce",
		from: "1\n2\n3\n4\nX\n6\n7\n8\n9\n10\n11\nY\n13\n14\n15\n16",
		to:   "1\n2\n3\n4\nx\n6\n7\n8\n9\n10\n11\ny\n13\n14\n15\n16",
		want: []Hunk{{
			FromStart: 2,
			ToStart:   2,
			Lines: []Line{
				ctx("2"), ctx("3"), ctx("4"),
				del("X"), add("x"),
				ctx("6"), ctx("7"), ctx("8"), ctx("9"), ctx("10"), ctx("11"),
				del("Y"), add("y"),
				ctx("13"), ctx("14"), ctx("15"),
			},
		}},
	},
	{
		// Seven unchanged lines: splitting now omits exactly one line
		// (from line 9), which is what a split is for.
		name: "two changes with a gap of exactly 7 split",
		from: "1\n2\n3\n4\nX\n6\n7\n8\n9\n10\n11\n12\nY\n14\n15\n16",
		to:   "1\n2\n3\n4\nx\n6\n7\n8\n9\n10\n11\n12\ny\n14\n15\n16",
		want: []Hunk{
			{
				FromStart: 2,
				ToStart:   2,
				Lines: []Line{
					ctx("2"), ctx("3"), ctx("4"),
					del("X"), add("x"),
					ctx("6"), ctx("7"), ctx("8"),
				},
			},
			{
				FromStart: 10,
				ToStart:   10,
				Lines: []Line{
					ctx("10"), ctx("11"), ctx("12"),
					del("Y"), add("y"),
					ctx("14"), ctx("15"), ctx("16"),
				},
			},
		},
	},
	{
		// An insertion in the first hunk shifts every later to-side line by
		// one, so the second hunk's FromStart and ToStart must differ. A
		// single shared counter would pass every other case in this table.
		name: "an early insertion shifts the second hunk's to-side start",
		from: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\n15\n16",
		to:   "1\n2\n3\nNEW\n4\n5\n6\n7\n8\n9\n10\n11\n12\nZ\n14\n15\n16",
		want: []Hunk{
			{
				FromStart: 1,
				ToStart:   1,
				Lines: []Line{
					ctx("1"), ctx("2"), ctx("3"),
					add("NEW"),
					ctx("4"), ctx("5"), ctx("6"),
				},
			},
			{
				FromStart: 10,
				ToStart:   11,
				Lines: []Line{
					ctx("10"), ctx("11"), ctx("12"),
					del("13"), add("Z"),
					ctx("14"), ctx("15"), ctx("16"),
				},
			},
		},
	},
}

func TestLines(t *testing.T) {
	t.Parallel()

	for _, tt := range linesTests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Lines(tt.from, tt.to)

			// reflect.DeepEqual: nil is the documented "no changes" value
			// and must not be satisfied by an empty slice.
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Lines(%q, %q):\n got %s\nwant %s",
					tt.from, tt.to, formatHunks(got), formatHunks(tt.want))
			}
			checkInvariants(t, tt.from, tt.to, got)
		})
	}
}

// TestScript_ReconstructsBothSides is the property that makes the table above
// trustworthy: an edit script that does not replay to both bodies is wrong no
// matter how plausible its hunks look.
func TestScript_ReconstructsBothSides(t *testing.T) {
	t.Parallel()

	for _, tt := range linesTests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fromLines, toLines := splitLines(tt.from), splitLines(tt.to)
			sc := script(fromLines, toLines)

			// script collapses line-identical bodies to nil rather than a
			// run of context lines, so for those the property to assert is
			// the equality that licensed the collapse.
			if sc == nil {
				if !slices.Equal(fromLines, toLines) {
					t.Fatalf("script(%q, %q) = nil, but the bodies differ", tt.from, tt.to)
				}
				return
			}

			if got := sideOf(sc, LineRemoved); !slices.Equal(got, fromLines) {
				t.Errorf("script replayed to the from-side = %q, want %q", got, fromLines)
			}
			if got := sideOf(sc, LineAdded); !slices.Equal(got, toLines) {
				t.Errorf("script replayed to the to-side = %q, want %q", got, toLines)
			}
		})
	}
}

func TestLines_CoarseFallbackAboveCellBudget(t *testing.T) {
	t.Parallel()

	t.Run("above the budget the middle degrades to remove-all then add-all", func(t *testing.T) {
		t.Parallel()

		// 1100*1100 = 1210000 cells, over maxLCSCells (1048576).
		fromLines := distinctLines("a", 1100)
		toLines := distinctLines("b", 1100)
		got := Lines(strings.Join(fromLines, "\n"), strings.Join(toLines, "\n"))

		if len(got) != 1 {
			t.Fatalf("got %d hunks, want 1", len(got))
		}
		want := make([]Line, 0, 2200)
		for _, text := range fromLines {
			want = append(want, del(text))
		}
		for _, text := range toLines {
			want = append(want, add(text))
		}
		if !reflect.DeepEqual(got[0], Hunk{FromStart: 1, ToStart: 1, Lines: want}) {
			t.Errorf("hunk = {%d, %d, %d lines}, want {1, 1, 2200 lines} all removed then all added",
				got[0].FromStart, got[0].ToStart, len(got[0].Lines))
		}
	})

	t.Run("the budget is a cell count, not a content heuristic", func(t *testing.T) {
		t.Parallel()

		// Same shared-middle-line construction as the under-budget case
		// below, at 1100x1100. The shared line must come back as a removal
		// and an addition rather than as context: only the DP walk can find
		// it, and above the budget the DP walk does not happen. Without
		// this, the all-distinct case above proves nothing — the DP would
		// produce the same remove-all/add-all output for it.
		const shared = "SHARED"
		fromLines := distinctLines("a", 1100)
		toLines := distinctLines("b", 1100)
		fromLines[550], toLines[550] = shared, shared

		got := Lines(strings.Join(fromLines, "\n"), strings.Join(toLines, "\n"))
		if len(got) != 1 {
			t.Fatalf("got %d hunks, want 1", len(got))
		}
		if n := len(got[0].Lines); n != 2200 {
			t.Errorf("hunk holds %d lines, want 2200", n)
		}
		for k, ln := range got[0].Lines {
			if ln.Type == LineContext {
				t.Fatalf("line %d is context (%q): the DP path ran above maxLCSCells", k, ln.Text)
			}
		}
	})

	t.Run("just under the budget the DP path still runs", func(t *testing.T) {
		t.Parallel()

		// 1000*1000 = 1000000 cells, under the budget. One line is shared
		// in the middle of both bodies — out of reach of the prefix/suffix
		// trim, so only the LCS walk can find it. The coarse fallback would
		// emit zero context lines here.
		const shared = "SHARED"
		fromLines := distinctLines("a", 1000)
		toLines := distinctLines("b", 1000)
		fromLines[500], toLines[500] = shared, shared

		got := Lines(strings.Join(fromLines, "\n"), strings.Join(toLines, "\n"))
		if len(got) != 1 {
			t.Fatalf("got %d hunks, want 1", len(got))
		}

		var context []string
		for _, ln := range got[0].Lines {
			if ln.Type == LineContext {
				context = append(context, ln.Text)
			}
		}
		if !slices.Equal(context, []string{shared}) {
			t.Errorf("context lines = %q, want exactly [%q] — the DP path did not run",
				context, shared)
		}
	})
}

// TestLines_HunksDoNotAliasEachOther pins the three-index slice. Every hunk
// is a window onto the same script array, so a hunk handed out with spare
// capacity lets a caller's append silently rewrite the head of the next one —
// a corruption that no amount of reading the returned value would reveal.
func TestLines_HunksDoNotAliasEachOther(t *testing.T) {
	t.Parallel()

	// Two hunks separated by three script entries, so an append long enough
	// to run off the first hunk lands squarely on the second's first line.
	const (
		from = "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\n15\n16"
		to   = "1\n2\n3\nNEW\n4\n5\n6\n7\n8\n9\n10\n11\n12\nZ\n14\n15\n16"
	)

	got := Lines(from, to)
	if len(got) != 2 {
		t.Fatalf("got %d hunks, want 2", len(got))
	}
	want := slices.Clone(got[1].Lines)

	for range 4 {
		got[0].Lines = append(got[0].Lines, add("intruder"))
	}

	if !slices.Equal(got[1].Lines, want) {
		t.Errorf("appending to hunk 0 rewrote hunk 1:\n got %s\nwant %s",
			formatHunks([]Hunk{{FromStart: got[1].FromStart, ToStart: got[1].ToStart, Lines: got[1].Lines}}),
			formatHunks([]Hunk{{FromStart: got[1].FromStart, ToStart: got[1].ToStart, Lines: want}}))
	}
}

func FuzzLines(f *testing.F) {
	for _, tt := range linesTests {
		f.Add(tt.from, tt.to)
	}

	f.Fuzz(func(t *testing.T, from, to string) {
		// A body against itself is the version picker's first paint, and it
		// must be zero hunks rather than a whole-file context block.
		if got := Lines(from, from); got != nil {
			t.Errorf("Lines(x, x) = %s, want nil", formatHunks(got))
		}
		if got := Lines(to, to); got != nil {
			t.Errorf("Lines(y, y) = %s, want nil", formatHunks(got))
		}

		checkInvariants(t, from, to, Lines(from, to))
	})
}

func BenchmarkLines(b *testing.B) {
	body := func(lines []string) string { return strings.Join(lines, "\n") }

	base300 := distinctLines("l", 300)
	edited300 := slices.Clone(base300)
	edited300[150] = "edited"

	huge := strings.Repeat("x", 20000)

	benchmarks := []struct {
		name     string
		from, to string
	}{
		{name: "identical/300", from: body(base300), to: body(base300)},
		{name: "one-line-edit/300", from: body(base300), to: body(edited300)},
		{name: "rewrite/1000x1000", from: body(distinctLines("a", 1000)), to: body(distinctLines("b", 1000))},
		{name: "rewrite/10000x10000", from: body(distinctLines("a", 10000)), to: body(distinctLines("b", 10000))},
		{name: "single-huge-line", from: huge, to: huge[:19999] + "y"},
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				Lines(bm.from, bm.to)
			}
		})
	}
}

// checkInvariants asserts everything Lines' doc comment and DiffHunk's schema
// promise, for any pair of bodies. Run on every table case and every fuzz
// input — the table pins what the diff *is*, this pins what it can never be.
func checkInvariants(t *testing.T, from, to string, got []Hunk) {
	t.Helper()

	fromLines, toLines := splitLines(from), splitLines(to)
	prevFrom, prevTo := 0, 0

	for i, h := range got {
		if h.FromStart < 1 || h.ToStart < 1 {
			t.Errorf("hunk %d: start lines (%d, %d), want both >= 1", i, h.FromStart, h.ToStart)
		}
		if h.FromStart <= prevFrom || h.ToStart <= prevTo {
			t.Errorf("hunk %d: start lines (%d, %d) do not both exceed the previous hunk's (%d, %d)",
				i, h.FromStart, h.ToStart, prevFrom, prevTo)
		}
		prevFrom, prevTo = h.FromStart, h.ToStart

		var fromSide, toSide []string
		changed := 0
		for k, ln := range h.Lines {
			switch ln.Type {
			case LineContext:
				fromSide = append(fromSide, ln.Text)
				toSide = append(toSide, ln.Text)
			case LineRemoved:
				fromSide = append(fromSide, ln.Text)
				changed++
			case LineAdded:
				toSide = append(toSide, ln.Text)
				changed++
			default:
				t.Errorf("hunk %d line %d: type %d is not a LineType", i, k, ln.Type)
			}
			if strings.Contains(ln.Text, "\n") {
				t.Errorf("hunk %d line %d: text %q contains a newline", i, k, ln.Text)
			}
		}
		if changed == 0 {
			t.Errorf("hunk %d holds %d lines and none of them changed", i, len(h.Lines))
		}

		// The one that catches an off-by-one start line: a hunk's from-side
		// must be a verbatim window of the from-body opening at FromStart,
		// and likewise for the to-side. Everything else here would still
		// pass if both counters were shifted together.
		checkWindow(t, i, "from", fromLines, h.FromStart, fromSide)
		checkWindow(t, i, "to", toLines, h.ToStart, toSide)
	}
}

func checkWindow(t *testing.T, hunk int, side string, all []string, start int, got []string) {
	t.Helper()

	lo := start - 1
	hi := lo + len(got)
	if lo < 0 || hi > len(all) {
		t.Errorf("hunk %d: %s-side window [%d,%d) falls outside the %d-line body",
			hunk, side, lo, hi, len(all))
		return
	}
	if !slices.Equal(all[lo:hi], got) {
		t.Errorf("hunk %d: %s-side at line %d = %q, want %q", hunk, side, start, got, all[lo:hi])
	}
}

// sideOf replays a script onto one side: keep is the changed type that side
// carries, and context always belongs to both.
func sideOf(sc []Line, keep LineType) []string {
	var out []string
	for _, ln := range sc {
		if ln.Type == LineContext || ln.Type == keep {
			out = append(out, ln.Text)
		}
	}
	return out
}

func distinctLines(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = prefix + strconv.Itoa(i)
	}
	return out
}

func formatHunks(hs []Hunk) string {
	if hs == nil {
		return "nil"
	}
	names := map[LineType]string{LineContext: " ", LineAdded: "+", LineRemoved: "-"}

	var b strings.Builder
	b.WriteString("[")
	for _, h := range hs {
		b.WriteString("\n  @@ from ")
		b.WriteString(strconv.Itoa(h.FromStart))
		b.WriteString(" to ")
		b.WriteString(strconv.Itoa(h.ToStart))
		b.WriteString(" @@")
		for _, ln := range h.Lines {
			b.WriteString("\n  ")
			b.WriteString(names[ln.Type])
			b.WriteString(strconv.Quote(ln.Text))
		}
	}
	b.WriteString("\n]")
	return b.String()
}
