// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from "vitest";
import { keyLabel, platform, setPlatform, usesCtrl } from "./platform";

afterEach(() => setPlatform("darwin"));

describe("platform", () => {
  it("is macOS until the host says otherwise", () => {
    expect(platform()).toBe("darwin");
    setPlatform("windows");
    expect(platform()).toBe("windows");
    setPlatform(undefined);
    expect(platform()).toBe("darwin");
    setPlatform("plan9" as never);
    expect(platform()).toBe("darwin");
  });

  it("uses Ctrl on Windows and Linux", () => {
    expect(usesCtrl("darwin")).toBe(false);
    expect(usesCtrl("windows")).toBe(true);
    expect(usesCtrl("linux")).toBe(true);
  });
});

describe("keyLabel", () => {
  it("leaves macOS labels alone", () => {
    expect(keyLabel("Export ⇧⌘B", "darwin")).toBe("Export ⇧⌘B");
  });

  it.each([
    ["Settings ⌘,", "Settings Ctrl+,"],
    ["Open… (⌘O)", "Open… (Ctrl+O)"],
    ["Export ⇧⌘B", "Export Ctrl+Shift+B"],
    ["Split view (⌘⇧P)", "Split view (Ctrl+Shift+P)"],
    ["Inspector (⌥⌘I)", "Inspector (Ctrl+Alt+I)"],
    ["Toggle sidebar ⌘\\", "Toggle sidebar Ctrl+\\"],
    ["Back ⌘[", "Back Ctrl+["],
    ["Forward ⌘]", "Forward Ctrl+]"],
    ["Edit (⌘e)", "Edit (Ctrl+E)"],
    ["Zoom out ⌘−", "Zoom out Ctrl+-"],
    ["Close Folder ⇧⌘W", "Close Folder Ctrl+Shift+W"],
    ["No shortcut here", "No shortcut here"],
  ])("writes %s for Windows", (mac, win) => {
    expect(keyLabel(mac, "windows")).toBe(win);
  });

  it("follows the platform set by the shell", () => {
    setPlatform("windows");
    expect(keyLabel("Find (⌘F)")).toBe("Find (Ctrl+F)");
    setPlatform("darwin");
    expect(keyLabel("Find (⌘F)")).toBe("Find (⌘F)");
  });

  it("changes every shortcut in a text", () => {
    expect(keyLabel("⌘[ and ⌘]", "linux")).toBe("Ctrl+[ and Ctrl+]");
  });
});

describe("the shared buttons", () => {
  it("show titles and texts for the platform", async () => {
    const { button, el, iconButton } = await import("./dom");
    setPlatform("windows");
    expect(button("Export", () => {}, { title: "Export ⇧⌘B" }).title).toBe("Export Ctrl+Shift+B");
    expect(iconButton("cog", "Settings", "Settings ⌘,", () => {}).title).toBe("Settings Ctrl+,");
    expect(el("p", "", "Open… (⌘O)").textContent).toBe("Open… (Ctrl+O)");
    setPlatform("darwin");
    expect(button("Export", () => {}, { title: "Export ⇧⌘B" }).title).toBe("Export ⇧⌘B");
  });
});
