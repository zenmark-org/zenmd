package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const cliParts = `currency: EUR
parts:
  - {id: res, name: Resistor, refs: [R1, R2], value: 330, group: Electronics, status: have, cost: 0.1, used: LED}
  - {id: led, name: "LED, red", group: Electronics}
  - {id: screw, name: Screw, group: Enclosure, qty: 4}
`

func runPartsCmd(dir string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runParts(args, dir, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestParts(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{
		"hardware/parts.yml": cliParts,
		"dup.yml":            "parts:\n  - {id: a, name: A}\n  - {id: a, name: B}\n",
		"warn.csv":           "id,name,status\na,A,lost\n",
	})
	code, out, errOut := runPartsCmd(dir)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d err %q", code, errOut)
	}
	for _, want := range []string{"Electronics", "Enclosure", "Resistor", "R1 R2", "€0.10", "have", "needed", "Total: 3 parts · 1 in hand · €0.20"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// from anywhere, with --folder
	if code, out, _ := runPartsCmd(t.TempDir(), "--folder", dir, "--group", "Enclosure"); code != 0 || !strings.Contains(out, "Screw") || strings.Contains(out, "Resistor") {
		t.Errorf("--folder --group: %d %s", code, out)
	}
	if _, out, _ := runPartsCmd(dir, "--status=needed,ordered"); strings.Contains(out, "Resistor") || !strings.Contains(out, "Screw") {
		t.Errorf("--status: %s", out)
	}

	code, out, _ = runPartsCmd(dir, "--json", "--status", "have")
	var j struct {
		Currency string
		Parts    []struct {
			ID   string
			Qty  int
			Cost *float64
		}
		Problems []any
		Totals   struct {
			Parts, Pieces, Have int
			Cost                float64
		}
	}
	if err := json.Unmarshal([]byte(out), &j); err != nil {
		t.Fatalf("%v in %s", err, out)
	}
	if code != 0 || j.Currency != "EUR" || len(j.Parts) != 1 || j.Parts[0].ID != "res" || j.Parts[0].Qty != 2 || *j.Parts[0].Cost != 0.1 || j.Totals.Pieces != 2 || j.Problems == nil {
		t.Errorf("json %d %s", code, out)
	}

	code, out, _ = runPartsCmd(dir, "--csv")
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if code != 0 || lines[0] != "id,name,refs,qty,value,group,status,cost,supplier,url,used,image,page" || len(lines) != 4 ||
		lines[1] != "res,Resistor,R1 R2,2,330,Electronics,have,0.1,,,LED,," || !strings.Contains(lines[2], `"LED, red"`) {
		t.Errorf("csv %d:\n%s", code, out)
	}

	// The plugin's src option, then the file argument.
	cfg := glossaryDir(t, map[string]string{".zenmd.yml": "plugins:\n  bom:\n    src: list.csv\n", "list.csv": "id,name\nq,FromConfig\n", "hardware/parts.yml": cliParts})
	if _, out, _ := runPartsCmd(cfg); !strings.Contains(out, "FromConfig") {
		t.Errorf("config src: %s", out)
	}
	if _, out, _ := runPartsCmd(cfg, "hardware/parts.yml"); !strings.Contains(out, "Screw") {
		t.Errorf("file argument: %s", out)
	}
	bad := glossaryDir(t, map[string]string{".zenmd.yml": "plugins:\n  bom:\n    src: ../x.yml\n"})
	if code, _, errOut := runPartsCmd(bad); code != 1 || errOut == "" {
		t.Errorf("a src that leaves the folder: %d %q", code, errOut)
	}

	// exit codes
	if code, out, errOut := runPartsCmd(dir, "dup.yml"); code != 1 || !strings.Contains(errOut, `duplicate id "a"`) || !strings.Contains(out, "B") {
		t.Errorf("dup: %d %q %q", code, out, errOut)
	}
	if code, _, errOut := runPartsCmd(dir, "warn.csv"); code != 0 || !strings.Contains(errOut, "lost") {
		t.Errorf("warning: %d %q", code, errOut)
	}
	if code, _, errOut := runPartsCmd(dir, "none.yml"); code != 1 || !strings.Contains(errOut, "none.yml") {
		t.Errorf("missing: %d %q", code, errOut)
	}
	if code, _, _ := runPartsCmd(dir, "."); code != 1 {
		t.Errorf("a folder is not a file: %d", code)
	}
	for _, args := range [][]string{{"--json", "--csv"}, {"--nope"}, {"--status", "lost"}, {"a", "b"}, {"--group"}} {
		if code, _, _ := runPartsCmd(dir, args...); code != 2 {
			t.Errorf("%v: %d", args, code)
		}
	}
	if code, out, _ := runPartsCmd(dir, "--help"); code != 0 || !strings.Contains(out, "Usage: zenmd parts") {
		t.Errorf("help: %d %s", code, out)
	}
}
