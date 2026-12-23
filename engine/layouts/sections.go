package layouts

import (
	"html/template"
	"strings"

	"golang.org/x/net/html"
)

// Section is a part of the page: an h2 heading and what follows it, up to the
// next h2. The text before the first h2 is a section with no ID and no Text.
type Section struct {
	ID, Text string
	HTML     template.HTML // the heading included
}

var voidElements = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true,
	"input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true}

// Sections splits Body at its h2 headings, so a layout can place the parts of
// a page. An h2 inside another element does not split. The HTML of the
// sections, put together, is Body.
func (d *Data) Sections() []Section {
	body := string(d.Body())
	var out []Section
	var text strings.Builder
	cur := Section{}
	start, pos, depth := 0, 0, 0
	heading := false
	flush := func(end int) {
		if strings.TrimSpace(body[start:end]) != "" {
			cur.HTML = template.HTML(body[start:end])
			out = append(out, cur)
			start = end
		}
	}
	z := html.NewTokenizer(strings.NewReader(body))
	for {
		typ := z.Next()
		if typ == html.ErrorToken {
			break
		}
		at := pos
		pos += len(z.Raw())
		switch typ {
		case html.StartTagToken:
			name, more := z.TagName()
			tag := string(name)
			if voidElements[tag] {
				continue
			}
			if tag == "h2" && depth == 0 {
				flush(at)
				cur, heading = Section{}, true
				text.Reset()
				for more {
					var k, v []byte
					k, v, more = z.TagAttr()
					if string(k) == "id" {
						cur.ID = string(v)
					}
				}
			}
			depth++
		case html.TextToken:
			if heading {
				text.Write(z.Text())
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			if voidElements[string(name)] {
				continue
			}
			depth = max(0, depth-1)
			if heading && depth == 0 {
				cur.Text, heading = strings.Join(strings.Fields(text.String()), " "), false
			}
		}
	}
	flush(len(body))
	return out
}
