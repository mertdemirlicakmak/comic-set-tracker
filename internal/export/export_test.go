// White-box on purpose: the layout helpers — truncate, wrap, meta — are where
// a wrong answer is cheapest to produce and hardest to see from the outside,
// because the exported surface hands back an opaque blob of PDF bytes.
package export

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// The instant every test renders at unless it says otherwise. Fixed, because
// Doc.Now reaches the PDF's /CreationDate and the wall clock would make every
// byte-comparison below flap.
var testNow = time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)

// bit is a plausible item; tests name only the field they care about.
func bit(position int, title string) Item {
	return Item{
		Position:    position,
		Title:       title,
		Premise:     "what it is about",
		Body:        "beat one\nbeat two",
		DurationSec: 90,
	}
}

func doc(items ...Item) Doc {
	return Doc{Name: "Açılış Seti", TargetSec: 600, TotalSec: 540, Items: items, Now: testNow}
}

func render(t *testing.T, d Doc, mode Mode) Result {
	t.Helper()

	res, err := Render(d, mode)
	if err != nil {
		t.Fatalf("Render(%s): %v", mode, err)
	}
	if !bytes.HasPrefix(res.PDF, []byte("%PDF-")) {
		t.Fatalf("Render(%s) did not produce a PDF: first bytes %q", mode, first(res.PDF, 16))
	}
	if res.Pages < 1 {
		t.Fatalf("Render(%s) reported %d pages", mode, res.Pages)
	}
	return res
}

func first(b []byte, n int) []byte {
	if len(b) < n {
		return b
	}
	return b[:n]
}

func TestParseMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		want    Mode
		wantErr bool
	}{
		// An empty ?mode= must be the document that contains everything:
		// defaulting to the beat sheet would drop every body silently.
		{name: "absent defaults to full", in: "", want: ModeFull},
		{name: "full", in: "full", want: ModeFull},
		{name: "beats", in: "beats", want: ModeBeats},
		{name: "unknown", in: "sheet", wantErr: true},
		{name: "case is not folded", in: "Full", wantErr: true},
		{name: "whitespace is not trimmed", in: " full", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseMode(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseMode(%q) = %q, want an error", tt.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseMode(%q): %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("ParseMode(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRender_UnknownModeIsAnError(t *testing.T) {
	t.Parallel()

	if _, err := Render(doc(bit(1, "a")), Mode("sheet")); err == nil {
		t.Fatal("Render with an unknown mode succeeded, want an error")
	}
}

// Spec §4.5 puts a floor of 18pt on the beat sheet. The constant is the
// promise; this is what stops someone shrinking the type to buy a page.
func TestBeatSheet_NeverDropsBelowTheMinimumPointSize(t *testing.T) {
	t.Parallel()

	if beatsSize < MinBeatsPointSize {
		t.Errorf("beats body is %gpt, below the %dpt floor (spec §4.5)",
			beatsSize, MinBeatsPointSize)
	}
	if beatsTitleSize < MinBeatsPointSize {
		t.Errorf("beats title is %gpt, below the %dpt floor (spec §4.5)",
			beatsTitleSize, MinBeatsPointSize)
	}
}

// Spec §4.5: a beat sheet fits one page for sets up to ~20 bits, and a second
// page means it has failed at its job — so it is still rendered, but never
// silently.
func TestBeatSheet_OverflowIsReportedNotHidden(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		bits         int
		wantPages    int
		wantOverflow bool
	}{
		{name: "empty", bits: 0, wantPages: 1},
		{name: "a real set", bits: 12, wantPages: 1},
		{name: "the ~20 the spec promises", bits: 20, wantPages: 1},
		{name: "far too many", bits: 40, wantPages: 2, wantOverflow: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			items := make([]Item, 0, tt.bits)
			for i := 1; i <= tt.bits; i++ {
				items = append(items, bit(i, "Bir başlık"))
			}

			res := render(t, doc(items...), ModeBeats)
			if res.Pages != tt.wantPages {
				t.Errorf("pages = %d, want %d", res.Pages, tt.wantPages)
			}
			if res.Overflow != tt.wantOverflow {
				t.Errorf("overflow = %v, want %v", res.Overflow, tt.wantOverflow)
			}
			// Overflowing must never mean dropping beats.
			if tt.bits > 0 && res.Pages*2 < tt.bits/20 {
				t.Errorf("%d bits rendered onto only %d pages", tt.bits, res.Pages)
			}
		})
	}
}

// Overflow is a beat-sheet verdict only. The full document is meant to run to
// as many pages as the material needs.
func TestFull_NeverReportsOverflow(t *testing.T) {
	t.Parallel()

	items := make([]Item, 0, 40)
	for i := 1; i <= 40; i++ {
		item := bit(i, "Bir başlık")
		item.Body = strings.Repeat("a line of the body\n", 20)
		items = append(items, item)
	}

	res := render(t, doc(items...), ModeFull)
	if res.Overflow {
		t.Error("full mode reported overflow")
	}
	if res.Pages < 2 {
		t.Errorf("40 long bits rendered onto %d page(s)", res.Pages)
	}
}

// Two exports of an unchanged setlist at the same instant must be identical
// bytes — that is what makes the milestone-8 suite able to assert on an export
// at all. Doc.Now is the only nondeterminism gopdf leaves exposed.
func TestRender_IsDeterministic(t *testing.T) {
	t.Parallel()

	for _, mode := range []Mode{ModeFull, ModeBeats} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			d := doc(bit(1, "Şişli'de otopark"), bit(2, "Iğdır'a giden yol"))
			a, b := render(t, d, mode), render(t, d, mode)
			if !bytes.Equal(a.PDF, b.PDF) {
				t.Errorf("two renders of one doc differ (%d vs %d bytes)",
					len(a.PDF), len(b.PDF))
			}

			// And the clock genuinely reaches the document, rather than the
			// test above passing because Now is ignored.
			later := d
			later.Now = testNow.AddDate(0, 0, 1)
			if bytes.Equal(a.PDF, render(t, later, mode).PDF) {
				t.Error("changing Doc.Now changed nothing in the output")
			}
		})
	}
}

// Every field a Doc carries has to be able to change the bytes, or something
// is being silently dropped on the floor.
func TestRender_EveryFieldReachesThePage(t *testing.T) {
	t.Parallel()

	base := doc(bit(1, "Şişli'de otopark"))

	tests := []struct {
		name string
		mut  func(*Doc)
		// The beat sheet is title and premise only (spec §4.5), so a body
		// change must NOT move it. That is the promise, not an omission.
		wantBeatsChange bool
	}{
		{name: "name", mut: func(d *Doc) { d.Name = "Kapanış" }, wantBeatsChange: true},
		{name: "target", mut: func(d *Doc) { d.TargetSec = 1200 }, wantBeatsChange: true},
		{name: "total", mut: func(d *Doc) { d.TotalSec = 61 }, wantBeatsChange: true},
		{name: "title", mut: func(d *Doc) { d.Items[0].Title = "Bambaşka" }, wantBeatsChange: true},
		{name: "premise", mut: func(d *Doc) { d.Items[0].Premise = "bambaşka" }, wantBeatsChange: true},
		{name: "body", mut: func(d *Doc) { d.Items[0].Body = "bambaşka bir gövde" }},
		{name: "duration", mut: func(d *Doc) { d.Items[0].DurationSec = 7 }},
		{name: "archived", mut: func(d *Doc) { d.Items[0].Archived = true }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			changed := doc(base.Items[0])
			tt.mut(&changed)

			if bytes.Equal(render(t, base, ModeFull).PDF, render(t, changed, ModeFull).PDF) {
				t.Errorf("changing %s did not change the full document", tt.name)
			}

			beatsMoved := !bytes.Equal(
				render(t, base, ModeBeats).PDF, render(t, changed, ModeBeats).PDF)
			if beatsMoved != tt.wantBeatsChange {
				t.Errorf("changing %s moved the beat sheet = %v, want %v",
					tt.name, beatsMoved, tt.wantBeatsChange)
			}
		})
	}
}

// The inputs that have no business reaching a printer but reach it anyway.
func TestRender_DegenerateInput(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("uzun", 300)

	tests := []struct {
		name string
		doc  Doc
	}{
		{name: "no items at all", doc: Doc{Name: "Boş", Now: testNow}},
		{name: "zero value doc", doc: Doc{}},
		{name: "no target", doc: Doc{Name: "Hedefsiz", TotalSec: 300, Now: testNow,
			Items: []Item{bit(1, "a")}}},
		{name: "empty title", doc: doc(Item{Position: 1, Premise: "p", Body: "b"})},
		{name: "everything empty", doc: doc(Item{Position: 1})},
		{name: "one unbroken word longer than the page", doc: doc(Item{
			Position: 1, Title: long, Premise: long, Body: long, DurationSec: 60})},
		{name: "body of nothing but newlines", doc: doc(Item{
			Position: 1, Title: "t", Body: "\n\n\n\n"})},
		{name: "negative total", doc: Doc{Name: "n", TotalSec: -5, TargetSec: 60,
			Now: testNow, Items: []Item{bit(1, "a")}}},
		{name: "archived and zero duration", doc: doc(Item{
			Position: 1, Title: "t", Archived: true})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for _, mode := range []Mode{ModeFull, ModeBeats} {
				render(t, tt.doc, mode)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	t.Parallel()

	c := newTestCanvas(t)

	// Wide enough for anything here: truncation must not fire at all.
	if got := c.truncate("Şişli'de otopark", 500); got != "Şişli'de otopark" {
		t.Errorf("truncate on a fitting string = %q, want it untouched", got)
	}

	// A cut string is marked as cut, and is genuinely shorter.
	got := c.truncate(strings.Repeat("uzun ", 100), 120)
	if !strings.HasSuffix(got, "…") {
		t.Errorf("truncate = %q, want it to end in an ellipsis", got)
	}
	if w := c.measure(got); w > 120 {
		t.Errorf("truncate produced %gpt of text for a 120pt column", w)
	}

	// The floor: a column too narrow for even one character must still say
	// something. "" would delete the title from the page silently.
	for _, in := range []string{"", "a", "ab", "şğ"} {
		if got := c.truncate(in, 1); got != "" && got != "…" {
			t.Errorf("truncate(%q, 1) = %q, want %q or %q", in, got, "", "…")
		}
	}

	if c.err != nil {
		t.Fatalf("canvas error after truncating: %v", c.err)
	}
}

// A body is typed with its beats on separate lines, and reflowing it into a
// paragraph destroys the timing the writing encodes.
func TestWrap_PreservesTheAuthorsOwnLineBreaks(t *testing.T) {
	t.Parallel()

	c := newTestCanvas(t)

	tests := []struct {
		name string
		in   string
		want int
	}{
		{name: "one short line", in: "beat", want: 1},
		{name: "two lines stay two", in: "beat one\nbeat two", want: 2},
		{name: "a blank line survives as a blank line", in: "a\n\nb", want: 3},
		{name: "only newlines", in: "\n\n", want: 3},
		{name: "empty", in: "", want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.wrap(tt.in, 400); len(got) != tt.want {
				t.Errorf("wrap(%q) = %d lines %q, want %d", tt.in, len(got), got, tt.want)
			}
		})
	}

	// A line too long for the column is broken rather than dropped or looped
	// on forever — an unbroken 1200-character "word" is a real paste.
	if got := c.wrap(strings.Repeat("u", 1200), 200); len(got) < 2 {
		t.Errorf("wrap of a 1200-char unbroken word = %d lines, want it broken up", len(got))
	}

	if c.err != nil {
		t.Fatalf("canvas error after wrapping: %v", c.err)
	}
}

func TestMeta(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		doc  Doc
		want string
	}{
		{
			name: "under target",
			doc:  Doc{TotalSec: 540, TargetSec: 600, Items: make([]Item, 3)},
			want: "3 bits  ·  9:00  ·  target 10:00 (1:00 under)",
		},
		{
			name: "over target",
			doc:  Doc{TotalSec: 660, TargetSec: 600, Items: make([]Item, 3)},
			want: "3 bits  ·  11:00  ·  target 10:00 (1:00 over)",
		},
		{
			name: "exactly on target",
			doc:  Doc{TotalSec: 600, TargetSec: 600, Items: make([]Item, 2)},
			want: "2 bits  ·  10:00  ·  target 10:00 (exact)",
		},
		{
			name: "no target set",
			doc:  Doc{TotalSec: 300, Items: make([]Item, 1)},
			want: "1 bit  ·  5:00",
		},
		{
			name: "empty setlist",
			doc:  Doc{},
			want: "0 bits  ·  0:00",
		},
		{
			name: "the date is appended when the clock supplied one",
			doc:  Doc{TotalSec: 60, Items: make([]Item, 1), Now: testNow},
			want: "1 bit  ·  1:00  ·  1 Mar 2026",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := meta(tt.doc); got != tt.want {
				t.Errorf("meta() = %q, want %q", got, tt.want)
			}
		})
	}
}

// Matches web/src/lib/format.ts: the PDF and the screen say a length the same
// way, or the printout looks like a different app.
func TestFormatDuration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   int32
		want string
	}{
		{in: 0, want: "0:00"},
		{in: 9, want: "0:09"},
		{in: 60, want: "1:00"},
		{in: 90, want: "1:30"},
		{in: 599, want: "9:59"},
		{in: 600, want: "10:00"},
		{in: 7200, want: "120:00"},
		// The over/under arithmetic in meta() hands this a negative.
		{in: -90, want: "1:30"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			if got := formatDuration(tt.in); got != tt.want {
				t.Errorf("formatDuration(%d) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// PDF core fonts are WinAnsi and cannot encode ş, ğ or ı: a Turkish title
// would come out mangled with no error anywhere. The embedded Go fonts are
// what prevent that, so measuring must actually work on those runes.
func TestTurkishTextIsMeasurable(t *testing.T) {
	t.Parallel()

	c := newTestCanvas(t)

	const turkish = "ŞİĞÜÖÇışğüöç"
	if w := c.measure(turkish); w <= 0 {
		t.Errorf("measuring %q gave %gpt", turkish, w)
	}
	if c.err != nil {
		t.Fatalf("canvas error measuring Turkish text: %v", c.err)
	}

	// And the same text survives a whole render in both modes.
	d := doc(Item{Position: 1, Title: turkish, Premise: turkish, Body: turkish, DurationSec: 60})
	d.Name = turkish
	for _, mode := range []Mode{ModeFull, ModeBeats} {
		render(t, d, mode)
	}
}

// newTestCanvas is a canvas with a page and a selected font, which is the
// state every layout helper assumes it is called in.
func newTestCanvas(t *testing.T) *canvas {
	t.Helper()

	c, err := newCanvas(testNow)
	if err != nil {
		t.Fatalf("newCanvas: %v", err)
	}
	c.addPage()
	c.font(fontSans, "", beatsSize)
	if c.err != nil {
		t.Fatalf("preparing canvas: %v", c.err)
	}
	return c
}
