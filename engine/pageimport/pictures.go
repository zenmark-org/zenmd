package pageimport

// Pictures of an import (engine/import-images): the cover and the step photos of a recipe. The agent only says where
// they are in a photo, and a text file says it by what it links. Zenmark cuts them out, cleans them and makes every
// path.

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// The roles of a picture. One with no role is not saved.
const (
	RoleCover = "cover"
	RoleStep  = "step"
)

const (
	maxPictures      = 12
	maxPicturePixels = 40_000_000
	coverSide        = 1600
	stepSide         = 1200
	minBox           = 0.05 // of a side of the photo
	borderTolerance  = 16   // of 255, per channel
	pictureDir       = "assets/images"
)

// pictureExts are the extensions engine/page-images looks for: a name with any of them is taken.
var pictureExts = []string{".jpeg", ".jpg", ".png", ".webp", ".avif", ".svg"}

// Picture is a picture found in what is imported.
type Picture struct {
	Photo int        `json:"photo"` // the index in Options.Files; for a text file, of the pictures it links
	Box   [4]float64 `json:"box"`   // left, top, width, height, 0–1 of the photo
	Role  string     `json:"role"`  // cover, step, or "" for none
	Step  int        `json:"step"`
	Alt   string     `json:"alt"`
}

var errOutside = errors.New("its box is outside the photo")

// cropRect is the box of p in pixels of b.
func cropRect(b image.Rectangle, box [4]float64) (image.Rectangle, error) {
	const slack = 0.001
	for _, v := range box {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return image.Rectangle{}, errOutside
		}
	}
	l, t, w, h := box[0], box[1], box[2], box[3]
	if l < -slack || t < -slack || w <= 0 || h <= 0 || l+w > 1+slack || t+h > 1+slack {
		return image.Rectangle{}, errOutside
	}
	px := func(v float64, size int) int { return int(math.Round(min(max(v, 0), 1) * float64(size))) }
	r := image.Rect(px(l, b.Dx()), px(t, b.Dy()), px(l+w, b.Dx()), px(t+h, b.Dy()))
	return r.Add(b.Min), nil
}

// CleanPicture cuts p out of src, on white, trims its plain border (at most 10% of each side) and scales it to at most
// maxSide on its long side. It never scales up and makes no new pixels.
func CleanPicture(src image.Image, p Picture, maxSide int) (image.Image, error) {
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > maxPicturePixels/b.Dy() {
		return nil, errors.New("the picture is larger than 40 megapixels")
	}
	r, err := cropRect(b, p.Box)
	if err != nil {
		return nil, err
	}
	if r.Dx() < 2 || r.Dy() < 2 {
		return nil, errors.New("it is too small")
	}
	flat := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), src, r.Min, draw.Over)
	in := trimBorder(flat)
	if in.Dx() < 2 || in.Dy() < 2 {
		return nil, errors.New("it is too small")
	}
	out := image.NewRGBA(image.Rect(0, 0, in.Dx(), in.Dy()))
	draw.Draw(out, out.Bounds(), flat, in.Min, draw.Src)
	return shrink(out, maxSide), nil
}

// trimBorder is img without the rows and columns at its edges that are one colour, at most 10% of each side.
func trimBorder(img *image.RGBA) image.Rectangle {
	in := img.Bounds()
	limit := [4]int{in.Dy() / 10, in.Dy() / 10, in.Dx() / 10, in.Dx() / 10} // top, bottom, left, right
	var cut [4]int
	var colour [4]color.RGBA
	// plain reports whether the line of n pixels from (x, y) by (dx, dy) is the colour c.
	plain := func(x, y, dx, dy, n int, c color.RGBA) bool {
		near := func(a, b uint8) bool { return int(a)-int(b) <= borderTolerance && int(b)-int(a) <= borderTolerance }
		for i := range n {
			v := img.RGBAAt(x+i*dx, y+i*dy)
			if !near(v.R, c.R) || !near(v.G, c.G) || !near(v.B, c.B) {
				return false
			}
		}
		return true
	}
	for more := true; more; {
		more = false
		for side := range 4 {
			if cut[side] >= limit[side] || in.Dx() < 2 || in.Dy() < 2 {
				continue
			}
			x, y, dx, dy, n := in.Min.X, in.Min.Y, 1, 0, in.Dx()
			switch side {
			case 1:
				y = in.Max.Y - 1
			case 2:
				dx, dy, n = 0, 1, in.Dy()
			case 3:
				x, dx, dy, n = in.Max.X-1, 0, 1, in.Dy()
			}
			if cut[side] == 0 {
				colour[side] = img.RGBAAt(x, y)
			}
			if !plain(x, y, dx, dy, n, colour[side]) {
				continue
			}
			switch side {
			case 0:
				in.Min.Y++
			case 1:
				in.Max.Y--
			case 2:
				in.Min.X++
			case 3:
				in.Max.X--
			}
			cut[side]++
			more = true
		}
	}
	return in
}

// decodePicture reads the size before the pixels.
func decodePicture(data []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("it is not a JPEG or PNG picture")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPicturePixels/cfg.Height {
		return nil, errors.New("it is larger than 40 megapixels")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("it could not be read")
	}
	return img, nil
}

// PictureSource is the prepared picture that Picture.Photo names: a chosen photo, or a picture a text file links.
func (o Options) PictureSource(i int) ([]byte, error) {
	kind, err := Accepts(o.Files, o.Dish)
	if err != nil {
		return nil, err
	}
	gone := errors.New("there is no such picture")
	if kind == KindPhotos {
		if i < 0 || i >= len(o.Files) || o.isDish(o.Files[i]) {
			return nil, gone
		}
		return o.photo(o.Files[i])
	}
	linked, err := linkedPictures(o.Files[0])
	if err != nil {
		return nil, err
	}
	if i < 0 || i >= len(linked) {
		return nil, gone
	}
	return o.linkedPhoto(linked[i])
}

func (o Options) isDish(f string) bool {
	return o.Dish != "" && filepath.Clean(f) == filepath.Clean(o.Dish)
}

// linkedPhoto prepares a picture a text file links, once its size is known to be small enough.
func (o Options) linkedPhoto(l linkedPicture) ([]byte, error) {
	switch strings.ToLower(filepath.Ext(l.file)) {
	case ".jpg", ".jpeg", ".png":
		data, err := readFile(l.file)
		if err != nil {
			return nil, err
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPicturePixels/cfg.Height {
			return nil, fmt.Errorf("%s: not a picture of at most 40 megapixels", filepath.Base(l.file))
		}
	}
	return o.photo(l.file)
}

// cut is the JPEG of p: cut, cleaned and saved from its pixels alone, so nothing else of the file comes along.
func (o Options) cut(p Picture) ([]byte, error) {
	data, err := o.PictureSource(p.Photo)
	if err != nil {
		return nil, err
	}
	src, err := decodePicture(data)
	if err != nil {
		return nil, err
	}
	side := stepSide
	if p.Role == RoleCover {
		side = coverSide
	}
	img, err := CleanPicture(src, p, side)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, errors.New("it could not be saved")
	}
	return b.Bytes(), nil
}

// altText is a description as the alt text of a markdown picture.
func altText(s string, step int) string {
	s = strings.TrimSpace(strings.NewReplacer("[", "", "]", "", "<", "", ">", "", `\`, "", "`", "").Replace(plainText(s)))
	s = oneLine(s, 200)
	if s != "" {
		return s
	}
	if step > 0 {
		return "Step " + strconv.Itoa(step)
	}
	return "Photo"
}

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

// answerPictures reads the agent's list. sent is the indexes in Options.Files of the photos the agent got, in order.
// A picture it cannot use is dropped and named in notes.
func answerPictures(raw any, sent []int) (out []Picture, notes []string) {
	list, ok := raw.([]any)
	if !ok {
		return nil, nil
	}
	drop := func(why string) {
		if n := "A picture was left out: " + why + "."; !slices.Contains(notes, n) {
			notes = append(notes, n)
		}
	}
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			drop("it was not described")
			continue
		}
		var p Picture
		photo := 0.0
		if v, given := m["photo"]; given {
			if photo, ok = number(v); !ok {
				photo = -1
			}
		}
		if photo < 0 || photo >= float64(len(sent)) || photo != math.Trunc(photo) {
			drop("it is not one of the photos")
			continue
		}
		p.Photo = sent[int(photo)]
		box, _ := m["box"].([]any)
		if len(box) != 4 {
			drop("its box is outside the photo")
			continue
		}
		valid := true
		for i, v := range box {
			p.Box[i], ok = number(v)
			valid = valid && ok
		}
		if _, err := cropRect(image.Rect(0, 0, 1000, 1000), p.Box); !valid || err != nil {
			drop("its box is outside the photo")
			continue
		}
		if p.Box[2] < minBox || p.Box[3] < minBox {
			drop("its box is too small")
			continue
		}
		role, _ := m["role"].(string)
		p.Role = strings.ToLower(strings.TrimSpace(role))
		if n, ok := number(m["step"]); ok && n >= 1 && n <= 1000 && n == math.Trunc(n) {
			p.Step = int(n)
		}
		if p.Role != RoleCover && (p.Role != RoleStep || p.Step == 0) {
			drop("its role is not cover or a numbered step")
			continue
		}
		alt, _ := m["alt"].(string)
		p.Alt = altText(alt, p.Step)
		if len(out) == maxPictures {
			drop("one import takes at most 12")
			continue
		}
		out = append(out, p)
	}
	return out, notes
}

// linkedPicture is a picture of a text file's own folder that the file links.
type linkedPicture struct {
	file, alt string
	line      int // of the text, from 0
}

// linkedPictures are the pictures the text file links that are regular files in its folder or below; no link leads
// out. Web addresses are not fetched. Code is not read.
func linkedPictures(file string) ([]linkedPicture, error) {
	s, err := readText(file)
	if err != nil {
		return nil, err
	}
	src := []byte(s)
	dir, err := filepath.EvalSymlinks(filepath.Dir(file))
	if err != nil {
		return nil, fmt.Errorf("%s could not be read.", filepath.Base(file))
	}
	var out []linkedPicture
	seen := map[string]bool{}
	_ = ast.Walk(parserMD.Parser().Parse(text.NewReader(src)), func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		img, ok := n.(*ast.Image)
		if !ok || !enter {
			return ast.WalkContinue, nil
		}
		dest := string(img.Destination)
		u, err := url.Parse(dest)
		if err == nil && (u.Scheme != "" || u.Host != "") {
			return ast.WalkContinue, nil
		}
		rel, err := url.PathUnescape(dest)
		if err != nil {
			rel = dest
		}
		if rel == "" || path.IsAbs(rel) || !filepath.IsLocal(filepath.FromSlash(path.Clean(rel))) || !isExt(rel, PhotoExts) {
			return ast.WalkContinue, nil
		}
		real, err := filepath.EvalSymlinks(filepath.Join(dir, filepath.FromSlash(path.Clean(rel))))
		if err != nil || seen[real] {
			return ast.WalkContinue, nil
		}
		if within, err := filepath.Rel(dir, real); err != nil || !filepath.IsLocal(within) || !isExt(real, PhotoExts) {
			return ast.WalkContinue, nil
		}
		if fi, err := os.Stat(real); err != nil || !fi.Mode().IsRegular() {
			return ast.WalkContinue, nil
		}
		seen[real] = true
		var alt strings.Builder
		for c := img.FirstChild(); c != nil; c = c.NextSibling() {
			if t, ok := c.(*ast.Text); ok {
				alt.Write(t.Segment.Value(src))
			}
		}
		// The line: where the address stands in the block that holds the picture.
		line := 0
		for p := img.Parent(); p != nil; p = p.Parent() {
			if p.Type() == ast.TypeBlock && p.Lines().Len() > 0 {
				start := p.Lines().At(0).Start
				if i := bytes.Index(src[start:], img.Destination); i >= 0 {
					start += i
				}
				line = bytes.Count(src[:start], []byte("\n"))
				break
			}
		}
		out = append(out, linkedPicture{real, alt.String(), line})
		return ast.WalkContinue, nil
	})
	return out, nil
}

// textPictures are the pictures a text file brings, with roles from where they stand: before the first section, the
// cover; in a step of the method, that step; elsewhere none.
func textPictures(o Options, heading string) (out []Picture, notes []string, err error) {
	linked, err := linkedPictures(o.Files[0])
	if err != nil {
		return nil, nil, err
	}
	s, err := readText(o.Files[0])
	if err != nil {
		return nil, nil, err
	}
	steps, section := findSteps(s, heading)
	for i, l := range linked {
		if len(out) == maxPictures {
			notes = append(notes, "A picture was left out: one import takes at most 12.")
			break
		}
		if _, err := o.linkedPhoto(l); err != nil {
			notes = append(notes, fmt.Sprintf("A picture was left out: %s could not be read.", oneLine(filepath.Base(l.file), 80)))
			continue
		}
		p := Picture{Photo: i, Box: [4]float64{0, 0, 1, 1}}
		if n := slices.IndexFunc(steps, func(s step) bool { return l.line >= s.first && l.line <= s.last }); n >= 0 {
			p.Role, p.Step = RoleStep, n+1
		} else if section < 0 || l.line < section {
			p.Role = RoleCover
		}
		p.Alt = altText(l.alt, p.Step)
		out = append(out, p)
	}
	return out, notes, nil
}

// step is one numbered step of a page: its lines, and where a picture goes under it.
type step struct {
	first, last int // lines from 0
	after       int // the line its first paragraph ends on
	indent      int // of its text
}

// findSteps are the items of the ordered lists under the heading, else of the first ordered list, and the line of the
// first heading below the title, -1 for none. Lines count from the start of s.
func findSteps(s, heading string) ([]step, int) {
	lines := strings.Split(s, "\n")
	skip := 0
	if len(lines) > 0 && strings.TrimRight(lines[0], "\r") == "---" {
		for i := 1; i < len(lines); i++ {
			if strings.TrimRight(lines[i], "\r") == "---" {
				skip = i + 1
				break
			}
		}
	}
	src := []byte(strings.Join(lines[skip:], "\n"))
	lineOf := func(at int) int { return skip + bytes.Count(src[:at], []byte("\n")) }
	doc := parserMD.Parser().Parse(text.NewReader(src))

	section, under := -1, false
	var found, first []ast.Node
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		switch v := n.(type) {
		case *ast.Heading:
			if v.Level > 2 {
				continue
			}
			var words []byte
			if v.Lines().Len() > 0 {
				seg := v.Lines().At(0)
				words = seg.Value(src)
				if v.Level == 2 && section < 0 {
					section = lineOf(seg.Start)
				}
			}
			under = v.Level == 2 && strings.EqualFold(strings.TrimSpace(string(words)), heading)
		case *ast.List:
			if !v.IsOrdered() {
				continue
			}
			for item := v.FirstChild(); item != nil; item = item.NextSibling() {
				if under {
					found = append(found, item)
				}
				if first == nil || first[0].Parent() == v {
					first = append(first, item)
				}
			}
		}
	}
	if len(found) == 0 {
		found = first
	}
	var out []step
	for _, item := range found {
		head := item.FirstChild()
		if head == nil || head.Type() != ast.TypeBlock || head.Lines().Len() == 0 {
			continue
		}
		start := head.Lines().At(0).Start
		end := start
		_ = ast.Walk(item, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
			if enter && n.Type() == ast.TypeBlock && n.Lines().Len() > 0 {
				end = max(end, n.Lines().At(n.Lines().Len()-1).Start)
			}
			return ast.WalkContinue, nil
		})
		out = append(out, step{
			first:  lineOf(start),
			last:   lineOf(end),
			after:  lineOf(head.Lines().At(head.Lines().Len() - 1).Start),
			indent: start - (bytes.LastIndexByte(src[:start], '\n') + 1),
		})
	}
	return out, section
}

// stepHeading is the template's section that holds the numbered steps.
func stepHeading(t template) string {
	for _, e := range t.checks.Structure {
		if e.Kind != "section" {
			continue
		}
		for _, c := range e.Contains {
			if c.Kind == "list" {
				return e.Text
			}
		}
	}
	return "Method"
}

// linkSteps puts a line with each picture under its step.
func linkSteps(page, heading string, links map[int][]string) (string, error) {
	steps, _ := findSteps(page, heading)
	lines := strings.Split(page, "\n")
	numbers := make([]int, 0, len(links))
	for n := range links {
		numbers = append(numbers, n)
	}
	// From the last step, so that the lines above keep their numbers.
	slices.Sort(numbers)
	for _, n := range slices.Backward(numbers) {
		if n < 1 || n > len(steps) {
			return "", fmt.Errorf("There is no step %d for a picture; choose another role for it.", n)
		}
		s := steps[n-1]
		var add []string
		for _, l := range links[n] {
			add = append(add, strings.Repeat(" ", s.indent)+l)
		}
		lines = slices.Insert(lines, s.after+1, add...)
	}
	return strings.Join(lines, "\n"), nil
}

// hasPicture reports whether folder's pictures hold one called name, whatever its extension and case.
func hasPicture(root, folder, name string) bool {
	entries, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(path.Join(pictureDir, folder))))
	for _, e := range entries {
		ext := path.Ext(e.Name())
		if strings.EqualFold(strings.TrimSuffix(e.Name(), ext), name) && slices.Contains(pictureExts, strings.ToLower(ext)) {
			return true
		}
	}
	return false
}

var linkEscape = strings.NewReplacer("%", "%25", " ", "%20", "(", "%28", ")", "%29", "#", "%23", "?", "%3F", "<", "%3C", ">", "%3E")

// pictureFiles are the files of the page's pictures, and the page with the steps' links. name is the page's.
func pictureFiles(o Options, t template, d Draft, name, page string) ([]File, string, error) {
	var files []File
	if o.NoPictures {
		return nil, page, nil
	}
	up := ""
	if d.Folder != "." {
		up = strings.Repeat("../", strings.Count(d.Folder, "/")+1)
	}
	taken := map[string]bool{}
	links := map[int][]string{}
	covers, count := 0, 0
	for _, p := range d.Pictures {
		if p.Role == "" {
			continue
		}
		if count++; count > maxPictures {
			return nil, "", errors.New("One import takes at most 12 pictures.")
		}
		var base string
		switch p.Role {
		case RoleCover:
			if covers++; covers > 1 || o.Dish != "" && t.image != "" {
				return nil, "", errors.New("A page has one cover picture.")
			}
			base = name
		case RoleStep:
			// The step's number, else the next that is free: of this import, then of the folder.
			k := p.Step
			for taken[name+"-"+strconv.Itoa(k)] {
				k++
			}
			first := name + "-" + strconv.Itoa(k)
			taken[first] = true
			base = first
			for i := 2; hasPicture(o.Root, d.Folder, base) || exists(filepath.Join(o.Root, filepath.FromSlash(d.Folder), base+".md")); i++ {
				base = first + "-" + strconv.Itoa(i)
			}
		default:
			return nil, "", errors.New("A picture is the cover or a step.")
		}
		b, err := o.cut(p)
		if err != nil {
			return nil, "", fmt.Errorf("A picture could not be cut out: %w", err)
		}
		rel := path.Join(pictureDir, d.Folder, base+".jpeg")
		files = append(files, File{Path: rel, Size: len(b), data: b})
		if p.Role == RoleStep {
			links[p.Step] = append(links[p.Step], "!["+altText(p.Alt, p.Step)+"]("+up+linkEscape.Replace(rel)+")")
		}
	}
	if len(links) > 0 {
		var err error
		if page, err = linkSteps(page, stepHeading(t), links); err != nil {
			return nil, "", err
		}
	}
	return files, page, nil
}

// hasCover reports whether a picture of the draft is its cover.
func hasCover(p []Picture) bool {
	return slices.ContainsFunc(p, func(p Picture) bool { return p.Role == RoleCover })
}
