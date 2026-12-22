//go:build unix

package scriptplugins

import (
	"os/exec"
	"strconv"
	"strings"
)

// rssKB is the resident size of the process, in KB (0 when it can't be read).
func rssKB(pid int) int64 {
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	return n
}
