package render

// DrawIcon renders a vector SVG icon tinted with the given 0xAARRGGBB color.
func DrawIcon(u *UIBuilder, name string, x, y, size float32, color uint32) {
	DrawSVGIcon(u, name, x, y, size, color)
}
