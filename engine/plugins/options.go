package plugins

import "sort"

// WarnUnknownOptions warns, through ctx.Warn, about every key of attrs that
// is not in known: "option :x: is not supported and was ignored". The keys
// are sorted so the warnings come in a stable order, and the values are never
// in the message. It does nothing where ctx has no Warn. A block's attrs are
// the same for `:::name{k=v}`, a fence's {k=v} and MyST's `:k: v` lines, so
// one check covers all three.
func WarnUnknownOptions(ctx Context, attrs map[string]string, known map[string]bool) {
	if ctx.Warn == nil {
		return
	}
	var unknown []string
	for k := range attrs {
		if !known[k] {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown)
	for _, k := range unknown {
		ctx.Warn("option :" + k + ": is not supported and was ignored")
	}
}
