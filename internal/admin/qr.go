package admin

import (
	"fmt"
	"net/http"
	"strings"

	"rsc.io/qr"

	"static-share/internal/store"
)

// qrCode is a QR code as shapes for an SVG. One unit is one module, the small square that the
// code is made of.
type qrCode struct {
	Size int    `json:"size"` // with the empty border
	Path string `json:"path"` // the dark modules

	// The icon goes in an empty square in the middle.
	MarkAt   float64 `json:"markAt,omitempty"`
	MarkSize float64 `json:"markSize,omitempty"`
}

const quietZone = 4 // modules around the code that the standard asks for

// newQR makes the code for a link. With an icon it uses strong error correction, so a
// phone can read the code without the modules in the middle.
func newQR(link string, icon bool) (*qrCode, error) {
	level := qr.M
	if icon {
		level = qr.H
	}
	code, err := qr.Encode(link, level)
	if err != nil {
		return nil, err
	}
	// Codes above this size have a mark in the middle that helps scanners, so a long link uses the
	// next level if that keeps the code smaller. It recovers 25% instead of 30%.
	const noMiddleMark = 41
	if icon && code.Size > noMiddleMark {
		if smaller, err := qr.Encode(link, qr.Q); err == nil && smaller.Size <= noMiddleMark {
			code = smaller
		}
	}
	q := &qrCode{Size: code.Size + 2*quietZone}
	gap := 0 // the side of the empty square
	if icon {
		gap = code.Size * 24 / 100
		if (code.Size-gap)%2 != 0 {
			gap++
		}
		q.MarkSize = float64(gap) - 1.5
		q.MarkAt = (float64(q.Size) - q.MarkSize) / 2
	}
	from := (code.Size - gap) / 2
	inGap := func(n int) bool { return n >= from && n < from+gap }

	var b strings.Builder
	for y := range code.Size {
		for x := 0; x < code.Size; x++ {
			start := x
			for x < code.Size && code.Black(x, y) && !(inGap(x) && inGap(y)) {
				x++
			}
			if x > start { // neighbours become one shape, so no hairline shows between them
				fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", start+quietZone, y+quietZone, x-start, x-start)
			}
		}
	}
	q.Path = b.String()
	return q, nil
}

// qrCodes sends the code for the site's link, with and without room for an icon. The browser draws
// it, because it can draw every kind of icon.
func (h *Handler) qrCodes(w http.ResponseWriter, r *http.Request) {
	site, err := h.sites.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	link := h.link(site)
	if link == "" {
		h.failed(w, r, store.ErrNotFound)
		return
	}
	plain, err := newQR(link, false)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	marked, err := newQR(link, true)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, map[string]*qrCode{"plain": plain, "marked": marked})
}
