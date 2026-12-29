// File › New from Photo or File… (engine/page-import, ui/import-window): one list of the chosen files, each with a
// role, beside the page an agent makes of the Recipe ones, to check and fix before saving; written only on Save. The
// New Page dialog's frame, the Agent panel's first-use dialog, the page's own renderer and image zoom. Go keeps the
// files and the draft under files.id; closing the dialog drops them.
import type { AgentInfo, AgentOutput } from "../api";
import type { Api, ImportCheck, ImportDraft, ImportFiles, ImportFix, ImportOptions, ImportPicture, ImportSave, ImportSource } from "../api";
import { AGENT_NOT_ALLOWED, button, confirmAgentUse, confirmDialog, el, mountPage } from "@zenmd/kit";
import { installImageZoom, type ImageZoom } from "@zenmd/runtime/zoom/zoom";
import { createChecks } from "./importchecks";
import { createSources, roleOf, setOptions } from "./importsources";
import "./importpage.css";

export type ImportPageOptions = {
  api: Api;
  doc: Document;
  /** Folder of the page being read ("guides/"): its path rule preselects the template. */
  folder: string;
  files: ImportFiles;
  onSaved(path: string): void;
  onClose(): void;
  onSetUpAgent(): void;
};

export type ImportPageDialog = { el: HTMLElement; close(): void };

/** The picture cut out of its source with CSS: no file is made before Save. */
function crop(src: string, [left, top, width, height]: number[], alt: string): HTMLElement {
  const frame = el("span", "zen-import-crop");
  const img = el("img");
  const percent = (v: number) => `${Math.round(v * 1e6) / 1e4}%`;
  img.alt = alt;
  img.dataset.zenNozoom = "";
  img.style.width = percent(1 / width);
  img.style.left = percent(-left / width);
  img.style.top = percent(-top / height);
  frame.style.aspectRatio = "4 / 3";
  img.addEventListener("load", () => {
    if (img.naturalWidth) frame.style.aspectRatio = `${width * img.naturalWidth} / ${height * img.naturalHeight}`;
  });
  img.src = src;
  frame.append(img);
  return frame;
}

/** A picture found (engine/import-images): where it is in a file that was read, and what it is for. */
type Found = { picture: ImportPicture; source: number; on: boolean; value: string; card: HTMLElement; tick: HTMLInputElement; pick: HTMLSelectElement };

type State = "setup" | "reading" | "failed" | "ready" | "saving";

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

/** A draft is shown once its stylesheets and pictures are there, or after this long. */
const READY_MS = 1500;
const settled = new WeakSet<Element>();

function whenReady(box: HTMLElement, css: string[]): Promise<unknown> {
  const doc = box.ownerDocument;
  const event = (target: Element) => new Promise<void>((resolve) => {
    const done = () => { settled.add(target); resolve(); };
    target.addEventListener("load", done, { once: true });
    target.addEventListener("error", done, { once: true });
  });
  const waits: Promise<unknown>[] = [];
  for (const link of Array.from(doc.head.querySelectorAll<HTMLLinkElement>("link[data-zen-asset]"))) {
    if (css.includes(link.dataset.zenAsset ?? "") && !link.sheet && !settled.has(link)) waits.push(event(link));
  }
  for (const img of Array.from(box.querySelectorAll("img"))) {
    img.loading = "eager"; // a lazy one never loads off screen
    const decoded = () => img.decode?.().catch(() => {});
    waits.push(img.complete ? Promise.resolve(decoded()) : event(img).then(decoded));
  }
  let timer: ReturnType<typeof setTimeout>;
  return Promise.race([Promise.all(waits), new Promise((r) => { timer = setTimeout(r, READY_MS); })]).finally(() => clearTimeout(timer));
}

let seq = 0;

export function openImportPage(opts: ImportPageOptions): ImportPageDialog {
  const { api, doc } = opts;
  const imported = opts.files.id;
  const templates = opts.files.templates;
  const id = ++seq;

  let sources: ImportSource[] = opts.files.files.map((f) => ({ ...f }));
  let state: State = "setup";
  let agents: AgentInfo[] = [];
  let agentsKnown = false;
  let template = "";
  let run = ""; // the request that reads
  let early: AgentOutput[] = []; // events that came before the request's id did
  let turn = 0; // of reading: a later one, or closing, makes an earlier one's results stale
  let renderTurn = 0;
  let stopped = false;
  let draft: ImportDraft | null = null;
  let shown = false; // the draft has been rendered once
  let readOf = ""; // what the draft was read from
  let readingOf = "";
  let again = false; // a read over the draft failed
  let found: Found[] = [];
  let stepCount = 0; // of the page as it was read
  let wanted = ""; // the name asked for, before a taken one got -2
  let text = "";
  let source = false;
  let watching = false;
  let closed = false;
  let zoom: ImageZoom | null = null;
  let discarding = false;
  let saved: Promise<unknown> = Promise.resolve(); // Go has the roles as they are here
  let fixing: Promise<unknown> = Promise.resolve();

  const kind = () => (sources.some((f) => f.kind === "text") ? "text" : "photos");
  const recipes = () => sources.filter((f) => f.role === "recipe");
  const chosen = () => templates.find((t) => t.id === template);
  const signature = () => [template, ...recipes().map((f) => f.id)].join(" ");

  const backdrop = el("div", "zen-newpage-backdrop");
  const form = el("form", "zen-newpage zen-import");
  form.setAttribute("role", "dialog");
  form.setAttribute("aria-modal", "true");
  form.noValidate = true;
  const title = el("h2", "zen-newpage-title");
  title.id = `zen-import-title-${id}`;
  form.setAttribute("aria-labelledby", title.id);

  const field = <T extends HTMLElement>(label: string, control: T): HTMLElement => {
    const box = el("div", "zen-import-field");
    const l = el("label", "zen-newpage-label", label);
    control.id = `zen-import-${label.toLowerCase()}-${id}`;
    l.htmlFor = control.id;
    box.append(l, control);
    return box;
  };
  const option = (value: string, label: string) => {
    const o = el("option", "", label);
    o.value = value;
    return o;
  };

  // The sources, on the left.
  const list = createSources({
    onRole: (file, value) => setRole(file, value),
    onRemove: (file) => {
      sources = sources.filter((f) => f.id !== file);
      sendRoles();
      changed();
      (list.el.querySelector<HTMLElement>(".zen-import-add"))?.focus();
    },
    onAdd: () => void addFiles(),
    onZoom: (img) => (zoom ??= installImageZoom(doc.body)).open(img),
  });

  // The draft, on the right: the fields, the checks, then the page.
  const templatePick = el("select", "zen-newpage-template zen-import-template");
  templatePick.append(option("", "Choose a template"), ...templates.map((t) => option(t.id, t.name)));
  const agentPick = el("select", "zen-newpage-template zen-import-agent");
  const folderPick = el("select", "zen-newpage-template zen-import-folder");
  const name = el("input", "zen-newpage-name");
  name.type = "text";
  name.autocomplete = "off";
  name.spellcheck = false;
  const agentField = field("Agent", agentPick);
  const folderField = field("Category", folderPick);
  const nameField = field("Name", name);
  const top = el("div", "zen-import-top");
  top.append(field("Template", templatePick), agentField, folderField, nameField);
  const nameHint = el("p", "zen-newpage-hint");

  const status = el("p", "zen-import-status");
  status.setAttribute("role", "status");
  const progress = el("div", "zen-import-progress");
  progress.setAttribute("aria-hidden", "true");
  const error = el("p", "zen-newpage-error");
  error.setAttribute("role", "alert");
  const none = el("p", "zen-import-none", "No agent is set up.");

  const checks = createChecks(id, {
    apply: (c, value) => void fix(c, { field: c.field, value }),
    addSection: (c) => void fix(c, { section: c.section }),
    show: (c) => {
      setSource(true);
      const at = sourceBox.value.indexOf(c.quote);
      if (at >= 0) sourceBox.setSelectionRange(at, at + c.quote.length);
    },
    rename: () => { name.focus(); name.select(); },
  });

  const sourceToggle = button("Source", () => setSource(!source), { className: "zen-btn zen-import-toggle" });
  sourceToggle.setAttribute("aria-pressed", "false");
  const watch = button("Show what the agent writes", () => {
    watching = !watching;
    update();
  }, { className: "zen-btn zen-btn-quiet zen-import-watch" });
  const toolbar = el("div", "zen-import-toolbar");
  toolbar.append(watch, sourceToggle);
  const stream = el("pre", "zen-import-stream");

  const skeleton = el("div", "zen-import-skeleton");
  skeleton.setAttribute("aria-hidden", "true");
  const bone = (part: string) => el("div", `zen-import-bone zen-import-skeleton-${part}`);
  const facts = el("div", "zen-import-skeleton-facts");
  facts.append(el("div", "zen-import-bone"), el("div", "zen-import-bone"), el("div", "zen-import-bone"));
  skeleton.append(bone("picture"), bone("title"), facts, ...Array.from({ length: 5 }, () => bone("line")));
  const rendered = el("div", "zen-import-render");
  const staging = el("div", "zen-import-staging"); // where the next render gets ready, off screen
  staging.setAttribute("aria-hidden", "true");
  staging.inert = true;
  const sourceBox = el("textarea", "zen-import-source");
  sourceBox.spellcheck = false;
  sourceBox.setAttribute("aria-label", "Source of the page");
  sourceBox.addEventListener("input", () => { text = sourceBox.value; });
  sourceBox.addEventListener("change", () => {
    void recheck();
    void render();
  });
  // What to do next, over the page to come.
  const guide = el("div", "zen-import-guide");
  guide.setAttribute("role", "status");
  const guideHead = el("strong", "zen-import-guide-head");
  const guideText = el("p", "zen-import-guide-text");
  guide.append(guideHead, guideText);
  const stage = el("div", "zen-import-stage");
  stage.append(skeleton, guide, rendered, staging, sourceBox);

  const result = el("div", "zen-import-result");
  result.append(status, progress, error, none, checks.el, toolbar, stream, stage);

  // The foot.
  const keep = el("label", "zen-import-keep");
  const keepBox = el("input");
  keepBox.type = "checkbox";
  keepBox.checked = opts.files.keepOriginal;
  keep.append(keepBox, "Keep the original");
  const keepNote = el("span", "zen-newpage-hint", "It is published if you export this folder as a website.");
  const keepRow = el("div", "zen-import-keeprow");
  keepRow.append(keep, keepNote);
  const action = (label: string, run: () => void, extra = "") => button(label, run, { className: `zen-btn${extra}` });
  const actions = el("div", "zen-newpage-actions");
  const cancel = action("Cancel", () => requestClose());
  const setUp = action("Set Up an Agent…", () => {
    close();
    opts.onSetUpAgent();
  });
  const read = action("Read", () => void start(), " zen-btn-primary");
  const reread = action("Read again", () => void start(), " zen-btn-primary");
  const stop = action("Stop", () => {
    stopped = true;
    void api.cancelAgent(run).catch((err) => fail(message(err)));
  });
  const save = action("Save", () => void doSave(), " zen-btn-primary");
  const why = el("span", "zen-newpage-hint zen-import-why", "Choose a source to read");
  actions.append(why, cancel, setUp, stop, read, reread, save);
  const foot = el("div", "zen-import-foot");
  foot.append(actions);

  // The left column: the sources, then the page's settings, then the buttons, on a rule at the bottom.
  const settings = el("div", "zen-import-settings");
  settings.append(top, nameHint, keepRow);
  const side = el("div", "zen-import-side");
  side.append(list.el, settings, foot);
  const columns = el("div", "zen-import-columns");
  columns.append(side, result);

  form.append(title, columns);
  form.addEventListener("submit", (e) => e.preventDefault());
  form.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && e.metaKey) {
      e.preventDefault();
      void doSave();
    } else if (e.key === "Enter" && (e.target as Element).tagName === "INPUT") e.preventDefault();
  });
  backdrop.append(form);

  const options = (): ImportOptions => ({ agent: agentPick.value, template });

  /** Shows what the state allows. */
  function update(): void {
    const noAgent = agentsKnown && agents.length === 0;
    const reading = state === "reading";
    const busy = reading || state === "saving";
    const page = shown && !reading;
    title.textContent = kind() === "text" ? "New from file" : "New from photo";
    list.draw(sources, draft ? draft.steps ?? 0 : 6, busy);
    none.hidden = !noAgent;
    setUp.hidden = !noAgent;
    const needs = draft !== null && (again || signature() !== readOf);
    read.hidden = noAgent || draft !== null || busy;
    read.textContent = state === "failed" ? "Try Again" : "Read";
    reread.hidden = noAgent || !needs || busy;
    read.disabled = reread.disabled = !agentsKnown || template === "" || recipes().length === 0;
    why.hidden = busy || recipes().length > 0;
    stop.hidden = !reading;
    save.hidden = !page;
    save.disabled = state === "saving" || folderPick.value === "";
    cancel.disabled = state === "saving";
    templatePick.disabled = busy;
    agentPick.disabled = busy;
    agentField.hidden = agents.length < 2;
    folderField.hidden = !page;
    nameField.hidden = !page;
    nameHint.hidden = !page || nameHint.textContent === "";
    keepRow.hidden = keep.hidden = kind() !== "photos" || !chosen()?.original;
    keepNote.hidden = !keepBox.checked;
    progress.hidden = !reading;
    checks.el.hidden = !page;
    sourceToggle.hidden = !page;
    watch.hidden = !reading;
    watch.setAttribute("aria-pressed", String(watching));
    toolbar.hidden = !page && !reading;
    stream.hidden = !reading || !watching;
    skeleton.hidden = page || noAgent;
    rendered.hidden = !page || source;
    sourceBox.hidden = !page || !source;
    error.hidden = error.textContent === "";
    const names = recipes().map((f) => f.name);
    const what = names.length < 3 ? names.join(" and ") : `${names[0]} and ${names.length - 1} more`;
    status.textContent = reading ? `Reading ${what}…` : state === "saving" ? "Saving…" : state === "ready" && shown ? "Ready to check" : "";
    // What to do next, while there is no page to show.
    const [head, line] = reading
      ? [`Reading ${what}…`, "The agent is writing the page. It appears here when it is ready; nothing is saved until you press Save."]
      : recipes().length === 0
        ? ["Choose what to read", "Set at least one source on the left to Recipe: that is what the agent reads. Dish and step photos are never sent."]
        : template === ""
          ? ["Choose a template", "Pick the kind of page on the left, such as Recipe, then press Read."]
          : state === "failed"
            ? ["It did not work", "Check the message above, then press Try Again."]
            : ["Ready to read", "Press Read. The agent reads the Recipe sources and writes the page here, for you to check before saving."];
    guideHead.textContent = head;
    guideText.textContent = line;
    guide.hidden = page || noAgent;
    skeleton.classList.toggle("zen-import-skeleton-busy", reading);
  }
  keepBox.addEventListener("change", update);
  templatePick.addEventListener("change", () => {
    template = templatePick.value;
    update();
  });

  function showError(why: string): void {
    error.textContent = why;
    update();
  }

  // Roles and files.

  function sendRoles(): void {
    const roles = sources.map((f) => ({ id: f.id, role: f.role, step: f.step }));
    saved = saved.then(() => api.setImportRoles(imported, roles)).catch((err) => {
      if (!closed) showError(message(err));
    });
  }

  /** After the list changed: the choices, the pictures and the page follow. */
  function changed(): void {
    syncCuts();
    update();
    if (draft) void render();
  }

  function setRole(file: number, value: string): void {
    const role = roleOf(value);
    sources = sources.map((f) => {
      if (f.id === file) return { ...f, ...role };
      // A page has one dish photo.
      return role.role === "dish" && f.role === "dish" ? { ...f, role: "", step: 0 } : f;
    });
    list.say(claim(sources.filter((f) => f.id === file)));
    sendRoles();
    changed();
  }

  /** A chosen dish or step photo wins over a picture found for the same place. */
  function claim(files: ImportSource[]): string {
    const notes: string[] = [];
    for (const s of files) {
      if (s.role !== "dish" && s.role !== "step") continue;
      const value = s.role === "dish" ? "cover" : `step${s.step}`;
      for (const f of found) {
        if (f.value !== value) continue;
        f.value = "none";
        const place = s.role === "dish" ? "the cover" : `step ${s.step}`;
        notes.push(kind() === "text" ? `Your photo replaces the picture of the text for ${place}.` : `Your photo replaces the picture the agent found for ${place}.`);
      }
    }
    return Array.from(new Set(notes)).join(" ");
  }

  /** A photo of a step the page does not have is not used. */
  function dropSteps(steps: number): string[] {
    const gone: string[] = [];
    sources = sources.map((f) => {
      if (f.role !== "step" || f.step <= steps) return f;
      gone.push(`${f.name} is left out: the page has no step ${f.step}.`);
      return { ...f, role: "", step: 0 };
    });
    if (gone.length > 0) sendRoles();
    return gone;
  }

  function adopt(files: ImportFiles): void {
    const known = new Set(sources.map((f) => f.id));
    sources = files.files.map((f) => ({ ...f }));
    error.textContent = "";
    const notes = claim(sources.filter((f) => !known.has(f.id)));
    const gone = draft ? dropSteps(draft.steps ?? 0) : [];
    list.say([notes, ...gone].filter(Boolean).join(" "));
    changed();
  }

  async function addFiles(): Promise<void> {
    try {
      await saved;
      const files = await api.addImportFiles(imported);
      if (!closed && files.id !== "") adopt(files);
    } catch (err) {
      if (!closed) showError(message(err));
    }
  }

  const offDrop = api.on("import:files", (e) => {
    if (closed || state === "saving") return;
    if (e.error) return showError(e.error);
    if (e.id === imported) adopt(e);
  });

  // The pictures found, under the file each is in.

  function makeFound(picture: ImportPicture, i: number): Found {
    const file = picture.source || (kind() === "text" ? sources.find((f) => f.kind === "text")?.id : opts.files.files[picture.photo]?.id) || 0;
    const card = el("li", "zen-import-picture");
    const label = el("label", "zen-choice");
    const tick = el("input");
    tick.type = "checkbox";
    tick.checked = true;
    label.append(tick, crop(picture.src || sources.find((f) => f.id === file)?.photo || "", picture.box, picture.alt));
    const pick = el("select", "zen-field");
    pick.setAttribute("aria-label", `Role of picture ${i + 1}: ${picture.alt}`);
    card.append(label, pick);
    const f: Found = {
      picture, source: file, on: true, card, tick, pick,
      value: picture.role === "cover" ? "cover" : picture.role === "step" ? `step${picture.step}` : "none",
    };
    tick.addEventListener("change", () => {
      f.on = tick.checked;
      void render();
    });
    pick.addEventListener("change", () => {
      f.value = pick.value;
      // A page has one cover.
      if (f.value === "cover") found.forEach((other) => { if (other !== f && other.value === "cover") other.value = "none"; });
      syncCuts();
      void render();
    });
    return f;
  }

  function syncCuts(): void {
    const dish = sources.some((f) => f.role === "dish");
    const steps = draft?.steps ?? 0;
    for (const f of found) {
      if (dish && f.value === "cover") f.value = "none";
      setOptions(f.pick, [
        { value: "cover", label: "Cover", disabled: dish },
        ...Array.from({ length: steps }, (_, n) => ({ value: `step${n + 1}`, label: `Step ${n + 1}` })),
        { value: "none", label: "Not used" },
      ], f.value);
    }
    for (const file of sources) {
      const box = list.cuts(file.id);
      const mine = found.filter((f) => f.source === file.id).map((f) => f.card);
      if (box && (box.childElementCount !== mine.length || mine.some((c, i) => box.children[i] !== c))) box.replaceChildren(...mine);
    }
  }

  /** The ticked pictures with a role, of files still there, as they are saved. */
  const chosenPictures = () => found
    .filter((f) => f.on && f.value !== "none" && sources.some((s) => s.id === f.source))
    .map((f) => ({ found: f, ...roleOf(f.value) }))
    .map(({ found: f, role, step }) => ({ photo: f.picture.photo, box: f.picture.box, role, step, alt: f.picture.alt, from: f }));

  /** The items of the numbered lists under the steps' heading, else of the first one. */
  function stepItems(box: HTMLElement): Element[] {
    const under = (draft?.stepHeading ?? "").toLowerCase();
    const heading = Array.from(box.querySelectorAll("h2")).find((h) => h.textContent?.replace(/[#¶]/g, "").trim().toLowerCase() === under);
    const items: Element[] = [];
    for (let at = heading?.nextElementSibling; at && at.tagName !== "H2"; at = at.nextElementSibling) {
      if (at.tagName === "OL") items.push(...Array.from(at.children));
    }
    return items.length > 0 ? items : Array.from(box.querySelector("ol")?.children ?? []);
  }

  /** The steps of the edited page: the choices follow them, and a role that is gone is not used. */
  function followSteps(box: HTMLElement): void {
    if (!draft || (text === draft.text && draft.steps === stepCount)) return;
    const steps = stepItems(box).length;
    if (steps === draft.steps) return;
    draft = { ...draft, steps };
    const gone: string[] = [];
    found.forEach((f, i) => {
      const step = f.value.startsWith("step") ? Number(f.value.slice(4)) : 0;
      if (step <= steps) return;
      f.value = "none";
      gone.push(`Picture ${i + 1} is left out: the page has no step ${step}.`);
    });
    gone.push(...dropSteps(steps));
    list.say(gone.join(" "));
    syncCuts();
    update();
  }

  /** The pictures where they will be in the page: they are not on disk yet. */
  function placePictures(box: HTMLElement): void {
    const items = stepItems(box);
    const place = (picture: HTMLElement, step: number) => {
      picture.classList.add("zen-import-placed");
      if (step > 0) items[step - 1]?.append(picture);
      else {
        const heading = box.querySelector("h1");
        if (heading) heading.after(picture);
        else box.prepend(picture);
      }
    };
    for (const p of chosenPictures()) {
      const src = p.from.picture.src || sources.find((f) => f.id === p.from.source)?.photo || "";
      place(crop(src, p.box, p.alt), p.role === "step" ? p.step : 0);
    }
    for (const f of sources) {
      if (f.role === "dish" || f.role === "step") place(crop(f.photo, [0, 0, 1, 1], f.name), f.role === "step" ? f.step : 0);
    }
  }

  // Reading.

  function fail(why: string): void {
    state = "failed";
    again = draft !== null;
    run = "";
    error.textContent = why;
    update();
  }

  async function start(allowed = false): Promise<void> {
    if (closed || state === "reading" || state === "saving" || template === "" || recipes().length === 0) return;
    const mine = ++turn;
    const o = options();
    const before = state;
    state = "reading";
    run = "";
    early = [];
    stopped = false;
    watching = false;
    readingOf = signature();
    error.textContent = "";
    stream.textContent = "";
    update();
    try {
      await saved;
      const got = await api.startImport(imported, o);
      if (closed || mine !== turn) return void api.cancelAgent(got).catch(() => {});
      run = got;
      for (const e of early.splice(0)) onOutput(e);
    } catch (err) {
      if (closed || mine !== turn) return;
      if (allowed || !message(err).includes(AGENT_NOT_ALLOWED)) return fail(message(err));
      state = before;
      update();
      if (await askAllow(o)) await start(true);
    }
  }

  /** The first use: the photos and the exact text, then the permission. */
  async function askAllow(o: ImportOptions): Promise<boolean> {
    const yes = await confirmAgentUse({
      doc,
      agent: o.agent,
      request: { action: "ask", title: "", text: "" },
      host: { agents: () => api.agents(), agentPrompt: () => api.importPrompt(imported, o) },
      photos: kind() === "photos" ? recipes().map((f) => f.photo) : undefined,
    });
    if (!yes || closed) return false;
    try {
      await api.importAllow(imported, o);
    } catch (err) {
      fail(message(err));
      return false;
    }
    return true;
  }

  function onOutput(e: AgentOutput): void {
    if (closed || state !== "reading") return;
    if (run === "") return void early.push(e);
    if (e.id !== run) return;
    if (e.text) {
      stream.textContent += e.text;
      stream.scrollTop = stream.scrollHeight;
    }
    if (!e.done) return;
    if (e.error) return fail(stopped && /cancel/i.test(e.error) ? "Stopped." : e.error);
    void finish(turn);
  }
  const off = api.on("agent:output", onOutput);

  async function finish(mine: number): Promise<void> {
    let d: ImportDraft;
    try {
      d = await api.importDraft(imported);
    } catch (err) {
      if (!closed && mine === turn) fail(message(err));
      return;
    }
    if (closed || mine !== turn) return;
    draft = d;
    readOf = readingOf;
    again = false;
    stepCount = d.steps ?? 0;
    text = sourceBox.value = d.text;
    wanted = name.value = d.name;
    nameHint.textContent = "";
    folderPick.replaceChildren(option("", "Choose a category"), ...d.folders.map((f) => option(f.path, f.title)));
    folderPick.value = d.folders.some((f) => f.path === d.folder) ? d.folder : "";
    checks.reset(d.checks ?? d.check.map((line): ImportCheck => ({ kind: "other", text: line, field: "", section: "", quote: "", value: "" })));
    found = (d.pictures ?? []).map(makeFound);
    const gone = dropSteps(d.steps ?? 0);
    list.say([claim(sources), ...gone].filter(Boolean).join(" "));
    syncCuts();
    source = false;
    sourceToggle.setAttribute("aria-pressed", "false");
    void rename();
    // A change while this one gets ready starts another: the page is shown when the last one is there.
    for (let last = render(); ; last = rendering) {
      await last;
      if (last === rendering) break;
    }
    if (closed || mine !== turn) return;
    shown = true;
    state = "ready";
    run = "";
    update();
    if (checks.open() > 0) checks.list.focus();
  }

  let rendering: Promise<void> = Promise.resolve(); // the latest render
  function render(): Promise<void> {
    return (rendering = renderNow());
  }

  /** Renders the text off screen and swaps it in once it is styled and its pictures are there. */
  async function renderNow(): Promise<void> {
    if (!draft) return;
    const mine = ++renderTurn;
    const at = folderPick.value && folderPick.value !== "." ? `${folderPick.value}/` : "";
    let box: HTMLElement;
    try {
      const page = await api.preview(`${at}${name.value || "page"}.md`, text);
      if (closed || mine !== renderTurn) return;
      box = el("div", "zen-page");
      staging.replaceChildren(box);
      mountPage(box, page);
      followSteps(box);
      placePictures(box);
      box.addEventListener("click", (ev) => {
        if ((ev.target as Element | null)?.closest?.("a")) ev.preventDefault();
      });
      await whenReady(box, page.assets.css);
    } catch (err) {
      // The text stays readable as it is.
      box = el("pre", "zen-import-plain", text);
      console.warn("zen: the preview of the imported page failed", message(err));
    }
    if (closed || mine !== renderTurn) return;
    box.classList.add("zen-import-fade");
    rendered.replaceChildren(box);
  }

  // Fixes and edits.

  /** Puts next in Source as typing would, so that Undo takes it back in one step. */
  function replaceText(next: string): void {
    const old = sourceBox.value;
    text = next;
    if (old === next) return;
    let head = 0;
    while (head < old.length && head < next.length && old[head] === next[head]) head++;
    let tail = 0;
    while (tail < old.length - head && tail < next.length - head && old[old.length - 1 - tail] === next[next.length - 1 - tail]) tail++;
    const hidden = sourceBox.hidden;
    const focused = doc.activeElement as HTMLElement | null;
    sourceBox.hidden = false;
    sourceBox.focus();
    sourceBox.setSelectionRange(head, old.length - tail);
    doc.execCommand?.("insertText", false, next.slice(head, next.length - tail));
    if (sourceBox.value !== next) sourceBox.value = next;
    sourceBox.hidden = hidden;
    focused?.focus?.();
  }

  function request(more: Partial<ImportFix>): ImportFix {
    return { text, folder: folderPick.value, name: name.value.trim(), ...more };
  }

  /** One fix at a time, each on the text the one before left. */
  function fix(check: ImportCheck, more: Partial<ImportFix>): Promise<unknown> {
    const mine = turn;
    fixing = fixing.then(async () => {
      if (closed || mine !== turn) return;
      try {
        const fixed = await api.fixImport(imported, request(more));
        if (closed || mine !== turn) return;
        error.textContent = "";
        replaceText(fixed.text);
        checks.done(check);
        checks.update(fixed.checks);
        if (more.section) {
          setSource(true);
          const lines = sourceBox.value.split("\n");
          const at = lines.slice(0, fixed.line - 1).join("\n").length + (fixed.line > 1 ? 1 : 0);
          sourceBox.setSelectionRange(at, at + (lines[fixed.line - 1]?.length ?? 0));
        } else {
          checks.list.focus();
          update();
          await render();
        }
      } catch (err) {
        if (!closed) showError(message(err));
      }
    });
    return fixing;
  }

  function recheck(): Promise<unknown> {
    const mine = turn;
    fixing = fixing.then(async () => {
      if (closed || mine !== turn || !draft) return;
      try {
        const fixed = await api.fixImport(imported, request({}));
        if (!closed && mine === turn) checks.update(fixed.checks);
      } catch (err) {
        if (!closed) showError(message(err));
      }
    });
    return fixing;
  }

  function setSource(on: boolean): void {
    source = on;
    sourceToggle.setAttribute("aria-pressed", String(on));
    update();
    if (on) sourceBox.focus();
    else void render();
  }

  /** The name in the chosen category: a taken one gets -2, and the dialog says so. */
  async function rename(): Promise<void> {
    if (!draft) return;
    const asked = wanted;
    try {
      await saved;
      const free = await api.importName(imported, folderPick.value, asked);
      if (closed || asked !== wanted) return;
      name.value = free;
      nameHint.textContent = free !== asked ? `${asked}.md exists, so it is saved as ${free}.md.` : "";
      update();
    } catch (err) {
      if (!closed) showError(message(err));
    }
  }
  folderPick.addEventListener("change", () => {
    update();
    void rename().then(() => {
      void recheck();
      return render();
    });
  });
  name.addEventListener("change", () => {
    wanted = name.value.trim();
    void rename();
  });

  async function doSave(): Promise<void> {
    if (closed || !shown || state === "reading" || state === "saving" || folderPick.value === "") return;
    state = "saving";
    error.textContent = "";
    update();
    try {
      await fixing;
      await saved;
      const page: ImportSave = {
        folder: folderPick.value,
        name: name.value.trim(),
        text,
        keepOriginal: !keep.hidden && keepBox.checked,
        pictures: chosenPictures().map(({ from: _, ...p }) => p),
      };
      const path = await api.saveImport(imported, page);
      close(true);
      opts.onSaved(path);
    } catch (err) {
      if (closed) return;
      state = "ready";
      showError(message(err));
    }
  }

  /** Esc, Cancel and a click outside: a page that was read is not thrown away without asking. */
  function requestClose(): void {
    if (state === "saving" || discarding) return;
    if (!draft) return close();
    discarding = true;
    confirmDialog({
      doc,
      title: "Discard this page?",
      message: "The page has not been saved.",
      confirm: "Discard",
      onConfirm: () => close(),
      onClose: () => { discarding = false; },
    });
  }

  const onKey = (e: KeyboardEvent) => {
    if (!backdrop.isConnected) return; // the document was emptied under it
    // A dialog or the zoom in front has its own keys.
    if (doc.querySelector(".zen-confirm") || zoom?.isOpen) return;
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      requestClose();
    } else if (e.key === "Tab") {
      const items = Array.from(form.querySelectorAll<HTMLElement>("input, select, textarea, button, ul[tabindex]"))
        .filter((x) => !x.closest("[hidden], .zen-import-staging") && !(x as HTMLButtonElement).disabled);
      const first = items[0];
      const last = items[items.length - 1];
      if (!first) return;
      if (e.shiftKey && (doc.activeElement === first || !form.contains(doc.activeElement))) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && (doc.activeElement === last || !form.contains(doc.activeElement))) { e.preventDefault(); first.focus(); }
    }
  };
  doc.addEventListener("keydown", onKey, true);
  backdrop.addEventListener("mousedown", (e) => { if (e.target === backdrop) requestClose(); });
  const onHide = () => close();
  doc.defaultView?.addEventListener("pagehide", onHide);

  // While the dialog is open, a drop adds to it (app/file-drop draws the state).
  const dropLabel = doc.querySelector(".zen-file-drop span");
  const openLabel = dropLabel?.textContent ?? "";
  if (dropLabel) dropLabel.textContent = "Drop to add";

  const before = doc.activeElement as HTMLElement | null;
  function close(done = false): void {
    if (closed) return;
    closed = true;
    off();
    offDrop();
    if (dropLabel) dropLabel.textContent = openLabel;
    doc.removeEventListener("keydown", onKey, true);
    doc.defaultView?.removeEventListener("pagehide", onHide);
    zoom?.destroy();
    backdrop.remove();
    // Go drops the files and the draft, and stops what is reading.
    if (!done) void api.cancelImport(imported).catch(() => {});
    if (before?.isConnected) before.focus();
    opts.onClose();
  }

  doc.body.append(backdrop);
  update();
  templatePick.focus();

  api.agents().then((all) => {
    if (closed) return;
    agents = all;
    agentsKnown = true;
    agentPick.replaceChildren(...all.map((a) => option(a.id, a.id)));
    agentPick.value = (all.find((a) => a.default) ?? all[0])?.id ?? "";
    update();
  }, (err) => showError(message(err)));
  api.importTemplateFor(opts.folder).then((rule) => {
    if (closed || template !== "" || !templates.some((t) => t.id === rule)) return;
    template = templatePick.value = rule;
    update();
  }, () => { /* you choose */ });

  return { el: backdrop, close: () => close() };
}
