package widgetsource

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A line of SVG text never wraps, and a model cannot see how long it comes out: sentences drawn as one run past the edge of the drawing and are cut off
// (conv_20261223115156). What is written out in the code can be measured roughly here; what a script places is measured by the frame (widgetframe/shell.js).

const textPastDrawing = "a line of SVG text is wider than its drawing and is cut off, since SVG text does not wrap: write sentences as HTML text, outside the SVG"

// narrowLetter is the width of a letter by its font size, taken on the small side: most text is wider, so a line that is said not to fit does not.
const narrowLetter = 0.44

var (
	svgDrawing = regexp.MustCompile(`(?is)<svg\b([^>]*)>(.*?)</svg\s*>`)
	svgText    = regexp.MustCompile(`(?is)<text\b([^>]*)>([^<]*)</text\s*>`)
	// placedOtherwise is what moves or sizes text in a way that is not worked out here.
	placedOtherwise = regexp.MustCompile(`(?i)\btransform\b|<svg\b|\btextLength\b`)
	fontSize        = regexp.MustCompile(`(?i)\bfont-size\s*(?:=\s*["']?|:)\s*([\d.]+)(?:px)?\s*(?:["';\s]|$)`)
	textAnchor      = regexp.MustCompile(`(?i)\btext-anchor\s*(?:=\s*["']?|:)\s*(middle|end)\b`)
	textX           = regexp.MustCompile(`(?i)(?:^|\s)x\s*=\s*["']?(-?[\d.]+)["'\s]`)
	viewBox         = regexp.MustCompile(`(?i)\bviewBox\s*=\s*["']\s*(-?[\d.]+)[\s,]+-?[\d.]+[\s,]+([\d.]+)[\s,]+[\d.]+\s*["']`)
)

// cutText is where a line of text written into an SVG runs past the drawing's side: the span of the first one, nil for none. Text whose place or size is not
// plain in the code is left alone, because a doubt costs another reply of the model.
func cutText(live string) []int {
	for _, d := range svgDrawing.FindAllStringSubmatchIndex(live, -1) {
		box, inside := numbers(viewBox, live[d[2]:d[3]]), live[d[4]:d[5]]
		if box == nil || placedOtherwise.MatchString(inside) {
			continue
		}
		for _, t := range svgText.FindAllStringSubmatchIndex(inside, -1) {
			if pastSides(inside[t[2]:t[3]], inside[t[4]:t[5]], box[0], box[0]+box[1]) {
				return []int{d[4] + t[0], d[4] + t[1]}
			}
		}
	}
	return nil
}

// pastSides says whether a text with these attributes, at its narrowest, passes the left or right side.
func pastSides(attrs, words string, left, right float64) bool {
	at, size := numbers(textX, attrs+" "), numbers(fontSize, attrs)
	if at == nil || size == nil || strings.Contains(words, "${") {
		return false
	}
	words = strings.Join(strings.Fields(html.UnescapeString(words)), " ")
	width := float64(utf8.RuneCountInString(words)) * size[0] * narrowLetter
	from := at[0]
	if m := textAnchor.FindStringSubmatch(attrs); m != nil {
		from -= width
		if strings.EqualFold(m[1], "middle") {
			from += width / 2
		}
	}
	return from < left || from+width > right
}

// numbers are the groups of the first match as numbers, nil when there is no match or one is no number.
func numbers(pattern *regexp.Regexp, text string) []float64 {
	m := pattern.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	out := make([]float64, 0, len(m)-1)
	for _, group := range m[1:] {
		n, err := strconv.ParseFloat(group, 64)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}
