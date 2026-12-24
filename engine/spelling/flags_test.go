package spelling

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each case has one flag (A, Aa or 7) used by a prefix class and a suffix class at once. The prefix class gets a flag
// of its own, and every word, alias and continuation that carried the old flag carries the new one too.
func TestSeparate(t *testing.T) {
	cases := []struct {
		name, aff, dic, wantAff, wantDic string
	}{
		{"one letter",
			"SET UTF-8\nPFX A Y 1\nPFX A 0 re .\nSFX A Y 1\nSFX A 0 ed .\nSFX C Y 1\nSFX C 0 s/A .\n",
			"5\nwork/A\nplay/CA\tpo:verb\nempty/\nplain\nkm\\/h/A po:x/y\n",
			"SET UTF-8\nPFX B Y 1\nPFX B 0 re .\nSFX A Y 1\nSFX A 0 ed .\nSFX C Y 1\nSFX C 0 s/AB .\n",
			"5\nwork/AB\nplay/CAB\tpo:verb\nempty/\nplain\nkm\\/h/AB po:x/y\n"},
		{"flag used by a directive is not picked",
			"SET UTF-8\nNEEDAFFIX B\nCOMPOUNDRULE 1\nCOMPOUNDRULE CD*\nPFX A Y 1\nPFX A 0 re .\nSFX A Y 1\nSFX A 0 ed .\n",
			"1\nwork/A\n",
			"SET UTF-8\nNEEDAFFIX B\nCOMPOUNDRULE 1\nCOMPOUNDRULE CD*\nPFX E Y 1\nPFX E 0 re .\nSFX A Y 1\nSFX A 0 ed .\n",
			"1\nwork/AE\n"},
		{"long",
			"SET UTF-8\nFLAG long\nPFX Aa Y 1\nPFX Aa 0 re .\nSFX Aa Y 1\nSFX Aa 0 ed .\n",
			"2\nwork/ZzAa\nplay/aA\n",
			"SET UTF-8\nFLAG long\nPFX AA Y 1\nPFX AA 0 re .\nSFX Aa Y 1\nSFX Aa 0 ed .\n",
			"2\nwork/ZzAaAA\nplay/aA\n"},
		{"number",
			"SET UTF-8\nFLAG num\nPFX 7 Y 1\nPFX 7 0 re .\nSFX 7 Y 1\nSFX 7 0 ed .\n",
			"2\nwork/3,7\nplay/77\n",
			"SET UTF-8\nFLAG num\nPFX 65000 Y 1\nPFX 65000 0 re .\nSFX 7 Y 1\nSFX 7 0 ed .\n",
			"2\nwork/3,7,65000\nplay/77\n"},
		{"UTF-8 flags",
			"SET UTF-8\nFLAG UTF-8\nPFX é Y 1\nPFX é 0 re .\nSFX é Y 1\nSFX é 0 ed .\n",
			"1\nwork/é\n",
			"SET UTF-8\nFLAG UTF-8\nPFX A Y 1\nPFX A 0 re .\nSFX é Y 1\nSFX é 0 ed .\n",
			"1\nwork/éA\n"},
		{"aliases",
			"SET UTF-8\nAF 2\nAF A # 1\nAF C\nPFX A Y 1\nPFX A 0 re .\nSFX A Y 1\nSFX A 0 ed/2 .\nSFX C Y 1\nSFX C 0 s/1 .\n",
			"2\nwork/1\nplay/2\n",
			"SET UTF-8\nAF 2\nAF AB # 1\nAF C\nPFX B Y 1\nPFX B 0 re .\nSFX A Y 1\nSFX A 0 ed/2 .\nSFX C Y 1\nSFX C 0 s/1 .\n",
			"2\nwork/1\nplay/2\n"},
		{"legacy encoding and CRLF stay as bytes",
			"SET ISO8859-2\r\nPFX A Y 1\r\nPFX A 0 \xbare .\r\nSFX A Y 1\r\nSFX A 0 \xfe .\r\n",
			"1\r\nca\xbe/A\r\n",
			"SET ISO8859-2\r\nPFX B Y 1\r\nPFX B 0 \xbare .\r\nSFX A Y 1\r\nSFX A 0 \xfe .\r\n",
			"1\r\nca\xbe/AB\r\n"},
		{"without FLAG a flag is a byte, also in UTF-8",
			"SET UTF-8\nPFX \xc3\xa9 Y 1\nPFX \xc3\xa9 0 re .\nSFX \xc3 Y 1\nSFX \xc3 0 ed .\n",
			"1\nwork/\xc3\xa9\n",
			"SET UTF-8\nPFX A Y 1\nPFX A 0 re .\nSFX \xc3 Y 1\nSFX \xc3 0 ed .\n",
			"1\nwork/\xc3\xa9A\n"},
		{"nothing shared",
			"SET UTF-8\nPFX A Y 1\nPFX A 0 re .\nSFX B Y 1\nSFX B 0 ed .\n", "1\nwork/AB\n",
			"SET UTF-8\nPFX A Y 1\nPFX A 0 re .\nSFX B Y 1\nSFX B 0 ed .\n", "1\nwork/AB\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			aff, dic, err := separateFlags([]byte(c.aff), []byte(c.dic))
			if err != nil {
				t.Fatal(err)
			}
			if string(aff) != c.wantAff {
				t.Errorf("aff:\n got %q\nwant %q", aff, c.wantAff)
			}
			if string(dic) != c.wantDic {
				t.Errorf("dic:\n got %q\nwant %q", dic, c.wantDic)
			}
		})
	}

	t.Run("no flag left", func(t *testing.T) {
		var all bytes.Buffer
		for b := 0x21; b <= 0xff; b++ {
			if b != '/' && b != 0x7f {
				all.WriteByte(byte(b))
			}
		}
		aff := "SET ISO8859-1\nPFX A Y 1\nPFX A 0 re .\nSFX A Y 1\nSFX A 0 ed .\n"
		_, _, err := separateFlags([]byte(aff), append([]byte("1\nx/"), all.Bytes()...))
		if err == nil || !strings.Contains(err.Error(), "flag") {
			t.Fatalf("err = %v", err)
		}
	})
}

// Your files are not changed; only the installed copy is.
func TestSourceUntouched(t *testing.T) {
	src, s := t.TempDir(), Store{Dir: filepath.Join(t.TempDir(), "spelling")}
	aff := "SET UTF-8\nPFX A Y 1\nPFX A 0 re .\nSFX A Y 1\nSFX A 0 ed .\n"
	dic := "1\nwork/A\n"
	write(t, filepath.Join(src, "xx.aff"), aff)
	write(t, filepath.Join(src, "xx.dic"), dic)
	if _, err := s.Add(context.Background(), filepath.Join(src, "xx.dic"), "", "", nil); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"xx.aff": aff, "xx.dic": dic} {
		if b, _ := os.ReadFile(filepath.Join(src, name)); string(b) != want {
			t.Errorf("source %s changed: %q", name, b)
		}
	}
	if b := read(t, filepath.Join(s.Dir, "xx.dic")); b != "1\nwork/AB\n" {
		t.Errorf("installed dic %q", b)
	}
}
