package pdf

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/chromedp/cdproto/page"
)

// Length is a Puppeteer length: a number (px) or a string with px/in/cm/mm units. Stored in inches.
type Length float64

var unitsPerInch = map[string]float64{"px": 96, "in": 1, "cm": 2.54, "mm": 25.4}

func (l *Length) UnmarshalJSON(b []byte) error {
	var n float64
	if err := json.Unmarshal(b, &n); err == nil {
		*l = Length(n / 96)
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("invalid length %s", b)
	}
	v, err := ParseLength(s)
	if err != nil {
		return err
	}
	*l = v
	return nil
}

func ParseLength(s string) (Length, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	unit := "px"
	if len(s) > 2 {
		if _, ok := unitsPerInch[s[len(s)-2:]]; ok {
			unit, s = s[len(s)-2:], s[:len(s)-2]
		}
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, fmt.Errorf("invalid length %q", s)
	}
	return Length(n / unitsPerInch[unit]), nil
}

// Paper sizes in inches (width, height), matching Puppeteer.
var paperFormats = map[string][2]float64{
	"letter":  {8.5, 11},
	"legal":   {8.5, 14},
	"tabloid": {11, 17},
	"ledger":  {17, 11},
	"a0":      {33.1102, 46.811},
	"a1":      {23.3858, 33.1102},
	"a2":      {16.5354, 23.3858},
	"a3":      {11.6929, 16.5354},
	"a4":      {8.2677, 11.6929},
	"a5":      {5.8268, 8.2677},
	"a6":      {4.1339, 5.8268},
}

func defaultMargin() *Margin {
	m := Length(5 / 25.4)
	return &Margin{Top: &m, Bottom: &m, Left: &m, Right: &m}
}

// BuildPrintParams converts Puppeteer-style options to CDP params, applying service defaults (A4, 5mm margins).
func BuildPrintParams(o *Options) (*page.PrintToPDFParams, error) {
	if o == nil {
		o = &Options{}
	}
	format := o.Format
	if format == "" {
		format = "A4"
	}
	size, ok := paperFormats[strings.ToLower(format)]
	if !ok {
		return nil, fmt.Errorf("unknown paper format %q", o.Format)
	}
	w, h := size[0], size[1]
	if o.Width != nil {
		w = float64(*o.Width)
	}
	if o.Height != nil {
		h = float64(*o.Height)
	}

	m := o.Margin
	if m == nil {
		m = defaultMargin()
	}
	scale := o.Scale
	if scale == 0 {
		scale = 1
	}

	p := &page.PrintToPDFParams{
		PaperWidth:          w,
		PaperHeight:         h,
		Scale:               scale,
		Landscape:           &o.Landscape,
		PrintBackground:     &o.PrintBackground,
		DisplayHeaderFooter: &o.DisplayHeaderFooter,
		PreferCSSPageSize:   &o.PreferCSSPageSize,
		MarginTop:           inches(m.Top),
		MarginBottom:        inches(m.Bottom),
		MarginLeft:          inches(m.Left),
		MarginRight:         inches(m.Right),
		PageRanges:          o.PageRanges,
	}
	if o.DisplayHeaderFooter {
		p.HeaderTemplate, p.FooterTemplate = o.HeaderTemplate, o.FooterTemplate
	}
	return p, nil
}

// inches returns a non-nil pointer so unset margins are 0 (Puppeteer behavior), not Chrome's 1cm.
func inches(l *Length) *float64 {
	v := 0.0
	if l != nil {
		v = float64(*l)
	}
	return &v
}
