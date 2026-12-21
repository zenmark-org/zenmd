package cli

import (
	"bufio"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/zenmark-org/zenmd/engine/catalog"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/internal/atomicfile"
)

// zenmd catalog (specs/engine/template-catalog, phase 1): install a blueprint or a page template from a
// checked local archive or folder, publish your own (pack, index), and list what is installed. Fetching from a
// source, update and the sources list come in the next phase and are refused here with a clear message.

// KeyEnv is the environment variable `zenmd catalog index` reads the signing key from, when no key file is given.
const KeyEnv = "ZEN_CATALOG_KEY"

// laterCatalog are the commands of the network phase.
var laterCatalog = map[string]bool{"search": true, "show": true, "update": true, "use-new": true, "keep-mine": true, "check": true, "sources": true, "diff": true}

// keyFlagHelp is the answer to a key given as a flag value.
const keyFlagHelp = "a signing key is never taken from a flag value (it would stay in your shell history and in the process list); use --sign-key-file <path> or the " + KeyEnv + " environment variable"

// catalogFlags is a small parser: --name value, --name=value, switches, positionals.
type catalogFlags struct {
	vals     map[string]string
	switches map[string]bool
	rest     []string
}

// parseCatalogFlags reads args. valued names the options that take a value, switch the ones that do not.
func parseCatalogFlags(args []string, valued, switch_ []string) (catalogFlags, error) {
	f := catalogFlags{vals: map[string]string{}, switches: map[string]bool{}}
	isIn := func(l []string, s string) bool {
		for _, x := range l {
			if x == s {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			f.rest = append(f.rest, a)
			continue
		}
		name, val, hasVal := strings.Cut(a, "=")
		switch {
		case isIn(valued, name):
			if !hasVal {
				if i+1 >= len(args) {
					return f, usageError(name + " needs a value")
				}
				i++
				val = args[i]
			}
			f.vals[name] = val
		case isIn(switch_, name) && !hasVal:
			f.switches[name] = true
		default:
			return f, usageError("unknown option " + a)
		}
	}
	return f, nil
}

// runCatalog handles `zenmd catalog <command> …`.
func runCatalog(args []string, cwd string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return fail(stderr, usageError("zenmd catalog what? try: zenmd catalog list --installed"))
	}
	if args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, usage)
		return 0
	}
	cmd, rest := args[0], args[1:]
	for _, a := range rest {
		if a == "-h" || a == "--help" {
			fmt.Fprint(stdout, usage)
			return 0
		}
	}
	var err error
	switch {
	case cmd == "install":
		err = catalogInstall(rest, cwd, stdin, stdout, stderr)
	case cmd == "pack":
		err = catalogPack(rest, cwd, stdout)
	case cmd == "index":
		err = catalogIndex(rest, cwd, stdout, stderr)
	case cmd == "list":
		err = catalogList(rest, stdout)
	case laterCatalog[cmd]:
		err = usageError("zenmd catalog " + cmd + " is not available yet (this version has install <folder or .tar.gz>, pack, index and list --installed)")
	default:
		err = usageError("unknown catalog command " + cmd + " (install, pack, index and list are there)")
	}
	if err != nil {
		return fail(stderr, err)
	}
	return 0
}

// catalogEnv is the templates folder this Mac installs into (templates.dir in config.yml).
func catalogEnv(stderr io.Writer) (catalog.Env, error) {
	gp, err := config.GlobalPath()
	if err != nil {
		return catalog.Env{}, err
	}
	dir, warns := config.Load(gp, "").TemplatesDir(filepath.Dir(gp))
	for _, w := range warns {
		fmt.Fprintf(stderr, "zenmd: %s\n", w)
	}
	return catalog.Env{TemplatesDir: dir, AppVersion: Version}, nil
}

func absPath(cwd, p string) string {
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	return filepath.Clean(p)
}

func confirm(stdin io.Reader, stderr io.Writer, question string) bool {
	fmt.Fprint(stderr, question+" [y/N] ")
	line, _ := bufio.NewReader(stdin).ReadString('\n')
	fmt.Fprintln(stderr)
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

func catalogInstall(args []string, cwd string, stdin io.Reader, stdout, stderr io.Writer) error {
	f, err := parseCatalogFlags(args, []string{"--entry"}, []string{"--yes", "-y", "--force"})
	if err != nil {
		return err
	}
	if len(f.rest) != 1 {
		return usageError("zenmd catalog install needs one local folder or .tar.gz, for example: zenmd catalog install ./techdocs-2.4.0.tar.gz")
	}
	arg := f.rest[0]
	src := absPath(cwd, arg)
	if _, err := os.Stat(src); err != nil {
		if strings.Contains(arg, "://") || !strings.ContainsAny(arg, `/\.`) {
			return usageError("installing from a catalog or an address is not available yet; give a local folder or .tar.gz")
		}
		return fmt.Errorf("%s: no such file or folder", arg)
	}
	env, err := catalogEnv(stderr)
	if err != nil {
		return err
	}
	var p *catalog.Prepared
	if entry := f.vals["--entry"]; entry != "" {
		p, err = prepareWithEntry(env, src, absPath(cwd, entry))
	} else {
		p, err = catalog.PrepareLocal(env, src)
	}
	if err != nil {
		return err
	}
	defer p.Close()

	fmt.Fprintf(stderr, "%s %s (%s, %d files) passed the checks.\n", p.ID, p.Version, p.Kind, len(p.Files))
	fmt.Fprintln(stderr, "It is not signed (it is not from a catalog): only install what you trust.")
	if len(p.Needs) > 0 {
		var ids []string
		for _, n := range p.Needs {
			ids = append(ids, n.ID+" "+n.Version)
		}
		fmt.Fprintf(stderr, "It brings the page templates %s.\n", strings.Join(ids, ", "))
	}
	if !f.switches["--yes"] && !f.switches["-y"] && !confirm(stdin, stderr, "Install it?") {
		return errors.New("not installed")
	}
	res, err := p.Install(env, catalog.InstallOptions{Force: f.switches["--force"]})
	printResults(stdout, res)
	return err
}

func prepareWithEntry(env catalog.Env, archive, entry string) (*catalog.Prepared, error) {
	b, err := os.ReadFile(entry)
	if err != nil {
		return nil, err
	}
	var want catalog.Pack
	if err := json.Unmarshal(b, &want); err != nil {
		return nil, fmt.Errorf("%s: %v", filepath.Base(entry), err)
	}
	if fi, err := os.Stat(archive); err != nil || fi.IsDir() {
		return nil, errors.New("--entry goes with a .tar.gz archive")
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		return nil, err
	}
	return catalog.PrepareArchive(env, data, &want)
}

func printResults(w io.Writer, rs []catalog.Result) {
	for _, r := range rs {
		switch r.Status {
		case catalog.StatusInstalled:
			fmt.Fprintf(w, "Installed %s %s (%s) in %s\n", r.ID, r.Version, r.Kind, r.Path)
		case catalog.StatusUpdated:
			fmt.Fprintf(w, "Updated %s to %s (your copy was not edited)\n", r.ID, r.Version)
		case catalog.StatusNewCopy:
			fmt.Fprintf(w, "Kept your edited %s; the new version %s is in %s\n", r.ID, r.Version, r.Path)
		case catalog.StatusUpToDate:
			fmt.Fprintf(w, "%s is up to date (version %s)\n", r.ID, r.Version)
		}
		if r.Note != "" && r.Status != catalog.StatusNewCopy && r.Status != catalog.StatusUpToDate {
			fmt.Fprintln(w, r.Note)
		}
	}
}

func catalogPack(args []string, cwd string, stdout io.Writer) error {
	f, err := parseCatalogFlags(args, []string{"-o", "--zen", "--url-prefix", "--changes"}, nil)
	if err != nil {
		return err
	}
	if len(f.rest) != 1 || f.vals["-o"] == "" {
		return usageError("zenmd catalog pack needs a folder and -o <dir>, for example: zenmd catalog pack ./techdocs -o dist [--zen \">=0.7.0\"] [--url-prefix https://…/]")
	}
	if prefix := f.vals["--url-prefix"]; prefix != "" && !strings.HasPrefix(prefix, "https://") {
		return usageError("--url-prefix must start with https://")
	}
	out := absPath(cwd, f.vals["-o"])
	p, err := catalog.PackFolder(absPath(cwd, f.rest[0]), out)
	if err != nil {
		return err
	}
	p.Requires.Zen, p.Changes = f.vals["--zen"], f.vals["--changes"]
	if prefix := f.vals["--url-prefix"]; prefix != "" {
		p.URL = strings.TrimSuffix(prefix, "/") + "/" + catalog.ArchiveName(p)
	}
	entry, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	entryPath := filepath.Join(out, strings.TrimSuffix(catalog.ArchiveName(p), ".tar.gz")+".json")
	if err := atomicfile.Write(entryPath, append(entry, '\n')); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Wrote %s (%d bytes, sha256 %s)\nWrote %s\n", filepath.Join(out, catalog.ArchiveName(p)), p.Size, p.SHA256, entryPath)
	return nil
}

// keyFlags are the options that would take a key as a value; none is allowed.
func isKeyFlag(a string) bool {
	name, _, _ := strings.Cut(a, "=")
	if name == "--sign-key-file" {
		return false
	}
	return strings.HasPrefix(name, "--sign-key") || name == "--key" || name == "--private-key" || name == "--secret" || name == "--sign"
}

func catalogIndex(args []string, cwd string, stdout, stderr io.Writer) error {
	for _, a := range args {
		if isKeyFlag(a) {
			return usageError(keyFlagHelp)
		}
	}
	f, err := parseCatalogFlags(args, []string{"-o", "--sign-key-file", "--source"}, nil)
	if err != nil {
		return err
	}
	if len(f.rest) != 1 || f.vals["-o"] == "" {
		return usageError("zenmd catalog index needs the folder of the packs and -o <index.json>, for example: zenmd catalog index dist -o dist/index.json --sign-key-file key")
	}
	dir, out := absPath(cwd, f.rest[0]), absPath(cwd, f.vals["-o"])
	key, err := signingKey(cwd, f.vals["--sign-key-file"])
	if err != nil {
		return err
	}
	entries, err := readEntries(dir, out)
	if err != nil {
		return err
	}
	source := f.vals["--source"]
	if source == "" {
		source = filepath.Base(dir)
	}
	index, sig, err := catalog.BuildIndex(entries, source, key)
	if err != nil {
		return err
	}
	if err := atomicfile.Write(out, index); err != nil {
		return err
	}
	if sig == nil {
		_ = os.Remove(out + ".sig")
		fmt.Fprintln(stderr, "zenmd: no signing key given, so the catalog is unsigned (a source without a key needs the user's confirmation)")
		fmt.Fprintf(stdout, "Wrote %s (%d packs, unsigned)\n", out, len(entries))
		return nil
	}
	if err := atomicfile.Write(out+".sig", append(sig, '\n')); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Wrote %s and %s (%d packs)\n", out, out+".sig", len(entries))
	return nil
}

// readEntries reads the *.json entries of dir (not the index being written) and checks each one's archive.
func readEntries(dir, index string) ([]catalog.Pack, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var out []catalog.Pack
	for _, p := range files {
		if filepath.Clean(p) == filepath.Clean(index) || filepath.Base(p) == "index.json" {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var e catalog.Pack
		if err := json.Unmarshal(b, &e); err != nil {
			return nil, fmt.Errorf("%s: %v", filepath.Base(p), err)
		}
		if e.URL == "" {
			return nil, fmt.Errorf("%s has no url: pack it again with --url-prefix https://…/", filepath.Base(p))
		}
		data, err := os.ReadFile(filepath.Join(dir, catalog.ArchiveName(e)))
		if err != nil {
			return nil, fmt.Errorf("%s: its archive %s is missing", filepath.Base(p), catalog.ArchiveName(e))
		}
		// The archive must be the one the entry describes, and must pass the install checks.
		pk, err := catalog.PrepareArchive(catalog.Env{}, data, &e)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", catalog.ArchiveName(e), err)
		}
		pk.Close()
		out = append(out, e)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no pack entries (*.json from zenmd catalog pack) in %s", dir)
	}
	return out, nil
}

// signingKey reads the private key from a file, or from KeyEnv; nil when neither is given. The key is a
// base64 Ed25519 private key (64 bytes) or seed (32 bytes). Nothing about its content goes into an error.
func signingKey(cwd, file string) (ed25519.PrivateKey, error) {
	var text string
	switch {
	case file != "":
		p := absPath(cwd, file)
		fi, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("the key file %s cannot be read", file)
		}
		if fi.Size() > 4096 {
			return nil, errors.New("the key file is too large to be a key")
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("the key file %s cannot be read", file)
		}
		text = string(b)
	case os.Getenv(KeyEnv) != "":
		text = os.Getenv(KeyEnv)
	default:
		return nil, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	switch {
	case err == nil && len(raw) == ed25519.PrivateKeySize:
		return ed25519.PrivateKey(raw), nil
	case err == nil && len(raw) == ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(raw), nil
	}
	return nil, errors.New("the signing key is not a base64 Ed25519 private key (64 bytes) or seed (32 bytes)")
}

func catalogList(args []string, stdout io.Writer) error {
	f, err := parseCatalogFlags(args, nil, []string{"--installed", "--json", "--available", "--outdated"})
	if err != nil {
		return err
	}
	switch {
	case len(f.rest) > 0:
		return usageError("zenmd catalog list takes no names")
	case f.switches["--available"] || f.switches["--outdated"]:
		return usageError("zenmd catalog list --available and --outdated are not available yet; use --installed")
	case !f.switches["--installed"]:
		return usageError("zenmd catalog list needs --installed in this version")
	}
	env, err := catalogEnv(io.Discard)
	if err != nil {
		return err
	}
	items, err := catalog.Installed(env)
	if err != nil {
		return err
	}
	if f.switches["--json"] {
		type row struct {
			ID        string `json:"id"`
			Kind      string `json:"kind"`
			Installed string `json:"installed"`
			Source    string `json:"source"`
			State     string `json:"state"`
		}
		rows := []row{}
		for _, it := range items {
			rows = append(rows, row{it.ID, it.Kind, it.Installed, sourceName(it.Source), string(it.State)})
		}
		b, _ := json.MarshalIndent(rows, "", "  ")
		fmt.Fprintln(stdout, string(b))
		return nil
	}
	if len(items) == 0 {
		fmt.Fprintln(stdout, "No templates installed from a catalog or built in.")
		return nil
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tKIND\tVERSION\tSOURCE\tSTATE")
	for _, it := range items {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", it.ID, it.Kind, it.Installed, sourceName(it.Source), strings.ReplaceAll(string(it.State), "-", " "))
	}
	return tw.Flush()
}

func sourceName(s string) string {
	if s == "" {
		return "built-in"
	}
	return s
}
