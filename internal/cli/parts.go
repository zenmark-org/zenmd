package cli

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/zenmark-org/zenmd/engine/parts"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

const partsUsage = `Usage: zenmd parts [<file>] [--folder <dir>] [--group G] [--status S[,S]] [--json | --csv]

Print a hardware project's parts list and its totals. Without a file it reads the bom plugin's src
option of the folder (the current folder by default), else hardware/parts.yml.

  --folder <dir>   the project folder
  --group G        only the parts of group G
  --status S[,S]   only the parts that are needed, ordered or have
  --json           print the parts, the problems and the totals as JSON
  --csv            print the parts as CSV, with every column

Problems in the file go to stderr. Exit code 1 when one is an error (an unreadable file, a
duplicate id) and 2 for a wrong request.
`

// runParts is `zenmd parts`.
func runParts(args []string, cwd string, stdout, stderr io.Writer) int {
	var file, folder, group, statuses string
	var asJSON, asCSV bool
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, hasValue := strings.Cut(arg, "=")
		var into *string
		switch name {
		case "--folder":
			into = &folder
		case "--group":
			into = &group
		case "--status":
			into = &statuses
		}
		switch {
		case into != nil:
			if !hasValue {
				if i+1 >= len(args) {
					return fail(stderr, usageError(name+" needs a value"))
				}
				i++
				value = args[i]
			}
			*into = value
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, partsUsage)
			return 0
		case arg == "--json":
			asJSON = true
		case arg == "--csv":
			asCSV = true
		case strings.HasPrefix(arg, "-") && arg != "-":
			return fail(stderr, usageError("unknown option "+arg))
		case file != "":
			return fail(stderr, usageError("more than one file given"))
		default:
			file = arg
		}
	}
	if asJSON && asCSV {
		return fail(stderr, usageError("--json and --csv cannot be used together"))
	}
	var status []parts.Status
	for _, s := range strings.Split(statuses, ",") {
		if s = strings.ToLower(strings.TrimSpace(s)); s == "" {
			continue
		}
		if !parts.Status(s).Known() {
			return fail(stderr, usageError("--status is needed, ordered or have, not "+s))
		}
		status = append(status, parts.Status(s))
	}

	abs := func(dir, p string) string {
		if filepath.IsAbs(p) {
			return filepath.Clean(p)
		}
		return filepath.Join(dir, p)
	}
	dir := abs(cwd, folder)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return fail(stderr, errors.New(folder+": no such folder"))
	}

	name, path := file, ""
	if file != "" {
		path = abs(cwd, file)
	} else {
		var err error
		if name, path, err = configuredParts(dir, stderr); err != nil {
			return fail(stderr, err)
		}
	}
	data, err := readParts(path)
	if err != nil {
		return fail(stderr, fmt.Errorf("%s: %w", name, err))
	}
	list, probs := parts.Parse(path, data)
	code := 0
	for _, p := range probs {
		if p.Severity == "error" {
			code = 1
		}
		fmt.Fprintf(stderr, "%s:%d: %s: %s\n", name, p.Line, p.Severity, p.Message)
	}
	list = list.Filter(group, status)
	switch {
	case asJSON:
		printJSON(stdout, partsJSON(list, probs))
	case asCSV:
		writePartsCSV(stdout, list)
	case len(list.Parts) == 0 && code == 0:
		fmt.Fprintln(stdout, "No parts.")
	default:
		writePartsTable(stdout, list)
	}
	return code
}

// configuredParts is the folder's parts file: the bom plugin's src option, else
// hardware/parts.yml. The folder's settings cannot name a file outside it.
func configuredParts(dir string, stderr io.Writer) (name, path string, err error) {
	cfg := loadConfig(dir)
	printNotices(stderr, cfg)
	_, opts, _ := cfg.ForPage(nil).Plugin("bom")
	name, _ = opts["src"].(string)
	if name = strings.TrimSpace(name); name == "" {
		name = "hardware/parts.yml"
	}
	outside := fmt.Errorf("%s is outside the folder", name)
	rel, err := plugins.ResolvePath("", name)
	if err != nil {
		return name, "", outside
	}
	path = filepath.Join(dir, filepath.FromSlash(rel))
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return name, path, nil // reading it says why
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil || !strings.HasPrefix(real, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator)) {
		return name, "", outside
	}
	return rel, real, nil
}

// readParts reads a parts file, at most one byte more than engine/parts takes.
func readParts(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, errors.New("no such file")
	case err != nil:
		return nil, errors.New("cannot be read")
	case !fi.Mode().IsRegular():
		return nil, errors.New("is not a file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot be read")
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, parts.MaxFile+1))
}

type jsonPart struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Refs     []string     `json:"refs"`
	Qty      int          `json:"qty"`
	Value    string       `json:"value,omitempty"`
	Group    string       `json:"group"`
	Status   parts.Status `json:"status"`
	Cost     *float64     `json:"cost,omitempty"`
	Supplier string       `json:"supplier,omitempty"`
	URL      string       `json:"url,omitempty"`
	Used     string       `json:"used,omitempty"`
	Image    string       `json:"image,omitempty"`
	Page     string       `json:"page,omitempty"`
}

type jsonProblem struct {
	Line     int    `json:"line"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type jsonTotals struct {
	Parts  int      `json:"parts"`
	Pieces int      `json:"pieces"`
	Have   int      `json:"have"`
	Cost   *float64 `json:"cost,omitempty"`
}

func partsJSON(list parts.List, probs []parts.Problem) any {
	out := struct {
		Currency string        `json:"currency"`
		Parts    []jsonPart    `json:"parts"`
		Problems []jsonProblem `json:"problems"`
		Totals   jsonTotals    `json:"totals"`
	}{Currency: list.Currency, Parts: []jsonPart{}, Problems: []jsonProblem{}}
	for _, p := range list.Parts {
		j := jsonPart{p.ID, p.Name, append([]string{}, p.Refs...), p.Qty, p.Value, p.Group, p.Status, nil, p.Supplier, p.URL, p.Used, p.Image, p.Page}
		if p.HasCost {
			j.Cost = &p.Cost
		}
		out.Parts = append(out.Parts, j)
	}
	for _, p := range probs {
		out.Problems = append(out.Problems, jsonProblem(p))
	}
	t := list.Totals()
	out.Totals = jsonTotals{Parts: t.Parts, Pieces: t.Pieces, Have: t.Have}
	if t.HasCost {
		out.Totals.Cost = &t.Cost
	}
	return out
}

func writePartsCSV(w io.Writer, list parts.List) {
	c := csv.NewWriter(w)
	c.Write([]string{"id", "name", "refs", "qty", "value", "group", "status", "cost", "supplier", "url", "used", "image", "page"})
	for _, p := range list.Parts {
		cost := ""
		if p.HasCost {
			cost = strconv.FormatFloat(p.Cost, 'f', -1, 64)
		}
		c.Write([]string{p.ID, p.Name, strings.Join(p.Refs, " "), strconv.Itoa(p.Qty), p.Value, p.Group, string(p.Status), cost, p.Supplier, p.URL, p.Used, p.Image, p.Page})
	}
	c.Flush()
}

// writePartsTable prints the parts by group, then the totals of the list.
func writePartsTable(w io.Writer, list parts.List) {
	summary := func(t parts.Totals) string {
		s := fmt.Sprintf("%s · %d in hand", count(t.Parts, "part", "parts"), t.Have)
		if t.HasCost {
			s += " · " + parts.Money(list.Currency, t.Cost)
		}
		return s
	}
	for _, g := range list.Groups {
		fmt.Fprintf(w, "%s (%s)\n", g, summary(list.GroupTotals(g)))
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "  STATUS\tPART\tVALUE\tREFS\tQTY\tCOST")
		for _, p := range list.Parts {
			if p.Group != g {
				continue
			}
			cost := ""
			if p.HasCost {
				cost = parts.Money(list.Currency, p.Cost)
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t%d\t%s\n", p.Status, p.Name, p.Value, strings.Join(p.Refs, " "), p.Qty, cost)
		}
		tw.Flush()
		fmt.Fprintln(w)
	}
	fmt.Fprintf(w, "Total: %s\n", summary(list.Totals()))
}
