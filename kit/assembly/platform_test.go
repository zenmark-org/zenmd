package assembly

import (
	"reflect"
	"strings"
	"testing"
)

var wantIOSFeatures = []string{"reader", "nav", "find", "listen", "capture", "trial"}

func builtinLoad(t *testing.T, content string) (Assembly, error) {
	t.Helper()
	c, err := BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return Load(write(t, content), c)
}

func TestPlatformFeatures(t *testing.T) {
	c, err := BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.IOSFeatures, wantIOSFeatures) {
		t.Errorf("iOS features %v", c.IOSFeatures)
	}
	if !reflect.DeepEqual(c.Features, testFeatures) {
		t.Errorf("the desktop's features changed: %v", c.Features)
	}
	// A missing key means desktop.
	a, err := builtinLoad(t, "app: x\n")
	if err != nil || a.Platform != "desktop" {
		t.Fatalf("missing platform: %q, %v", a.Platform, err)
	}
	// all and a missing features key mean the platform's, wherever platform: is written.
	for _, y := range []string{
		"app: x\nplatform: ios\n",
		"app: x\nplatform: ios\nfeatures: all\n",
		"app: x\nfeatures: [all]\nplatform: ios\n",
	} {
		a, err := builtinLoad(t, y)
		if err != nil || a.Platform != "ios" || !reflect.DeepEqual(a.Features, wantIOSFeatures) {
			t.Errorf("%q: %q %v, %v", y, a.Platform, a.Features, err)
		}
	}
	// An assembly with only reader, and one with none.
	for _, y := range []string{"features: [reader]", "features: []"} {
		if _, err := builtinLoad(t, "app: x\nplatform: ios\n"+y+"\n"); err != nil {
			t.Errorf("%s: %v", y, err)
		}
	}
	// nav, find, listen and capture need reader.
	for _, f := range wantIOSFeatures[1:] {
		_, err := builtinLoad(t, "app: x\nplatform: ios\nfeatures: ["+f+"]\n")
		if want := "feature " + f + " needs feature reader"; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s alone: %v, want %q", f, err, want)
		}
	}
	// A desktop feature in an iOS assembly fails and lists the known ones, and the other way round.
	for _, f := range []string{"editor", "inspector", "newsite", "updates", "agents"} {
		_, err := builtinLoad(t, "app: x\nplatform: ios\nfeatures: [reader, "+f+"]\n")
		want := `unknown feature "` + f + `" for platform ios; known ios features: reader, nav, find, listen, capture, trial`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s on ios: %v, want %q", f, err, want)
		}
	}
	for _, f := range []string{"listen", "capture"} {
		_, err := builtinLoad(t, "app: x\nfeatures: [reader, "+f+"]\n")
		// the desktop's message is what it always was
		want := `unknown feature "` + f + `"; known features: ` + strings.Join(testFeatures, ", ")
		if err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("%s on desktop: %v, want %q", f, err, want)
		}
	}
	// Check guards an Assembly built in code too.
	bad := Assembly{App: "x", Platform: "ios", Features: []string{"reader", "editor"}, Theme: "default"}
	if err := Check(bad, c); err == nil || !strings.Contains(err.Error(), "platform ios") {
		t.Errorf("Check: %v", err)
	}
	// newsite, blueprints and layouts rules do not get in the way of an iOS assembly.
	a, err = builtinLoad(t, "app: x\nplatform: ios\nfeatures: all\nplugins: all\nlayouts: all\nblueprints: []\ndialects: all\n")
	if err != nil || !reflect.DeepEqual(a.Features, wantIOSFeatures) || len(a.Templates) != 0 {
		t.Errorf("full ios: %+v, %v", a, err)
	}
}

func TestPlatformUnknown(t *testing.T) {
	for _, y := range []string{"platform: android", "platform: IOS", "platform: [ios]", "platform:", `platform: 'ios"; panic("x")'`} {
		if _, err := builtinLoad(t, "app: x\n"+y+"\n"); err == nil || !strings.Contains(err.Error(), "platform") {
			t.Errorf("%q: %v", y, err)
		}
	}
	_, err := builtinLoad(t, "app: x\nplatform: android\n")
	if err == nil || !strings.Contains(err.Error(), "known platforms: desktop, ios") {
		t.Errorf("unknown platform: %v", err)
	}
	c, _ := BuiltinCatalog()
	if err := Check(Assembly{App: "x", Platform: "tv", Theme: "default"}, c); err == nil {
		t.Error("Check accepts an unknown platform")
	}
}

func TestNoAddonsOnIOS(t *testing.T) {
	const why = "add-ons are not possible on ios: an add-on is a program the app would have to start, and iOS apps cannot start programs"
	for _, y := range []string{"addons: [vale]", "addons: all", "addons: [nope]"} {
		if _, err := builtinLoad(t, "app: x\nplatform: ios\n"+y+"\n"); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v", y, err)
		}
	}
	for _, y := range []string{"addons: []", "addons:"} {
		if _, err := builtinLoad(t, "app: x\nplatform: ios\n"+y+"\n"); err != nil {
			t.Errorf("%q: %v", y, err)
		}
	}
	c, _ := BuiltinCatalog()
	err := Check(Assembly{App: "x", Platform: "ios", Features: []string{"reader"}, Addons: []string{"vale"}, Theme: "default"}, c)
	if err == nil || !strings.Contains(err.Error(), why) {
		t.Errorf("Check: %v", err)
	}
}
