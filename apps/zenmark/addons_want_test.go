package app

// wantAddons is what this build includes, in the registry's order (by id).
var wantAddons = func() []string {
	var w []string
	if liniIncluded {
		w = append(w, "lini")
	}
	if valeIncluded {
		w = append(w, "vale")
	}
	return w
}()
