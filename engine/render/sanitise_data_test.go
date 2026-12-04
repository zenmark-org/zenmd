package render

import (
	"strings"
	"testing"
)

const svgDataURL = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciPjwvc3ZnPg=="

// An SVG as an image is how a static figure is shown; it never runs script.
func TestDataSVGImage(t *testing.T) {
	for _, in := range []string{
		`<div><img src="` + svgDataURL + `" alt="Flow"></div>`,
		`<img alt="x" src="` + svgDataURL + `">`,
	} {
		got := scopedSanitise(in, nil)
		if !strings.Contains(got, `src="`+svgDataURL+`"`) {
			t.Errorf("the data SVG image was dropped:\n in  %s\n out %s", in, got)
		}
	}
	// Through the layout policy too.
	if got := scopedSanitiseWith(`<img src="`+svgDataURL+`" alt="a">`, nil, layoutPolicy); !strings.Contains(got, svgDataURL) {
		t.Errorf("layout policy: %s", got)
	}
}

func TestDataSVGElsewhereRefused(t *testing.T) {
	for _, in := range []string{
		`<a href="` + svgDataURL + `">x</a>`,
		`<a href="DATA:image/svg+xml;base64,AAAA">x</a>`,
		`<p style="background:url(` + svgDataURL + `)">x</p>`,
		`<video src="` + svgDataURL + `"></video><audio src="` + svgDataURL + `"></audio>`,
		`<object data="` + svgDataURL + `"></object><embed src="` + svgDataURL + `">`,
		`<iframe src="` + svgDataURL + `"></iframe>`,
		`<img src="https://e.com/a.png" srcset="` + svgDataURL + ` 1x">`,
		`<svg><image href="` + svgDataURL + `"></image></svg>`,
	} {
		got := scopedSanitise(in, nil)
		if strings.Contains(strings.ToLower(got), "data:") {
			t.Errorf("a data: URL survived:\n in  %s\n out %s", in, got)
		}
	}
}

func TestOtherDataImageRefused(t *testing.T) {
	for _, in := range []string{
		`<img src="data:image/png;base64,AAAA">`,
		`<img src="data:image/svg+xml,%3Csvg%3E%3C/svg%3E">`,
		`<img src="data:image/svg+xml;utf8,<svg></svg>">`,
		`<img src="data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==">`,
		`<img src="data:image/svg+xml;charset=utf-8;base64,AAAA">`,
		`<img src="data:image/svg+xml;base64,AA AA">`,
	} {
		got := scopedSanitise(in, nil)
		if strings.Contains(got, "data:") || strings.Contains(got, "onerror") {
			t.Errorf("not refused:\n in  %s\n out %s", in, got)
		}
	}
}

func TestDataSVGImageKeepsHandlersOut(t *testing.T) {
	got := scopedSanitise(`<img src="`+svgDataURL+`" onerror="alert(1)" onload="alert(2)">`, nil)
	if strings.Contains(got, "onerror") || strings.Contains(got, "onload") || !strings.Contains(got, svgDataURL) {
		t.Errorf("%s", got)
	}
}
