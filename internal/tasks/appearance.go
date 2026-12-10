package tasks

const (
	DefaultFontSize = 14
	MinFontSize     = 12
	MaxFontSize     = 18
)

type FontStyle string

const (
	FontSystem    FontStyle = ""
	FontYaHei     FontStyle = "yahei"
	FontYaHeiBold FontStyle = "yahei-bold"
	FontDengXian  FontStyle = "dengxian"
	FontSimSun    FontStyle = "simsun"
)

// EffectiveFontSize returns the base UI font size in pixels at 100% Windows DPI.
// The zero value retains the default appearance for old databases and JSON.
func (s Settings) EffectiveFontSize() int {
	if s.FontSize == 0 {
		return DefaultFontSize
	}
	return s.FontSize
}
