// Package theme resolves saved interface colors into the paints shared by the
// desktop renderer and settings preview. All color values use 0xRRGGBB.
package theme

import "math"

type Colors struct {
	Background uint32    `json:"background"`
	Panel      uint32    `json:"panel"`
	Text       uint32    `json:"text"`
	Accent     uint32    `json:"accent"`
	Overrides  Overrides `json:"overrides,omitzero"`
}

func (c Colors) Valid() bool {
	if c.Background|c.Panel|c.Text|c.Accent > 0xffffff {
		return false
	}
	for _, o := range c.Overrides {
		if o.Set && o.RGB > 0xffffff {
			return false
		}
	}
	return true
}

const textContrast = 4.5

func (c Colors) Readable() bool {
	p := Custom(c).Palette()
	for _, bg := range contentSurfaces(p) {
		if Contrast(p.Ink, bg) < textContrast || Contrast(p.Text, bg) < textContrast || Contrast(p.Muted, bg) < textContrast {
			return false
		}
	}
	return true
}

func contentSurfaces(p Palette) [7]uint32 {
	return [7]uint32{p.Background, p.Panel, p.Popup, p.Hover, p.AccentSoft, p.AccentEdge, p.Pressed}
}

// Scheme is comparable so each window can cache the resolved palette. Its
// zero value is the built-in light scheme.
type Scheme struct {
	colors Colors
	custom bool
	Dark   bool
}

func BuiltIn(dark bool) Scheme { return Scheme{Dark: dark} }

func Custom(colors Colors) Scheme {
	return Scheme{colors: colors, custom: true, Dark: contrastingInk(colors.Panel) == 0xffffff}
}

func (s Scheme) Colors() Colors {
	if s.custom {
		return s.colors
	}
	p := s.builtInPalette()
	return Colors{Background: p.Background, Panel: p.Panel, Text: p.Ink, Accent: p.Accent}
}

type Palette struct {
	Background, Panel, TitleBar, Popup, Field           uint32
	Ink, Text, Muted, Faint, TitleInk, FieldInk         uint32
	FieldSelection                                      uint32
	Border, LightBorder, Divider, Hover, Pressed, Focus uint32
	Accent, AccentText, AccentSoft, AccentEdge          uint32
	AccentFill, OnAccent, AccentHover, AccentPressed    uint32
	Success, SuccessSoft, SuccessEdge                   uint32
	Danger, DangerSoft, DangerEdge, Overdue             uint32
	DangerFill, OnDanger, DangerHover, DangerPressed    uint32
	Today, Holiday, HolidaySoft, HolidayEdge            uint32
	Workday, WorkdaySoft, WorkdayEdge                   uint32
	Scrollbar, ScrollbarHover, ScrollbarActive          uint32
}

// Keep the original built-in palettes. Light uses Element Plus 2.11.8 Theme Chalk.
func (s Scheme) builtInPalette() (p Palette) {
	if s.Dark {
		p = Palette{
			Background: 0x101216, Panel: 0x191c23, Field: 0x14171d, Ink: 0xedf0f6, Text: 0xcbd2df, Muted: 0xa1acbe, Faint: 0x8d97aa,
			Border: 0x454d5d, LightBorder: 0x353c49, Divider: 0x303641, Hover: 0x252a34, Pressed: 0x31496b,
			Accent: 0x80b2ff, AccentText: 0xa1c6ff, AccentSoft: 0x202d43, AccentEdge: 0x3a5278,
			AccentFill: 0x2b60ae, OnAccent: 0xffffff, AccentHover: 0x2f67b4, AccentPressed: 0x204d8e,
			Success: 0x91d6a0, SuccessSoft: 0x22372d, SuccessEdge: 0x365744,
			Danger: 0xffa4af, DangerSoft: 0x3e2a32, DangerEdge: 0x613945,
			DangerFill: 0xa0374b, DangerHover: 0xb14659, DangerPressed: 0x782937,
			Scrollbar: 0x4a5364, ScrollbarHover: 0x667185,
		}
	} else {
		p = Palette{
			Background: 0xffffff, Panel: 0xffffff, Field: 0xffffff, Ink: 0x303133, Text: 0x606266, Muted: 0x909399, Faint: 0xa8abb2,
			Border: 0xdcdfe6, LightBorder: 0xe4e7ed, Divider: 0xebeef5, Hover: 0xf5f7fa, Pressed: 0xc6e2ff,
			Accent: 0x409eff, AccentText: 0x337ecc, AccentSoft: 0xecf5ff, AccentEdge: 0xd9ecff,
			AccentFill: 0x409eff, OnAccent: 0xffffff, AccentHover: 0x79bbff, AccentPressed: 0x337ecc,
			Success: 0x67c23a, SuccessSoft: 0xf0f9eb, SuccessEdge: 0xe1f3d8,
			Danger: 0xf56c6c, DangerSoft: 0xfef0f0, DangerEdge: 0xfde2e2,
			DangerFill: 0xf56c6c, DangerHover: 0xf89898, DangerPressed: 0xc45656,
			Scrollbar: 0xd3d5d9, ScrollbarHover: 0xb1b3b8,
		}
	}
	p.TitleBar, p.Popup, p.TitleInk, p.FieldInk = p.Background, p.Panel, p.Ink, p.Text
	p.FieldSelection = p.Pressed
	p.Focus, p.ScrollbarActive, p.OnDanger = p.Accent, p.Muted, 0xffffff
	p.Today, p.Overdue = p.AccentText, p.Danger
	p.Holiday, p.HolidaySoft, p.HolidayEdge = p.Danger, p.DangerSoft, p.DangerEdge
	p.Workday, p.WorkdaySoft, p.WorkdayEdge = p.AccentText, p.AccentSoft, p.AccentEdge
	return p
}

func (s Scheme) Palette() Palette {
	p := s.builtInPalette()
	if !s.custom {
		return p
	}
	c, o := s.colors, s.colors.Overrides
	p.Background, p.Panel, p.Ink = c.Background, c.Panel, c.Text
	p.TitleBar = o[TitleBar].Or(c.Background)
	p.TitleInk = approachContrast(c.Text, contrastingInk(p.TitleBar), textContrast, p.TitleBar)
	p.Popup, p.Field = o[Popup].Or(c.Panel), o[Field].Or(c.Panel)
	p.Hover = o[Hover].Or(readableTint(c.Panel, c.Text, c.Text, .07))
	p.AccentSoft = o[Selection].Or(readableTint(c.Panel, c.Accent, c.Text, .12))
	p.AccentEdge = readableTint(p.AccentSoft, c.Accent, c.Text, .20)
	p.Pressed = readableTint(p.AccentSoft, c.Accent, c.Text, .12)
	p.Divider = o[Divider].Or(mix(c.Panel, c.Text, .14))
	p.Border = o[Border].Or(mix(c.Panel, c.Text, .30))
	p.LightBorder = mix(c.Panel, p.Border, .70)
	p.Scrollbar = o[Scrollbar].Or(mix(c.Panel, c.Text, .36))
	p.ScrollbarHover, p.ScrollbarActive = mix(p.Scrollbar, c.Text, .25), mix(p.Scrollbar, c.Text, .50)

	surfaces := contentSurfaces(p)
	p.Text = o[BodyText].Or(approachContrast(mix(c.Text, c.Panel, .15), c.Text, textContrast, surfaces[:]...))
	p.Muted = o[MutedText].Or(approachContrast(mix(c.Text, c.Panel, .32), c.Text, textContrast, surfaces[:]...))
	p.Faint = approachContrast(mix(p.Muted, c.Panel, .25), c.Text, 3, surfaces[:]...)
	p.FieldInk = approachContrast(p.Text, contrastingInk(p.Field), textContrast, p.Field)
	p.FieldSelection = readableTint(p.Field, c.Accent, p.FieldInk, .35)
	if Contrast(p.FieldSelection, p.Field) < 1.15 {
		p.FieldSelection = readableTint(p.Field, p.FieldInk, p.FieldInk, .35)
	}
	p.Accent = approachContrast(c.Accent, c.Text, 3, surfaces[:]...)
	p.AccentText = approachContrast(c.Accent, c.Text, textContrast, surfaces[:]...)
	p.Focus = o[Focus].Or(p.Accent)
	p.AccentFill, p.OnAccent = c.Accent, contrastingInk(c.Accent)
	p.AccentHover = readableTint(c.Accent, p.OnAccent, p.OnAccent, .12)
	p.AccentPressed = readableTint(c.Accent, p.OnAccent, p.OnAccent, .23)

	semantic := func(base uint32) (ink, soft, edge uint32) {
		soft = mix(c.Panel, base, .12)
		return approachContrast(base, c.Text, textContrast, c.Background, c.Panel, p.Popup, p.Hover, p.AccentSoft, soft), soft, mix(c.Panel, base, .35)
	}
	p.Success, p.SuccessSoft, p.SuccessEdge = semantic(o[Success].Or(p.Success))
	p.Danger, p.DangerSoft, p.DangerEdge = semantic(o[Danger].Or(p.Danger))
	p.DangerFill = o[Danger].Or(p.DangerFill)
	p.OnDanger = contrastingInk(p.DangerFill)
	p.DangerHover = readableTint(p.DangerFill, p.OnDanger, p.OnDanger, .12)
	p.DangerPressed = readableTint(p.DangerFill, p.OnDanger, p.OnDanger, .23)
	p.Overdue = approachContrast(o[Overdue].Or(p.Overdue), c.Text, textContrast, surfaces[:]...)
	p.Today = approachContrast(o[Today].Or(p.AccentText), c.Text, textContrast, surfaces[:]...)
	p.Holiday, p.HolidaySoft, p.HolidayEdge = semantic(o[Holiday].Or(p.Holiday))
	p.Workday, p.WorkdaySoft, p.WorkdayEdge = semantic(o[Workday].Or(p.AccentText))
	return p
}

func readableTint(base, hue, ink uint32, amount float64) uint32 {
	return approachContrast(mix(base, hue, amount), base, textContrast, ink)
}

// A derived color moves back toward a known readable fallback if a requested
// tint would hide labels or focus outlines. The four user colors stay intact.
func approachContrast(color, fallback uint32, ratio float64, against ...uint32) uint32 {
	for step := range 8 {
		candidate := mix(color, fallback, float64(step)/8)
		ok := true
		for _, bg := range against {
			if Contrast(candidate, bg) < ratio {
				ok = false
				break
			}
		}
		if ok {
			return candidate
		}
	}
	return fallback
}

func mix(a, b uint32, t float64) uint32 {
	channel := func(shift int) uint32 {
		return uint32(math.Round(float64(a>>shift&255)*(1-t) + float64(b>>shift&255)*t))
	}
	return channel(16)<<16 | channel(8)<<8 | channel(0)
}

func contrastingInk(bg uint32) uint32 {
	if Contrast(0, bg) >= Contrast(0xffffff, bg) {
		return 0
	}
	return 0xffffff
}

// Contrast is the WCAG contrast ratio for two opaque sRGB colors.
func Contrast(a, b uint32) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + .05) / (min(la, lb) + .05)
}

var linear = func() (table [256]float64) {
	for i := range table {
		c := float64(i) / 255
		if c <= .04045 {
			table[i] = c / 12.92
		} else {
			table[i] = math.Pow((c+.055)/1.055, 2.4)
		}
	}
	return table
}()

func luminance(rgb uint32) float64 {
	return .2126*linear[rgb>>16&255] + .7152*linear[rgb>>8&255] + .0722*linear[rgb&255]
}
