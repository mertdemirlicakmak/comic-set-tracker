// Package export renders a setlist as a print-ready PDF (spec §4.5). It is
// deliberately free of protos, HTTP and the database: the caller assembles a
// Doc and gets bytes back, which is what makes the layout rules testable
// without a server.
package export

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/signintech/gopdf"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

// Mode selects which of §4.5's two documents to render.
type Mode string

const (
	// ModeFull is every bit's title, premise and body — for rehearsal and
	// review.
	ModeFull Mode = "full"
	// ModeBeats is the beat sheet: title and premise only, one line per bit,
	// large type. The stage artifact.
	ModeBeats Mode = "beats"
)

// ParseMode resolves the ?mode= query value. An empty value is ModeFull: a
// bare export URL should hand back the document that contains everything,
// because defaulting to the lossy one loses material silently.
func ParseMode(raw string) (Mode, error) {
	switch raw {
	case "", string(ModeFull):
		return ModeFull, nil
	case string(ModeBeats):
		return ModeBeats, nil
	default:
		return "", fmt.Errorf("unknown export mode %q: want %q or %q",
			raw, ModeFull, ModeBeats)
	}
}

// Doc is a setlist flattened into exactly what the page needs.
type Doc struct {
	Name string
	// Both come from the server, already summed (spec §4.3). Zero target
	// means no target.
	TargetSec int32
	TotalSec  int32
	Items     []Item
	// Stamped on the page and into the PDF metadata. Comes from the injected
	// clock (spec §9), never time.Now, so an x-test-now request renders a
	// byte-identical document.
	Now time.Time
}

// Item is one slot: the bit as it will be performed.
type Item struct {
	Position    int
	Title       string
	Premise     string
	Body        string
	DurationSec int32
	Archived    bool
}

// Result carries the bytes plus what the caller has to tell the user about.
type Result struct {
	PDF   []byte
	Pages int
	// Overflow is set when a beat sheet did not fit one page. Spec §4.5: a
	// beat sheet that needs a second page has failed at its job, so it is
	// still rendered — you are about to walk on stage — but never silently.
	Overflow bool
}

// The beat sheet's floor, from spec §4.5. Named because a test asserts the
// rendered size never drops below it.
const MinBeatsPointSize = 18

// Page furniture. A4 because the material is Turkish and the printer will be.
const (
	marginX = 44.0
	marginY = 46.0

	beatsTitleSize = 23.0
	beatsMetaSize  = 11.0
	beatsSize      = 19.0
	beatsLeading   = 30.0
	beatsNumberCol = 30.0

	fullTitleSize   = 20.0
	fullBitSize     = 13.5
	fullPremiseSize = 10.0
	fullBodySize    = 9.5
	fullBodyLeading = 13.0
)

const (
	fontSans = "sans"
	fontMono = "mono"
)

// Render draws doc in the requested mode.
func Render(doc Doc, mode Mode) (Result, error) {
	c, err := newCanvas(doc.Now)
	if err != nil {
		return Result{}, err
	}

	switch mode {
	case ModeBeats:
		c.beats(doc)
	case ModeFull:
		c.full(doc)
	default:
		return Result{}, fmt.Errorf("unknown export mode %q", mode)
	}
	if c.err != nil {
		return Result{}, c.err
	}

	var buf bytes.Buffer
	if _, err := c.pdf.WriteTo(&buf); err != nil {
		return Result{}, fmt.Errorf("writing pdf: %w", err)
	}
	return Result{
		PDF:      buf.Bytes(),
		Pages:    c.pages,
		Overflow: mode == ModeBeats && c.pages > 1,
	}, nil
}

// canvas is a gopdf with a sticky error. Nearly every gopdf call returns one,
// and the failure mode is the same for all of them — a font that will not
// load or a write that will not happen — so they are collected here rather
// than branched on sixty times in the layout code, which is where the actual
// decisions live.
type canvas struct {
	pdf    *gopdf.GoPdf
	err    error
	pages  int
	y      float64
	height float64
	width  float64
}

func newCanvas(now time.Time) (*canvas, error) {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})

	// The Go fonts, embedded from a module rather than a .ttf committed here:
	// PDF core fonts are WinAnsi and cannot encode ş, ğ or ı, so a Turkish
	// title would silently come out mangled. Verified glyph-by-glyph in the
	// tests, because "it looked fine" is not a regression check.
	fonts := []struct {
		family string
		style  int
		ttf    []byte
	}{
		{fontSans, gopdf.Regular, goregular.TTF},
		{fontSans, gopdf.Bold, gobold.TTF},
		{fontMono, gopdf.Regular, gomono.TTF},
	}
	for _, f := range fonts {
		if err := pdf.AddTTFFontByReaderWithOption(
			f.family, bytes.NewReader(f.ttf), gopdf.TtfOption{Style: f.style},
		); err != nil {
			return nil, fmt.Errorf("embedding %s font: %w", f.family, err)
		}
	}

	// Set from the injected clock so two exports of an unchanged setlist are
	// byte-identical. gopdf omits /CreationDate entirely when it is zero, so
	// this is the only source of nondeterminism and it is now controlled.
	pdf.SetInfo(gopdf.PdfInfo{
		Title:        "Setlist",
		Creator:      "Setlist",
		CreationDate: now,
	})

	return &canvas{
		pdf:    pdf,
		width:  gopdf.PageSizeA4.W,
		height: gopdf.PageSizeA4.H,
	}, nil
}

func (c *canvas) contentWidth() float64 { return c.width - 2*marginX }
func (c *canvas) bottom() float64       { return c.height - marginY }

func (c *canvas) addPage() {
	c.pdf.AddPage()
	c.pages++
	c.y = marginY
}

func (c *canvas) font(family, style string, size float64) {
	if c.err != nil {
		return
	}
	if err := c.pdf.SetFont(family, style, size); err != nil {
		c.err = fmt.Errorf("selecting font %s/%s: %w", family, style, err)
	}
}

func (c *canvas) text(x, y float64, s string) {
	if c.err != nil {
		return
	}
	c.pdf.SetXY(x, y)
	if err := c.pdf.Cell(nil, s); err != nil {
		c.err = fmt.Errorf("drawing text: %w", err)
	}
}

func (c *canvas) measure(s string) float64 {
	if c.err != nil {
		return 0
	}
	w, err := c.pdf.MeasureTextWidth(s)
	if err != nil {
		c.err = fmt.Errorf("measuring text: %w", err)
		return 0
	}
	return w
}

// wrap breaks s to width, preserving its own newlines: a bit's body is typed
// with its beats on separate lines and reflowing it into a paragraph destroys
// the timing the writing encodes (the same reason the app renders bodies in a
// <pre>). Blank lines survive as blank lines.
func (c *canvas) wrap(s string, width float64) []string {
	if c.err != nil {
		return nil
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		if strings.TrimSpace(para) == "" {
			out = append(out, "")
			continue
		}
		lines, err := c.pdf.SplitTextWithWordWrap(para, width)
		if err != nil {
			c.err = fmt.Errorf("wrapping text: %w", err)
			return nil
		}
		out = append(out, lines...)
	}
	return out
}

// truncate shortens s until it fits, with an ellipsis. Used only where the
// layout promises ONE line — the beat sheet — and a wrap would break that
// promise more visibly than a cut premise does.
func (c *canvas) truncate(s string, width float64) string {
	if c.err != nil || c.measure(s) <= width {
		return s
	}
	runes := []rune(s)
	for len(runes) > 1 {
		runes = runes[:len(runes)-1]
		candidate := strings.TrimRight(string(runes), " ") + "…"
		if c.measure(candidate) <= width {
			return candidate
		}
	}
	// Nothing fits. Both callers pass a column tens of points wide and neither
	// can reach this, but the alternative return is "" — a title that silently
	// vanishes from the page instead of being visibly cut. An ellipsis is the
	// floor, not a path.
	return "…"
}

func (c *canvas) rule(y float64) {
	if c.err != nil {
		return
	}
	c.pdf.SetLineWidth(0.6)
	c.pdf.SetStrokeColor(0, 0, 0)
	c.pdf.Line(marginX, y, c.width-marginX, y)
}

// beats renders the stage artifact: numbered, one line per bit, nothing to
// read — only enough to remember what is next under bad lighting.
func (c *canvas) beats(doc Doc) {
	c.addPage()

	c.pdf.SetTextColor(0, 0, 0)
	c.font(fontSans, "B", beatsTitleSize)
	c.text(marginX, c.y, c.truncate(doc.Name, c.contentWidth()))
	c.y += beatsTitleSize + 6

	c.font(fontSans, "", beatsMetaSize)
	c.text(marginX, c.y, meta(doc))
	c.y += beatsMetaSize + 8

	c.rule(c.y)
	c.y += 14

	if len(doc.Items) == 0 {
		c.font(fontSans, "", beatsSize)
		c.text(marginX, c.y, "This setlist has no bits in it.")
		return
	}

	for _, item := range doc.Items {
		// Page break BEFORE drawing, so a beat is never clipped by the page
		// edge. Spec §4.5 says a second page means the sheet has failed —
		// Result.Overflow is what says so; it is not a reason to drop beats.
		if c.y+beatsLeading > c.bottom() {
			c.addPage()
		}

		number := fmt.Sprintf("%d.", item.Position)
		c.font(fontSans, "", beatsSize)
		c.text(marginX, c.y, number)

		x := marginX + beatsNumberCol
		remaining := c.width - marginX - x

		c.font(fontSans, "B", beatsSize)
		title := c.truncate(item.Title, remaining)
		c.text(x, c.y, title)

		// The premise rides the same line, in regular weight rather than a
		// lighter grey: this is read on a stool in the dark, so contrast is
		// not the thing to spend on hierarchy.
		if premise := strings.TrimSpace(item.Premise); premise != "" {
			used := c.measure(title)
			c.font(fontSans, "", beatsSize)
			if space := remaining - used - 12; space > 40 {
				c.text(x+used+12, c.y, c.truncate("— "+premise, space))
			}
		}

		c.y += beatsLeading
	}

	if c.pages > 1 {
		c.warnOverflow()
	}
}

// warnOverflow stamps the failure on the artifact itself. Spec §4.5: warn
// rather than paginate silently. The banner goes at the FOOT of page 1 —
// putting it at the top would push a beat onto the next page and make the
// warning the cause of the thing it warns about.
func (c *canvas) warnOverflow() {
	if c.err != nil {
		return
	}
	c.pdf.SetPage(1)
	y := c.height - marginY + 12

	c.pdf.SetTextColor(0, 0, 0)
	c.font(fontSans, "B", 10)
	c.text(marginX, y, fmt.Sprintf(
		"⚠ This beat sheet runs to %d pages — it is no longer glanceable. Cut bits, or print the full version to read.",
		c.pages,
	))
}

// full renders the rehearsal document: everything, in reading order.
func (c *canvas) full(doc Doc) {
	c.addPage()

	c.pdf.SetTextColor(0, 0, 0)
	c.font(fontSans, "B", fullTitleSize)
	c.text(marginX, c.y, doc.Name)
	c.y += fullTitleSize + 5

	c.font(fontSans, "", fullPremiseSize)
	c.text(marginX, c.y, meta(doc))
	c.y += fullPremiseSize + 8

	c.rule(c.y)
	c.y += 16

	if len(doc.Items) == 0 {
		c.font(fontSans, "", fullBitSize)
		c.text(marginX, c.y, "This setlist has no bits in it.")
		return
	}

	for i, item := range doc.Items {
		c.bit(item)
		if i < len(doc.Items)-1 {
			c.y += 10
		}
	}
}

func (c *canvas) bit(item Item) {
	heading := fmt.Sprintf("%d. %s", item.Position, item.Title)
	if item.Archived {
		// Spec §4.1: an archived bit stays on the setlist and still counts.
		// Saying so on the page stops it reading as a live bit.
		heading += "  [archived]"
	}

	c.font(fontSans, "B", fullBitSize)
	headingLines := c.wrap(heading, c.contentWidth()-70)

	var premiseLines []string
	if premise := strings.TrimSpace(item.Premise); premise != "" {
		c.font(fontSans, "", fullPremiseSize)
		premiseLines = c.wrap(premise, c.contentWidth())
	}

	// Guarded rather than handed straight to wrap: splitting "" yields one
	// empty line, and a bit with no body would print a blank line's worth of
	// gap that reads as a rendering fault rather than as an empty bit.
	var bodyLines []string
	if body := strings.TrimRight(item.Body, "\n"); strings.TrimSpace(body) != "" {
		c.font(fontMono, "", fullBodySize)
		bodyLines = c.wrap(body, c.contentWidth())
	}

	// Keep a bit's heading with the start of its body. Breaking between them
	// leaves a title stranded at the foot of a page, which is exactly the
	// thing you cannot use while flipping pages backstage.
	needed := float64(len(headingLines))*(fullBitSize+3) +
		float64(len(premiseLines))*(fullPremiseSize+3) +
		minFloat(float64(len(bodyLines)), 2)*fullBodyLeading + 8
	if c.y+needed > c.bottom() {
		c.addPage()
	}

	c.font(fontSans, "B", fullBitSize)
	for _, line := range headingLines {
		c.text(marginX, c.y, line)
		c.y += fullBitSize + 3
	}

	if item.DurationSec > 0 {
		c.font(fontSans, "", fullPremiseSize)
		runtime := formatDuration(item.DurationSec)
		c.text(c.width-marginX-c.measure(runtime),
			c.y-float64(len(headingLines))*(fullBitSize+3), runtime)
	}

	if len(premiseLines) > 0 {
		c.font(fontSans, "", fullPremiseSize)
		for _, line := range premiseLines {
			c.text(marginX, c.y, line)
			c.y += fullPremiseSize + 3
		}
	}

	c.y += 4
	c.font(fontMono, "", fullBodySize)
	for _, line := range bodyLines {
		if c.y+fullBodyLeading > c.bottom() {
			c.addPage()
			c.font(fontMono, "", fullBodySize)
		}
		c.text(marginX, c.y, line)
		c.y += fullBodyLeading
	}
}

// meta is the line under the name on both documents: what this set runs to,
// and against what. Both numbers are the server's (spec §4.3).
func meta(doc Doc) string {
	parts := []string{
		fmt.Sprintf("%d %s", len(doc.Items), plural(len(doc.Items), "bit", "bits")),
		formatDuration(doc.TotalSec),
	}
	if doc.TargetSec > 0 {
		delta := doc.TotalSec - doc.TargetSec
		switch {
		case delta > 0:
			parts = append(parts, fmt.Sprintf("target %s (%s over)",
				formatDuration(doc.TargetSec), formatDuration(delta)))
		case delta < 0:
			parts = append(parts, fmt.Sprintf("target %s (%s under)",
				formatDuration(doc.TargetSec), formatDuration(-delta)))
		default:
			parts = append(parts, fmt.Sprintf("target %s (exact)",
				formatDuration(doc.TargetSec)))
		}
	}
	if !doc.Now.IsZero() {
		parts = append(parts, doc.Now.Format("2 Jan 2006"))
	}
	return strings.Join(parts, "  ·  ")
}

// formatDuration matches the app's own mm:ss (web/src/lib/format.ts): nothing
// in v1 runs past the two-hour cap, so an hours field would be a column of
// zeroes.
func formatDuration(seconds int32) string {
	if seconds < 0 {
		seconds = -seconds
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
