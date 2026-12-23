package structure

import (
	"regexp"
	"strconv"
	"strings"
)

// durationWant says what a duration looks like, for the messages about one that is not.
const durationWant = "a duration such as 20m or 1h30m"

var durationRE = regexp.MustCompile(`^(?:(\d{1,4})\s*h(?:ours?|rs?)?)?\s*(?:(\d{1,5})\s*m(?:in(?:ute)?s?)?)?$`)

// ParseDuration reads a duration written for people (20m, 20 min, 1h30m, 2 hours) as whole
// minutes. A whole number, or a text of one, is minutes. ok is false for anything else.
func ParseDuration(v any) (minutes int, ok bool) {
	switch t := v.(type) {
	case int:
		return max(t, 0), t >= 0
	case int64:
		return max(int(t), 0), t >= 0
	case float64:
		if t < 0 || t > 1e6 || t != float64(int(t)) {
			return 0, false
		}
		return int(t), true
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		if s == "" {
			return 0, false
		}
		if n, err := strconv.Atoi(s); err == nil {
			return max(n, 0), n >= 0
		}
		m := durationRE.FindStringSubmatch(s)
		if m == nil {
			return 0, false
		}
		h, _ := strconv.Atoi(m[1]) // "" is 0; the pattern limits the digits
		mins, _ := strconv.Atoi(m[2])
		return h*60 + mins, true
	}
	return 0, false
}
