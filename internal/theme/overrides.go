package theme

import "encoding/json"

// The names are stable keys in saved themes and the appearance editor.
type Role uint8

const (
	TitleBar Role = iota
	Popup
	Field
	BodyText
	MutedText
	Border
	Divider
	Hover
	Selection
	Focus
	Scrollbar
	Success
	Overdue
	Danger
	Today
	Holiday
	Workday
	roleCount
)

var roleInfo = [roleCount]struct {
	key   string
	color func(*Palette) *uint32
}{
	TitleBar:  {"titleBar", func(p *Palette) *uint32 { return &p.TitleBar }},
	Popup:     {"popup", func(p *Palette) *uint32 { return &p.Popup }},
	Field:     {"field", func(p *Palette) *uint32 { return &p.Field }},
	BodyText:  {"bodyText", func(p *Palette) *uint32 { return &p.Text }},
	MutedText: {"mutedText", func(p *Palette) *uint32 { return &p.Muted }},
	Border:    {"border", func(p *Palette) *uint32 { return &p.Border }},
	Divider:   {"divider", func(p *Palette) *uint32 { return &p.Divider }},
	Hover:     {"hover", func(p *Palette) *uint32 { return &p.Hover }},
	Selection: {"selection", func(p *Palette) *uint32 { return &p.AccentSoft }},
	Focus:     {"focus", func(p *Palette) *uint32 { return &p.Focus }},
	Scrollbar: {"scrollbar", func(p *Palette) *uint32 { return &p.Scrollbar }},
	Success:   {"success", func(p *Palette) *uint32 { return &p.Success }},
	Overdue:   {"overdue", func(p *Palette) *uint32 { return &p.Overdue }},
	Danger:    {"danger", func(p *Palette) *uint32 { return &p.DangerFill }},
	Today:     {"today", func(p *Palette) *uint32 { return &p.Today }},
	Holiday:   {"holiday", func(p *Palette) *uint32 { return &p.Holiday }},
	Workday:   {"workday", func(p *Palette) *uint32 { return &p.Workday }},
}

func (r Role) Key() string { return roleInfo[r].key }

func (p *Palette) Color(r Role) uint32 { return *roleInfo[r].color(p) }

// Override's zero value follows the rest of the theme. Pure black is a
// distinct, explicit choice. Keeping the value comparable lets windows and
// settings snapshots detect changes without sharing mutable state.
type Override struct {
	RGB uint32
	Set bool
}

func (o Override) Or(fallback uint32) uint32 {
	if o.Set {
		return o.RGB
	}
	return fallback
}

type Overrides [roleCount]Override

func (o Overrides) MarshalJSON() ([]byte, error) {
	values := make(map[string]uint32)
	for r, setting := range o {
		if setting.Set {
			values[Role(r).Key()] = setting.RGB
		}
	}
	return json.Marshal(values)
}

func (o *Overrides) UnmarshalJSON(data []byte) error {
	var values map[string]*uint32
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	var next Overrides
	for r := range next {
		if value := values[Role(r).Key()]; value != nil {
			next[r] = Override{RGB: *value, Set: true}
		}
	}
	*o = next
	return nil
}
