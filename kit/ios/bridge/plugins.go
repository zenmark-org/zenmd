package bridge

import (
	"io/fs"
	"maps"
	"os"
	"strings"

	"github.com/zenmark-org/zenmd/engine/extplugins"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/scriptplugins"
	"github.com/zenmark-org/zenmd/engine/session"
)

// iOS apps cannot start programs. Script plugins run in a helper process, which by default is this program again:
// on a phone that fails anyway, but in the simulator it would start the app a second time. A helper that cannot
// start leaves them listed as invalid.
func init() { scriptplugins.SetHelperCommand(os.DevNull) }

// sandboxNote is the line a sandbox block shows where containers cannot run.
const sandboxNote = "Sandbox code does not run on iPhone, because iOS apps cannot start containers."

// newRegistry is the plugins of a session: those of the app (nil: the engine's default set). Where the build refuses the sandbox (the appstore tag), its
// block only shows the source: the engine's gate does not reach the built-in plugin by itself.
func newRegistry(app func() *plugins.Registry) *plugins.Registry {
	if app == nil {
		app = session.DefaultPlugins
	}
	base := app()
	if extplugins.Available("sandbox") == nil {
		return base
	}
	r := plugins.NewRegistry()
	r.SetAssetVersion(base.AssetVersion())
	for _, p := range base.Plugins() {
		if p.Manifest().ID == "sandbox" {
			p = sourceOnly{p}
		}
		if err := r.Register(p); err != nil {
			panic(err) // the built-ins are fixed: a clash is a programming error
		}
	}
	return r
}

// sourceOnly is the sandbox plugin without its program: no action, no stream and no script in the page.
type sourceOnly struct{ base plugins.Plugin }

func (p sourceOnly) Manifest() plugins.Manifest { return p.base.Manifest() }

func (p sourceOnly) Assets() fs.FS { return p.base.(plugins.AssetProvider).Assets() }

func (p sourceOnly) Entry() plugins.Assets {
	return plugins.Assets{CSS: p.base.(plugins.AssetProvider).Entry().CSS}
}

// RenderBlock has the built-in render the code (and its language, for colours) as a read-only block with a known
// image, and puts the note above it. "setup" is the class of a block with a note and no controls.
func (p sourceOnly) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	attrs := map[string]string{}
	maps.Copy(attrs, b.Attrs)
	delete(attrs, "editable")
	attrs["image"] = "none"
	b.Attrs = attrs
	ctx.Config = map[string]any{"images": map[string]string{"none": "none"}}
	out, err := p.base.(plugins.BlockHook).RenderBlock(ctx, b)
	if err != nil {
		return "", err
	}
	return strings.Replace(out, `zen-sandbox-ready">`, `zen-sandbox-setup"><div class="zen-sandbox-note">`+sandboxNote+`</div>`, 1), nil
}
