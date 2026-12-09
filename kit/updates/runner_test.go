package updates

import (
	"os/exec"
	"strings"
	"sync"
	"testing"
)

// fakeRunner scripts the commands. Anything it does not script (ditto and the
// like) runs for real, so the tests copy real folders.
type fakeRunner struct {
	mu     sync.Mutex
	calls  []string
	script func(name string, args ...string) (out []byte, err error, handled bool)
}

func (f *fakeRunner) Run(name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name+" "+strings.Join(args, "\x00"))
	f.mu.Unlock()
	if f.script != nil {
		if out, err, ok := f.script(name, args...); ok {
			return out, err
		}
	}
	return exec.Command(name, args...).CombinedOutput()
}

func (f *fakeRunner) called(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func useRunner(t *testing.T, r Runner) {
	t.Helper()
	old := Commands
	Commands = r
	t.Cleanup(func() { Commands = old })
}
