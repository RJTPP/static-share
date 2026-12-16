// Package icon finds the icon of an uploaded site and checks images that the owner chooses.
package icon

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/net/html"
)

const (
	// MaxBytes is the largest image file that is accepted.
	MaxBytes  = 2 << 20
	minSide   = 48      // smaller ones would look blurry
	maxPixels = 8 << 20 // a small file can hold a huge picture, which takes up to 8 bytes a pixel
)

// Icon is a picture that is ready to show.
type Icon struct {
	Data []byte
	Type string // for the Content-Type header
	Fill bool   // a full picture, as opposed to a logo that needs space around it
}

var (
	ErrFormat = errors.New("icon: not a supported image")
	ErrSmall  = errors.New("icon: the image is too small")
	ErrLarge  = errors.New("icon: the image is too large")
)

// ReadUpload checks an image that the owner chose. It accepts the formats that the page names.
func ReadUpload(data []byte) (*Icon, error) {
	if bytes.HasPrefix(data, []byte("GIF8")) || bytes.HasPrefix(data, []byte{0, 0, 1, 0}) {
		return nil, ErrFormat
	}
	return Read(data)
}

// Read checks an image and works out how to show it.
func Read(data []byte) (*Icon, error) {
	switch {
	case len(data) > MaxBytes:
		return nil, ErrLarge
	case bytes.HasPrefix(data, []byte("\x89PNG")), bytes.HasPrefix(data, []byte("\xff\xd8\xff")), bytes.HasPrefix(data, []byte("GIF8")):
		return readBitmap(data)
	case len(data) > 16 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return readWebP(data)
	case bytes.HasPrefix(data, []byte{0, 0, 1, 0}):
		return readICO(data)
	}
	return readSVG(data)
}

func checkSize(w, h int) error {
	switch {
	case w < minSide || h < minSide:
		return ErrSmall
	case w > maxPixels/h:
		return ErrLarge
	}
	return nil
}

// decoding allows one picture at a time, because a decoded one can need much memory.
var decoding sync.Mutex

func readBitmap(data []byte) (*Icon, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFormat
	}
	if err := checkSize(config.Width, config.Height); err != nil {
		return nil, err
	}
	decoding.Lock()
	defer decoding.Unlock()
	picture, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFormat
	}
	return &Icon{data, "image/" + format, solidCorners(picture)}, nil
}

// solidCorners tells a full picture from a logo on a see-through background. Squircles and round
// icons have empty corners as well, and look right with space around them.
func solidCorners(p image.Image) bool {
	b := p.Bounds()
	for _, at := range []image.Point{b.Min, {b.Max.X - 1, b.Min.Y}, {b.Min.X, b.Max.Y - 1}, {b.Max.X - 1, b.Max.Y - 1}} {
		if _, _, _, alpha := p.At(at.X, at.Y).RGBA(); alpha < 0xf000 {
			return false
		}
	}
	return true
}

// readWebP reads the size from the header and checks that the file is complete. Go has no WebP
// decoder of its own, so any see-through part makes it a logo.
func readWebP(data []byte) (*Icon, error) {
	if len(data) < 30 || uint64(binary.LittleEndian.Uint32(data[4:]))+8 > uint64(len(data)) {
		return nil, ErrFormat
	}
	drawn := false
	for at := uint64(12); at+8 <= uint64(len(data)); {
		size := uint64(binary.LittleEndian.Uint32(data[at+4:]))
		if at+8+size > uint64(len(data)) {
			return nil, ErrFormat
		}
		kind := string(data[at : at+4])
		drawn = drawn || size > 0 && (kind == "VP8 " || kind == "VP8L" || kind == "ANMF")
		at += 8 + size + size%2
	}
	if !drawn {
		return nil, ErrFormat
	}
	var w, h int
	alpha := false
	switch string(data[12:16]) {
	case "VP8 ":
		w = int(binary.LittleEndian.Uint16(data[26:]) & 0x3fff)
		h = int(binary.LittleEndian.Uint16(data[28:]) & 0x3fff)
	case "VP8L":
		bits := binary.LittleEndian.Uint32(data[21:])
		w, h, alpha = int(bits&0x3fff)+1, int(bits>>14&0x3fff)+1, bits>>28&1 == 1
	case "VP8X":
		w = int(data[24]) | int(data[25])<<8 | int(data[26])<<16 + 1
		h = int(data[27]) | int(data[28])<<8 | int(data[29])<<16 + 1
		alpha = data[20]&0x10 != 0
	default:
		return nil, ErrFormat
	}
	if err := checkSize(w, h); err != nil {
		return nil, err
	}
	return &Icon{data, "image/webp", !alpha}, nil
}

// readICO takes the largest picture out of an .ico file.
func readICO(data []byte) (*Icon, error) {
	if len(data) < 6 {
		return nil, ErrFormat
	}
	var best []byte
	side := 0
	for i := range int(binary.LittleEndian.Uint16(data[4:])) {
		at := 6 + 16*i
		if at+16 > len(data) {
			return nil, ErrFormat
		}
		entry := data[at : at+16]
		w := int(entry[0])
		if w == 0 {
			w = 256
		}
		size, start := uint64(binary.LittleEndian.Uint32(entry[8:])), uint64(binary.LittleEndian.Uint32(entry[12:]))
		if w > side && size > 0 && start+size <= uint64(len(data)) {
			side, best = w, entry
		}
	}
	if best == nil {
		return nil, ErrFormat
	}
	if side < minSide {
		return nil, ErrSmall
	}
	size, start := binary.LittleEndian.Uint32(best[8:]), binary.LittleEndian.Uint32(best[12:])
	picture := data[start : start+size]
	if bytes.HasPrefix(picture, []byte("\x89PNG")) {
		return readBitmap(bytes.Clone(picture))
	}
	// Otherwise it is a bitmap: a header of 40 bytes and then the pixels.
	if len(picture) < 40 || binary.LittleEndian.Uint32(picture) != 40 {
		return nil, ErrFormat
	}
	if bits := int(binary.LittleEndian.Uint16(picture[14:])); bits == 0 || bits > 32 || len(picture)-40 < side*side*bits/8 {
		return nil, ErrFormat
	}
	// Keep the .ico format, with only this picture in it.
	one := append([]byte{0, 0, 1, 0, 1, 0}, best...)
	binary.LittleEndian.PutUint32(one[6+12:], 22)
	return &Icon{append(one, picture...), "image/x-icon", false}, nil
}

// byteOrderMark can stand at the start of a text file.
const byteOrderMark = "\uFEFF"

var (
	svgWidth  = regexp.MustCompile(`(?is)\swidth\s*=`)
	svgHeight = regexp.MustCompile(`(?is)\sheight\s*=`)
)

// wholeSVG reports whether the file is complete and a browser would draw it.
func wholeSVG(data []byte) bool {
	if bytes.Contains(data, []byte("<!ENTITY")) { // Go does not read these; browsers do
		return bytes.Contains(data, []byte("</svg>"))
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	root := false
	for {
		token, err := d.Token()
		if err == io.EOF {
			return root
		}
		if err != nil {
			return false
		}
		if t, ok := token.(xml.StartElement); ok && !root {
			if root = t.Name.Local == "svg" && t.Name.Space == "http://www.w3.org/2000/svg"; !root {
				return false
			}
		}
	}
}

// readSVG accepts an SVG as it is. It is only ever shown as an image, where browsers run no
// scripts and load nothing else.
func readSVG(data []byte) (*Icon, error) {
	if !wholeSVG(data) {
		return nil, ErrFormat
	}
	z := html.NewTokenizer(bytes.NewReader(data))
	at := 0
	for {
		kind := z.Next()
		raw := len(z.Raw())
		switch kind {
		case html.ErrorToken, html.EndTagToken:
			return nil, ErrFormat
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := string(z.Raw())
			token := z.Token()
			if token.Data != "svg" {
				return nil, ErrFormat
			}
			// Some browsers cannot draw an SVG into a download when it states no size.
			if !svgWidth.MatchString(tag) && !svgHeight.MatchString(tag) {
				cut := at + len("<svg")
				data = bytes.Join([][]byte{data[:cut], []byte(` width="512" height="512"`), data[cut:]}, nil)
			}
			return &Icon{data, "image/svg+xml", svgBackground(z, token)}, nil
		case html.TextToken:
			if text := strings.Trim(string(z.Raw()), " \t\r\n"+byteOrderMark); text != "" && text != "]>" { // the end of a DOCTYPE with definitions
				return nil, ErrFormat
			}
		}
		at += raw
	}
}

// svgBackground reports whether the first shape covers the whole picture.
func svgBackground(z *html.Tokenizer, root html.Token) bool {
	box := strings.FieldsFunc(attribute(root, "viewbox"), func(r rune) bool { return r == ' ' || r == ',' })
	width, height := attribute(root, "width"), attribute(root, "height")
	if len(box) == 4 {
		width, height = box[2], box[3]
	}
	for range 50 {
		switch z.Next() {
		case html.ErrorToken:
			return false
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			switch t.Data {
			case "g", "title", "desc", "defs", "style":
				continue
			case "rect":
				rounded := number(attribute(t, "rx")) > 0 || number(attribute(t, "ry")) > 0
				return !rounded && number(attribute(t, "x")) <= 0 && number(attribute(t, "y")) <= 0 &&
					attribute(t, "fill") != "none" &&
					covers(attribute(t, "width"), width) && covers(attribute(t, "height"), height)
			}
			return false
		}
	}
	return false
}

func covers(side, whole string) bool {
	return side == "100%" || number(whole) > 0 && number(side) >= number(whole)
}

func number(s string) float64 {
	n, _ := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "px"), 64)
	return n
}

func attribute(t html.Token, name string) string {
	for _, a := range t.Attr {
		if strings.EqualFold(a.Key, name) {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}
