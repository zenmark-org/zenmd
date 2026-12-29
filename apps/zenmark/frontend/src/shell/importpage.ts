// File › New from Photo or File… (engine/page-import): the chosen photos or text file are read by an agent into a page
// of a template, shown beside the original to check, and written only on Save. The New Page dialog's frame, the Agent
// panel's first-use dialog, the page's own renderer and image zoom. Go keeps the files and the draft under files.id;
// closing the dialog drops them.
import type { AgentInfo, AgentOutput } from "../api";
import type { Api, ImportDraft, ImportFiles, ImportOptions, ImportSave } from "../api";
import { AGENT_NOT_ALLOWED, button, confirmAgentUse, confirmDialog, el, mountPage } from "@zenmd/kit";
import { installImageZoom, type ImageZoom } from "@zenmd/runtime/zoom/zoom";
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

/** A picture found (engine/import-images): where it is in a photo, and what it is for. "" is not used. A negative photo
 * is one attached to a text file (engine/import-text-photos): the whole photo, never sent to the agent. */
type Picture = { photo: number; box: number[]; role: string; step: number; alt: string; src?: string };
type Draft = ImportDraft & { pictures?: Picture[]; steps?: number; stepHeading?: string };
type Found = { picture: Picture; on: boolean; value: string }; // value: "cover", "step3" or "none"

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

type State = "setup" | "reading" | "failed" | "ready" | "saving";

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

let seq = 0;

export function openImportPage(opts: ImportPageOptions): ImportPageDialog {
  const { api, doc, files } = opts;
  const id = ++seq;
  const photos = files.kind === "photos";

  let state: State = "setup";
  let agents: AgentInfo[] = [];
  let template = "";
  let dish = -1;
  let shown = 0;
  let run = ""; // the request that reads
  let early: AgentOutput[] = []; // events that came before the request's id did
  let turn = 0; // of reading: a later one, or closing, makes an earlier one's results stale
  let stopped = false;
  let draft: Draft | null = null;
  let found: Found[] = [];
  let stepCount = 0; // of the page as it was read
  let wanted = ""; // the name asked for, before a taken one got -2
  let text = "";
  let source = false;
  let closed = false;
  let zoom: ImageZoom | null = null;
  let discarding = false;

  const backdrop = el("div", "zen-newpage-backdrop");
  const form = el("form", "zen-newpage zen-import");
  form.setAttribute("role", "dialog");
  form.setAttribute("aria-modal", "true");
  form.noValidate = true;
  const title = el("h2", "zen-newpage-title", photos ? "New from photo" : "New from file");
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
    const o = el("option", undefined, label);
    o.value = value;
    return o;
  };

  // The choices.
  const templatePick = el("select", "zen-newpage-template zen-import-template");
  templatePick.append(option("", "Choose a template"), ...files.templates.map((t) => option(t.id, t.name)));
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

  // The original, on the left.
  const original = el("div", "zen-import-original");
  const photoBox = el("div", "zen-import-photo");
  const photo = el("img");
  photo.addEventListener("click", () => (zoom ??= installImageZoom(doc.body)).open(photo));
  const pager = el("div", "zen-import-pager");
  const count = el("span", "zen-import-count");
  const previous = button("‹", () => show(shown - 1), { title: "Previous photo" });
  const next = button("›", () => show(shown + 1), { title: "Next photo" });
  pager.append(previous, count, next);
  const role = el("div", "zen-import-role");
  role.setAttribute("role", "radiogroup");
  role.setAttribute("aria-label", "What this photo is");
  const radio = (label: string, onPick: () => void) => {
    const l = el("label");
    const input = el("input");
    input.type = "radio";
    input.name = `zen-import-role-${id}`;
    input.addEventListener("change", onPick);
    l.append(input, label);
    role.append(l);
    return input;
  };
  const isText = radio("Recipe text", () => { if (dish === shown) dish = -1; });
  const isDish = radio("Dish photo", () => { dish = shown; });
  if (photos) {
    photoBox.append(photo);
    original.append(photoBox, pager, role);
  } else {
    original.append(el("p", "zen-import-file", files.files.map((f) => f.name).join(", ")));
  }

  // The pictures found, under the original.
  const pictureList = el("ul", "zen-import-pictures");
  pictureList.setAttribute("aria-label", "Pictures");
  const pictureNote = el("p", "zen-newpage-hint zen-import-note");
  pictureNote.setAttribute("aria-live", "polite");
  original.append(pictureList, pictureNote);
  // The photos attached to a text file, in the order they were chosen: picture -1 is the first.
  const attached = photos ? [] : files.files.filter((f) => f.photo !== "");
  const isAttached = (p: Picture) => p.photo < 0;
  const sourceOf = (p: Picture) => p.src || files.files[p.photo]?.photo || "";

  function listPictures(): void {
    const dishCover = photos && dish >= 0 && chosen()?.dish === true;
    const selects: HTMLSelectElement[] = [];
    // Before there is a draft, the attached photos are shown as they were chosen.
    if (!draft) {
      pictureList.replaceChildren(...attached.map((a) => {
        const card = el("li", "zen-import-picture");
        card.append(crop(a.photo, [0, 0, 1, 1], a.name));
        return card;
      }));
      return;
    }
    pictureList.replaceChildren(...found.map((f, i) => {
      const card = el("li", "zen-import-picture");
      const mine = isAttached(f.picture);
      const file = mine ? attached[-1 - f.picture.photo]?.name ?? "" : "";
      const label = el("label", "zen-choice");
      const tick = el("input");
      tick.type = "checkbox";
      tick.checked = f.on;
      tick.addEventListener("change", () => {
        f.on = tick.checked;
        void render();
      });
      const thumb = crop(sourceOf(f.picture), f.picture.box, f.picture.alt || file);
      label.append(tick, thumb);
      const pick = el("select", "zen-field");
      pick.setAttribute("aria-label", `Role of picture ${i + 1}: ${f.picture.alt || file}`);
      const cover = option("cover", "Cover");
      cover.disabled = dishCover;
      pick.append(cover, ...Array.from({ length: draft?.steps ?? 0 }, (_, n) => option(`step${n + 1}`, `Step ${n + 1}`)), option("none", mine ? "Leave out" : "Not used"));
      pick.value = f.value;
      pick.addEventListener("change", () => {
        f.value = pick.value;
        // A page has one cover.
        if (f.value === "cover") {
          found.forEach((other, j) => {
            if (other !== f && other.value === "cover") other.value = selects[j].value = "none";
          });
        }
        void render();
      });
      selects.push(pick);
      // An attached photo is left out by its role alone.
      card.append(mine ? thumb : label, pick);
      return card;
    }));
  }

  /** The ticked pictures with a role, as they are saved. */
  const chosenPictures = () => found.filter((f) => f.on && f.value !== "none").map(({ picture: p, value }) => ({
    photo: p.photo,
    box: p.box,
    role: value === "cover" ? "cover" : "step",
    step: value === "cover" ? 0 : Number(value.slice("step".length)),
    alt: p.alt,
  }));

  /** The items of the numbered lists under the steps' heading, else of the first one. */
  function stepItems(box: HTMLElement): Element[] {
    const wanted = (draft?.stepHeading ?? "").toLowerCase();
    const heading = Array.from(box.querySelectorAll("h2")).find((h) => h.textContent?.replace(/[#¶]/g, "").trim().toLowerCase() === wanted);
    const items: Element[] = [];
    for (let at = heading?.nextElementSibling; at && at.tagName !== "H2"; at = at.nextElementSibling) {
      if (at.tagName === "OL") items.push(...Array.from(at.children));
    }
    return items.length > 0 ? items : Array.from(box.querySelector("ol")?.children ?? []);
  }

  /** The steps of the edited page: the choices follow them, and a role that is gone is not used. */
  function followSteps(box: HTMLElement): void {
    if (!draft || found.length === 0 || (text === draft.text && draft.steps === stepCount)) return;
    const steps = stepItems(box).length;
    if (steps === draft.steps) return;
    draft = { ...draft, steps };
    const gone: string[] = [];
    found.forEach((f, i) => {
      const step = f.value.startsWith("step") ? Number(f.value.slice("step".length)) : 0;
      if (step <= steps) return;
      f.value = "none";
      const name = isAttached(f.picture) ? attached[-1 - f.picture.photo]?.name : undefined;
      gone.push(`${name || `Picture ${i + 1}`} is left out: the page has no step ${step}.`);
    });
    pictureNote.textContent = gone.join(" ");
    listPictures();
    update();
  }

  /** The pictures where they will be in the page: they are not on disk yet. */
  function placePictures(box: HTMLElement): void {
    const items = stepItems(box);
    for (const p of chosenPictures()) {
      const f = found.find((x) => x.picture.photo === p.photo && x.picture.box === p.box)!;
      const picture = crop(sourceOf(f.picture), p.box, p.alt);
      picture.classList.add("zen-import-placed");
      if (p.role === "step") items[p.step - 1]?.append(picture);
      else {
        const title = box.querySelector("h1");
        if (title) title.after(picture);
        else box.prepend(picture);
      }
    }
  }

  // The page, on the right.
  const result = el("div", "zen-import-result");
  const status = el("p", "zen-import-status");
  status.setAttribute("role", "status");
  const error = el("p", "zen-newpage-error");
  error.setAttribute("role", "alert");
  const none = el("p", "zen-import-none", "No agent is set up.");
  const stream = el("pre", "zen-import-stream");
  const checkHead = el("h3", "zen-panel-heading", "To check");
  checkHead.id = `zen-import-check-${id}`;
  const check = el("ul", "zen-import-check");
  check.tabIndex = 0;
  check.setAttribute("aria-labelledby", checkHead.id);
  const sourceToggle = button("Source", () => setSource(!source));
  sourceToggle.classList.add("zen-import-toggle");
  const rendered = el("div", "zen-import-render");
  const sourceBox = el("textarea", "zen-import-source");
  sourceBox.spellcheck = false;
  sourceBox.setAttribute("aria-label", "Source of the page");
  sourceBox.addEventListener("input", () => { text = sourceBox.value; });
  sourceBox.addEventListener("change", () => void render());
  result.append(status, error, none, stream, checkHead, check, sourceToggle, rendered, sourceBox);

  const columns = el("div", "zen-import-columns");
  columns.append(original, result);

  // The foot.
  const keep = el("label", "zen-import-keep");
  const keepBox = el("input");
  keepBox.type = "checkbox";
  keepBox.checked = files.keepOriginal;
  keep.append(keepBox, "Keep the original");
  const keepNote = el("span", "zen-newpage-hint", "It is published if you export this folder as a website.");
  const keepRow = el("div", "zen-import-keeprow");
  keepRow.append(keep, keepNote);
  const actions = el("div", "zen-newpage-actions");
  const cancel = button("Cancel", () => requestClose());
  const setUp = button("Set Up an Agent…", () => {
    close();
    opts.onSetUpAgent();
  });
  const read = button("Read", () => void start());
  read.classList.add("primary");
  const stop = button("Stop", () => {
    stopped = true;
    void api.cancelAgent(run).catch((err) => fail(message(err)));
  });
  const save = button("Save", () => void doSave());
  save.classList.add("primary");
  actions.append(cancel, setUp, stop, read, save);
  const foot = el("div", "zen-import-foot");
  foot.append(keepRow, actions);

  form.append(title, top, nameHint, columns, foot);
  form.addEventListener("submit", (e) => e.preventDefault());
  form.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && e.metaKey) {
      e.preventDefault();
      void doSave();
    } else if (e.key === "Enter" && (e.target as Element).tagName === "INPUT") e.preventDefault();
  });
  backdrop.append(form);

  const chosen = () => files.templates.find((t) => t.id === template);
  const options = (): ImportOptions => ({
    agent: agentPick.value,
    template,
    dish: photos && chosen()?.dish ? dish : -1,
  });

  /** Shows what the state allows. */
  function update(): void {
    const noAgent = agentsKnown && agents.length === 0;
    const before = state === "setup" || state === "failed";
    const after = state === "ready" || state === "saving";
    none.hidden = !noAgent;
    setUp.hidden = !noAgent;
    read.hidden = noAgent || !before;
    read.textContent = state === "failed" ? "Try Again" : "Read";
    read.disabled = !agentsKnown || template === "" || (photos && chosen()?.dish === true && files.files.length === 1 && dish === 0);
    stop.hidden = state !== "reading";
    save.hidden = !after;
    save.disabled = state === "saving" || folderPick.value === "";
    cancel.disabled = state === "saving";
    templatePick.disabled = !before;
    agentPick.disabled = !before;
    agentField.hidden = agents.length < 2;
    folderField.hidden = !after;
    nameField.hidden = !after;
    nameHint.hidden = !after || nameHint.textContent === "";
    role.hidden = !before || !photos || !chosen()?.dish;
    keepRow.hidden = keep.hidden = !photos || !chosen()?.original;
    keepNote.hidden = !keepBox.checked;
    pictureList.hidden = draft ? !after || found.length === 0 : attached.length === 0;
    pictureNote.hidden = !after || pictureNote.textContent === "";
    stream.hidden = state !== "reading";
    checkHead.hidden = check.hidden = !after || check.childElementCount === 0;
    sourceToggle.hidden = !after;
    rendered.hidden = !after || source;
    sourceBox.hidden = !after || !source;
    error.hidden = error.textContent === "";
    status.textContent = state === "reading" ? "Reading…" : state === "ready" ? "Ready to check" : state === "saving" ? "Saving…" : "";
  }
  keepBox.addEventListener("change", update);

  function show(i: number): void {
    if (!photos) return;
    const n = files.files.length;
    shown = Math.min(Math.max(i, 0), n - 1);
    photo.src = files.files[shown].photo;
    photo.alt = `Photo ${shown + 1}: ${files.files[shown].name}`;
    count.textContent = `${shown + 1} of ${n}`;
    previous.disabled = shown === 0;
    next.disabled = shown === n - 1;
    isDish.checked = dish === shown;
    isText.checked = dish !== shown;
    pager.hidden = n < 2;
    update();
  }
  role.addEventListener("change", update);

  templatePick.addEventListener("change", () => {
    template = templatePick.value;
    update();
  });

  function fail(why: string): void {
    state = "failed";
    run = "";
    error.textContent = why;
    update();
  }

  async function start(allowed = false): Promise<void> {
    if (closed || state === "reading" || template === "") return;
    const mine = ++turn;
    const o = options();
    state = "reading";
    run = "";
    early = [];
    stopped = false;
    error.textContent = "";
    stream.textContent = "";
    update();
    try {
      const got = await api.startImport(files.id, o);
      if (closed || mine !== turn) return void api.cancelAgent(got).catch(() => {});
      run = got;
      for (const e of early.splice(0)) onOutput(e);
    } catch (err) {
      if (closed || mine !== turn) return;
      if (allowed || !message(err).includes(AGENT_NOT_ALLOWED)) return fail(message(err));
      state = "setup";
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
      host: { agents: () => api.agents(), agentPrompt: () => api.importPrompt(files.id, o) },
      photos: photos ? files.files.filter((_, i) => i !== o.dish).map((f) => f.photo) : undefined,
    });
    if (!yes || closed) return false;
    try {
      await api.importAllow(files.id, o);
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
    let d: Draft;
    try {
      d = await api.importDraft(files.id);
    } catch (err) {
      if (!closed && mine === turn) fail(message(err));
      return;
    }
    if (closed || mine !== turn) return;
    draft = d;
    stepCount = d.steps ?? 0;
    pictureNote.textContent = "";
    text = sourceBox.value = d.text;
    wanted = name.value = d.name;
    nameHint.textContent = "";
    folderPick.replaceChildren(option("", "Choose a category"), ...d.folders.map((f) => option(f.path, f.title)));
    folderPick.value = d.folders.some((f) => f.path === d.folder) ? d.folder : "";
    check.replaceChildren(...d.check.map((line) => {
      const li = el("li", "zen-problem");
      li.dataset.severity = "warning";
      li.append(el("span", "zen-problem-dot"), el("span", undefined, line));
      return li;
    }));
    found = (d.pictures ?? []).map((picture) => ({
      picture,
      on: true,
      value: picture.role === "cover" ? "cover" : picture.role === "step" ? `step${picture.step}` : "none",
    }));
    listPictures();
    state = "ready";
    source = false;
    update();
    if (d.check.length > 0) check.focus();
    void render();
  }

  async function render(): Promise<void> {
    if (!draft) return;
    const at = folderPick.value && folderPick.value !== "." ? `${folderPick.value}/` : "";
    try {
      const page = await api.preview(`${at}${name.value || "page"}.md`, text);
      if (closed) return;
      const box = el("div", "zen-page");
      mountPage(box, page);
      // The dish photo is not on disk yet.
      if (photos && dish >= 0 && chosen()?.dish) {
        for (const img of Array.from(box.querySelectorAll("img"))) {
          if (/images(\/|%2F)/i.test(img.getAttribute("src") ?? "")) img.src = files.files[dish].photo;
        }
      }
      followSteps(box);
      placePictures(box);
      box.addEventListener("click", (ev) => {
        if ((ev.target as Element | null)?.closest?.("a")) ev.preventDefault();
      });
      rendered.replaceChildren(box);
    } catch (err) {
      // The text stays readable as it is.
      rendered.replaceChildren(el("pre", "zen-import-plain", text));
      console.warn("zen: the preview of the imported page failed", message(err));
    }
  }

  function setSource(on: boolean): void {
    source = on;
    sourceToggle.setAttribute("aria-pressed", String(on));
    update();
    if (on) sourceBox.focus();
    else void render();
  }
  sourceToggle.setAttribute("aria-pressed", "false");

  /** The name in the chosen category: a taken one gets -2, and the dialog says so. */
  async function rename(): Promise<void> {
    if (!draft) return;
    const asked = wanted;
    try {
      const free = await api.importName(files.id, folderPick.value, asked);
      if (closed || asked !== wanted) return;
      name.value = free;
      nameHint.textContent = free !== asked ? `${asked}.md exists, so it is saved as ${free}.md.` : "";
      update();
    } catch (err) {
      error.textContent = message(err);
      update();
    }
  }
  folderPick.addEventListener("change", () => {
    update();
    void rename().then(render);
  });
  name.addEventListener("change", () => {
    wanted = name.value.trim();
    void rename();
  });

  async function doSave(): Promise<void> {
    if (closed || state !== "ready" || folderPick.value === "") return;
    state = "saving";
    error.textContent = "";
    update();
    try {
      const page: ImportSave & { pictures: Omit<Picture, "src">[] } = {
        folder: folderPick.value,
        name: name.value.trim(),
        text,
        keepOriginal: !keep.hidden && keepBox.checked,
        pictures: chosenPictures(),
      };
      const path = await api.saveImport(files.id, page);
      close(true);
      opts.onSaved(path);
    } catch (err) {
      if (closed) return;
      state = "ready";
      error.textContent = message(err);
      update();
    }
  }

  /** Esc, Cancel and a click outside: a page that was read is not thrown away without asking. */
  function requestClose(): void {
    if (state === "saving" || discarding) return;
    if (state !== "ready") return close();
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
        .filter((x) => !x.closest("[hidden]") && !(x as HTMLButtonElement).disabled);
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

  const before = doc.activeElement as HTMLElement | null;
  function close(saved = false): void {
    if (closed) return;
    closed = true;
    off();
    doc.removeEventListener("keydown", onKey, true);
    doc.defaultView?.removeEventListener("pagehide", onHide);
    zoom?.destroy();
    backdrop.remove();
    // Go drops the files and the draft, and stops what is reading.
    if (!saved) void api.cancelImport(files.id).catch(() => {});
    if (before?.isConnected) before.focus();
    opts.onClose();
  }

  let agentsKnown = false;
  doc.body.append(backdrop);
  listPictures();
  show(0);
  update();
  templatePick.focus();

  api.agents().then((all) => {
    if (closed) return;
    agents = all;
    agentsKnown = true;
    agentPick.replaceChildren(...all.map((a) => option(a.id, a.id)));
    agentPick.value = (all.find((a) => a.default) ?? all[0])?.id ?? "";
    update();
  }, (err) => {
    error.textContent = message(err);
    update();
  });
  api.importTemplateFor(opts.folder).then((rule) => {
    if (closed || template !== "" || !files.templates.some((t) => t.id === rule)) return;
    template = templatePick.value = rule;
    update();
  }, () => { /* you choose */ });

  return { el: backdrop, close: () => close() };
}
