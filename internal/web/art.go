package web

import "html/template"

// Closed draws a laptop with its curtains closed and a lock in front, for a site with a gate.
func Closed() template.HTML {
	return `<div class="stage" aria-hidden="true"><div class="screen"><i class="curtain"></i><i class="curtain"></i>` +
		`<svg viewBox="80 42 40 50"><path d="M91 64v-8a9 9 0 0 1 18 0v8" fill="none" stroke="#d8bd62" stroke-width="5"/>` +
		`<rect x="84" y="62" width="32" height="26" rx="7" fill="#f8e3a3"/><circle cx="100" cy="75" r="3.5" fill="#6d5410"/></svg>` +
		`</div><i class="base"></i></div>`
}

// Blind draws a laptop with its blind down, for a link that does not work.
func Blind() template.HTML {
	return `<svg class="scene" viewBox="0 0 200 144" aria-hidden="true"><rect x="18" y="14" width="164" height="112" rx="14" fill="#dfd4f5"/>` +
		`<path d="M18 34h164M18 54h164M18 74h164M18 94h164M18 112h164" stroke="#cdbdec" stroke-width="5"/>` +
		`<rect x="18" y="14" width="164" height="112" rx="14" fill="none" stroke="var(--frame)" stroke-width="7"/>` +
		`<rect x="8" y="126" width="184" height="12" rx="6" fill="var(--frame)"/></svg>`
}
