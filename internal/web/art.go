package web

import "html/template"

// Scene draws the app's one picture, a display window. "open" shows a view, "gate" has its
// curtains drawn and "gone" has its blind down.
func Scene(kind string) template.HTML {
	const (
		start = `<svg class="w-50 max-w-full text-[var(--frame)]" viewBox="0 0 200 144" aria-hidden="true">`
		end   = `<rect x="18" y="14" width="164" height="112" rx="14" fill="none" stroke="currentColor" stroke-width="7"/>` +
			`<rect x="8" y="126" width="184" height="12" rx="6" fill="currentColor"/></svg>`
		view = `<rect x="18" y="14" width="164" height="112" rx="14" fill="#c8e2f6"/><circle cx="140" cy="48" r="13" fill="#f8e9b0"/>` +
			`<path d="M18 108q34-34 70-8t94-14v26a14 14 0 0 1-14 14H32a14 14 0 0 1-14-14z" fill="#c9ead6"/>`
		curtains = `<rect x="18" y="14" width="164" height="112" rx="14" fill="#f8d0da"/>` +
			`<path d="M40 14v112M60 14v112M80 14v112M120 14v112M140 14v112M160 14v112" stroke="#eeb4c3" stroke-width="5"/>` +
			`<path d="M100 14v112" stroke="#e08fa5" stroke-width="3"/>` +
			`<path d="M91 64v-8a9 9 0 0 1 18 0v8" fill="none" stroke="#d8bd62" stroke-width="5"/>` +
			`<rect x="84" y="62" width="32" height="26" rx="7" fill="#f8e9b0"/><circle cx="100" cy="75" r="3.5" fill="#6d5410"/>`
		blind = `<rect x="18" y="14" width="164" height="112" rx="14" fill="#dfd4f5"/>` +
			`<path d="M18 34h164M18 54h164M18 74h164M18 94h164M18 112h164" stroke="#cdbdec" stroke-width="5"/>`
	)
	switch kind {
	case "gate":
		return start + curtains + end
	case "gone":
		return start + blind + end
	}
	return start + view + end
}

// icons are drawn on a 24 by 24 grid with a 2 wide line.
var icons = map[string]template.HTML{
	"copy":    `<rect x="9" y="9" width="11" height="11" rx="2.5"/><path d="M5 15V6.5A2.5 2.5 0 0 1 7.5 4H15"/>`,
	"open":    `<path d="M14 4h6v6M20 4l-9 9M18 14v4a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4"/>`,
	"share":   `<path d="M12 15V4M8 7.5 12 4l4 3.5M6 12v6a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2v-6"/>`,
	"plus":    `<path d="M12 5v14M5 12h14"/>`,
	"adjust":  `<path d="M4 7h10M18 7h2M4 17h2M10 17h10"/><circle cx="16" cy="7" r="2"/><circle cx="8" cy="17" r="2"/>`,
	"next":    `<path d="m9 6 6 6-6 6"/>`,
	"back":    `<path d="m15 6-6 6 6 6"/>`,
	"file":    `<path d="M13 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V9zM13 3v6h6"/>`,
	"lock":    `<rect x="5" y="11" width="14" height="9" rx="2.5"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>`,
	"link":    `<path d="M10 13a4 4 0 0 0 6 .5l2.500-2.500a4 4 0 0 0-5.700-5.700L11.500 6.600M14 11a4 4 0 0 0-6-.5l-2.500 2.500a4 4 0 0 0 5.700 5.700l1.300-1.300"/>`,
	"pen":     `<path d="M4 20h4L19 9l-4-4L4 16z"/>`,
	"power":   `<path d="M12 4v8M7 7a7 7 0 1 0 10 0"/>`,
	"renew":   `<path d="M20 11a8 8 0 0 0-14-4L4 9M4 4v5h5M4 13a8 8 0 0 0 14 4l2-2M20 20v-5h-5"/>`,
	"bin":     `<path d="M5 7h14M10 7V4h4v3M7 7l1 13h8l1-13"/>`,
	"spark":   `<path d="M12 4l1.800 5.200L19 11l-5.200 1.800L12 18l-1.800-5.200L5 11l5.200-1.800z"/>`,
	"qr":      `<rect x="4" y="4" width="6" height="6" rx="1"/><rect x="14" y="4" width="6" height="6" rx="1"/><rect x="4" y="14" width="6" height="6" rx="1"/><path d="M14 14h2v2M20 14v2h-2v4M14 20h1"/>`,
	"picture": `<rect x="4" y="4" width="16" height="16" rx="4"/><circle cx="9.5" cy="9.5" r="1.5"/><path d="m5 17 4.5-4 3 2.5L16 12l4 4"/>`,
	"down":    `<path d="M12 4v11M8 11.500l4 4 4-4M5 20h14"/>`,
	"check":   `<path d="m5 12.500 4.500 4.500L19 7.500"/>`,
}

// Icon draws a small line icon in the colour of the text around it.
func Icon(name string) template.HTML {
	body, ok := icons[name]
	if !ok {
		panic("web: no icon named " + name)
	}
	return `<svg class="size-5 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">` + body + `</svg>`
}
