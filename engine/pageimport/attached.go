package pageimport

// Attached photos (engine/import-text-photos): the photos chosen with a text file. They are never sent to the agent:
// they are the page's cover and step pictures. In a draft, attached photo i of Options.Attached is the picture with
// Photo -1-i, so that it is not taken for a picture the text file links.

import (
	"bytes"
	"errors"
	"fmt"
	"image/jpeg"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Attached is a photo chosen with a text file, and what it is for.
type Attached struct {
	File string // a chosen photo
	Role string // "cover", "step" or "" (leave out)
	Step int    // 1-based, for "step"
}

// The roles of a chosen file (ui/import-window), beside RoleStep: read by the agent, or the dish photo. "" is not used.
const (
	RoleRecipe = "recipe"
	RoleDish   = "dish"
)

// Source is a chosen file and what it is for.
type Source struct {
	File string
	Role string // "recipe", "dish", "step" or ""
	Step int    // 1-based, for "step"
}

// Read are the files of the sources that the agent reads. No other file is ever put in a request.
func Read(sources []Source) []string {
	var out []string
	for _, s := range sources {
		if s.Role == RoleRecipe {
			out = append(out, s.File)
		}
	}
	return out
}

// SourcePictures are the sources that are pictures of the page: the photo for Options.Dish, and Options.Attached.
// image says the template has a picture field; without one, or with a text file, the dish photo is an attached cover.
func SourcePictures(sources []Source, kind Kind, image bool) (dish string, attached []Attached) {
	for _, s := range sources {
		switch {
		case s.Role == RoleRecipe:
		case s.Role == RoleDish && kind == KindPhotos && image:
			dish = s.File
		case s.Role == RoleDish:
			attached = append(attached, Attached{File: s.File, Role: RoleCover})
		default:
			attached = append(attached, Attached{File: s.File, Role: s.Role, Step: s.Step})
		}
	}
	return dish, attached
}

// Split separates a text file from the photos chosen with it, which become Options.Attached. Without a text file the
// files are the import's own and there are no photos.
func Split(files []string) (own, photos []string) {
	if !slices.ContainsFunc(files, func(f string) bool { return isExt(f, TextExts) }) {
		return files, nil
	}
	for _, f := range files {
		if isExt(f, PhotoExts) {
			photos = append(photos, f)
		} else {
			own = append(own, f)
		}
	}
	return own, photos
}

// DefaultRoles gives the dish photo, else the first one, the cover, and the others steps 1, 2 and so on in order. A
// photo past the last step is left out, and a note says so.
func DefaultRoles(photos []string, dish string, steps int) ([]Attached, []string) {
	cover := func(f string) bool { return dish != "" && filepath.Clean(f) == filepath.Clean(dish) }
	if dish != "" && !slices.ContainsFunc(photos, cover) {
		photos = append([]string{dish}, photos...)
	}
	out := make([]Attached, 0, len(photos))
	next := 1
	for i, f := range photos {
		a := Attached{File: f}
		switch {
		case cover(f) || dish == "" && i == 0:
			a.Role = RoleCover
		default:
			if next <= steps {
				a.Role, a.Step = RoleStep, next
			}
			next++
		}
		out = append(out, a)
	}
	return out, LeftOut(out, steps)
}

// LeftOut are the notes on the photos that have no role. The first of them would have been the step after the last one
// that has a photo.
func LeftOut(a []Attached, steps int) []string {
	var notes []string
	next := 1
	for _, x := range a {
		if x.Role == RoleStep {
			next = max(next, x.Step+1)
		}
	}
	for _, x := range a {
		if x.Role != "" {
			continue
		}
		why := "the page has no numbered steps"
		if steps > 0 {
			why = "the page has no step " + strconv.Itoa(max(next, steps+1))
			next = max(next, steps+1) + 1
		}
		notes = append(notes, fmt.Sprintf("%s is left out: %s.", filepath.Base(x.File), why))
	}
	return notes
}

// CheckRoles reports why the roles cannot be used on a page of so many steps. It names photos, never their folders.
// Two photos of one step are both kept.
func CheckRoles(a []Attached, steps int) error {
	covers := 0
	for _, x := range a {
		switch x.Role {
		case "":
		case RoleCover:
			if covers++; covers > 1 {
				return errors.New("Choose one cover.")
			}
		case RoleStep:
			if x.Step < 1 || x.Step > steps {
				return fmt.Errorf("%s: there is no step %d.", filepath.Base(x.File), x.Step)
			}
		default:
			return fmt.Errorf("%s: a photo is the cover, a step or left out.", filepath.Base(x.File))
		}
	}
	return nil
}

// attachedSource is the prepared photo of a chosen file, once its size is known to be small enough.
func (o Options) attachedSource(file string) ([]byte, error) {
	if !isExt(file, PhotoExts) {
		return nil, fmt.Errorf("%s is not a photo.", filepath.Base(file))
	}
	return o.linkedPhoto(linkedPicture{file: file})
}

// CheckPhoto reports why a photo cannot be attached: it cannot be read, or it is too large.
func (o Options) CheckPhoto(file string) error {
	_, err := o.attachedSource(file)
	return err
}

// DraftSource is the prepared picture that Picture.Photo of a draft names: an attached photo, else what PictureSource
// gives.
func (o Options) DraftSource(i int) ([]byte, error) {
	if i >= 0 {
		return o.PictureSource(i)
	}
	if k := -1 - i; k >= 0 && k < len(o.Attached) {
		return o.attachedSource(o.Attached[k].File)
	}
	return nil, errors.New("there is no such picture")
}

// Attach adds o.Attached to a draft that Parse made, those left out too. A picture the text file links, or the agent
// found, for a role that a photo has is not used, and the draft's notes say so. A cover takes the name of a page that has no picture yet.
func Attach(o Options, d *Draft) error {
	if o.NoPictures || len(o.Attached) == 0 {
		return nil
	}
	if err := CheckRoles(o.Attached, d.Steps); err != nil {
		return err
	}
	for _, a := range o.Attached {
		if err := o.CheckPhoto(a.File); err != nil {
			return err
		}
	}
	note := func(s string) {
		if !slices.Contains(d.Check, s) {
			d.Check = append(d.Check, s)
		}
	}
	// A text file's pictures have names; the ones found in photos do not.
	var linked []linkedPicture
	text := len(o.Files) > 0 && isExt(o.Files[0], TextExts)
	if text && len(d.Pictures) > 0 {
		var err error
		if linked, err = linkedPictures(o.Files[0]); err != nil {
			return err
		}
	}
	for i := range d.Pictures {
		p := &d.Pictures[i]
		if p.Role == "" || p.Photo < 0 || text && p.Photo >= len(linked) || !slices.ContainsFunc(o.Attached, func(a Attached) bool {
			return a.Role == p.Role && (p.Role == RoleCover || a.Step == p.Step)
		}) {
			continue
		}
		what := "the cover"
		if p.Role == RoleStep {
			what = "step " + strconv.Itoa(p.Step)
		}
		replaced := "the picture found"
		if text {
			replaced = oneLine(filepath.Base(linked[p.Photo].file), 80)
		}
		note(fmt.Sprintf("The attached photo replaces %s for %s", replaced, what))
		p.Role, p.Step = "", 0
	}
	for i, a := range o.Attached {
		step := 0
		if a.Role == RoleStep {
			step = a.Step
		}
		d.Pictures = append(d.Pictures, Picture{Photo: -1 - i, Box: [4]float64{0, 0, 1, 1}, Role: a.Role, Step: step})
	}
	if d.Folder != "" && hasCover(d.Pictures) && hasPicture(o.Root, d.Folder, d.Name) {
		wanted := d.Name
		o.CoverPicture = true
		d.Name = FreeName(o, d.Folder, wanted)
		note(fmt.Sprintf("%s has a picture already, so the name is %s", wanted, d.Name))
	}
	return nil
}

// FilesWithAttached is Files for a draft that may hold attached photos. Their files stand last before the page, in the
// order of the draft's pictures.
func FilesWithAttached(o Options, d Draft) (string, []File, error) {
	var linked, attached []Picture
	for _, p := range d.Pictures {
		switch {
		case p.Photo >= 0:
			linked = append(linked, p)
		case p.Role != "":
			attached = append(attached, p)
		}
	}
	d.Pictures = linked
	page, files, err := Files(o, d)
	if err != nil || o.NoPictures || len(attached) == 0 {
		return page, files, err
	}

	covers := 0
	for _, p := range append(slices.Clone(linked), attached...) {
		if p.Role == RoleCover {
			covers++
		}
	}
	if covers > 1 {
		return "", nil, errors.New("A page has one cover picture.")
	}
	name := strings.TrimSuffix(path.Base(page), ".md")
	if hasCover(attached) && hasPicture(o.Root, d.Folder, name) {
		with := o
		with.CoverPicture = true
		d.Name = FreeName(with, d.Folder, name)
		if page, files, err = Files(o, d); err != nil {
			return "", nil, err
		}
		name = strings.TrimSuffix(path.Base(page), ".md")
	}
	t, err := load(o)
	if err != nil {
		return "", nil, err
	}

	last := files[len(files)-1] // the page
	files = files[:len(files)-1]
	taken := map[string]bool{}
	for _, f := range files {
		taken[strings.TrimSuffix(path.Base(f.Path), path.Ext(f.Path))] = true
	}
	up := ""
	if d.Folder != "." {
		up = strings.Repeat("../", strings.Count(d.Folder, "/")+1)
	}
	links := map[int][]string{}
	for _, p := range attached {
		base, side := name, coverSide
		switch p.Role {
		case RoleCover:
		case RoleStep:
			// The step's number, else the next that is free, as for the other pictures.
			k := p.Step
			for taken[name+"-"+strconv.Itoa(k)] {
				k++
			}
			first := name + "-" + strconv.Itoa(k)
			base, side = first, stepSide
			for i := 2; taken[base] || hasPicture(o.Root, d.Folder, base) || exists(filepath.Join(o.Root, filepath.FromSlash(d.Folder), base+".md")); i++ {
				base = first + "-" + strconv.Itoa(i)
			}
		default:
			return "", nil, errors.New("A picture is the cover or a step.")
		}
		taken[base] = true
		b, err := o.cleanAttached(p.Photo, side)
		if err != nil {
			return "", nil, err
		}
		rel := path.Join(pictureDir, d.Folder, base+".jpeg")
		files = append(files, File{Path: rel, Size: len(b), data: b})
		if p.Role == RoleStep {
			links[p.Step] = append(links[p.Step], "!["+altText(p.Alt, p.Step)+"]("+up+linkEscape.Replace(rel)+")")
		}
	}
	if len(links) > 0 {
		text, err := linkSteps(string(last.data), stepHeading(t), links)
		if err != nil {
			return "", nil, err
		}
		last.data, last.Size = []byte(text), len(text)
	}
	return page, append(files, last), nil
}

// cleanAttached is the JPEG of an attached photo: the whole of it, cleaned and saved from its pixels alone.
func (o Options) cleanAttached(photo, side int) ([]byte, error) {
	data, err := o.DraftSource(photo)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(o.Attached[-1-photo].File)
	src, err := decodePicture(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	img, err := CleanPicture(src, Picture{Box: [4]float64{0, 0, 1, 1}}, side)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, fmt.Errorf("%s: it could not be saved", name)
	}
	return b.Bytes(), nil
}

// SaveWithAttached is Save for a draft that may hold attached photos: all of it is written, or nothing, and no file is
// replaced.
func SaveWithAttached(o Options, d Draft) (string, error) {
	page, files, err := FilesWithAttached(o, d)
	if err != nil {
		return "", err
	}
	var s saved
	done := false
	defer func() {
		if !done {
			s.undo()
		}
	}()
	for _, f := range files {
		if err := s.write(o.Root, f.Path, f.data); err != nil {
			return "", err
		}
	}
	done = true
	return page, nil
}
