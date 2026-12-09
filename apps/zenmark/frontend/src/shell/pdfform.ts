// Settings › Export › PDF (ui/export-pdf-settings): the form that writes the open folder as one PDF file, in place in
// the page (no modal), built from the same parts as the website's form (exportform.ts, the same fields, buttons,
// status line and Save as folder defaults). Export PDF writes the file straight away, with no print panel (the app lays
// the document out in a preview window and writes it; pdf:export says how it went); Preview… opens the print preview
// with these options. The folder's defaults are export.pdf in .zenmd.yml. All text goes in through textContent.
import type { PdfExported, PdfOptions as ApiPdfOptions, PdfRun as ApiPdfRun } from "../api";
import { button, el, hasFeature, type BuildInfo } from "@zenmd/kit";
import { actionButton, check, createShell, message, nextId, pathField, radioGroup, saveDefaultsFlow, setBar, shownOut } from "./exportform";

export type { PdfExported } from "../api";

/** The page setup of the PDF (zenmd export pdf --page-size --margins --header --footer, export.pdf.page-size …). */
export type PdfSetup = { pageSize: string; margins: string; header: string; footer: string };
/** The form's options and what an export or a preview runs with: the api's, and the page setup. */
export type PdfOptions = ApiPdfOptions & Partial<PdfSetup>;
export type PdfRun = ApiPdfRun & Partial<PdfSetup>;

export const DEFAULT_SETUP: PdfSetup = { pageSize: "auto", margins: "0.5in", header: "", footer: "" };

/** The paper sizes of --page-size, in the order of the form: [value, label]. */
const PAPERS: [string, string][] = [["auto", "Auto"], ["a4", "A4"], ["a5", "A5"], ["letter", "Letter"], ["legal", "Legal"]];
const PLACEHOLDERS = ["title", "folder", "page", "pages", "date"];
const MAX_TEXT = 200;
const MIN_TEXT_MARGIN = (10 * 72) / 25.4;

/** The errors of a page setup, by field; a field that is fine has none. It follows engine/pagesetup (Parse) rule by rule. */
export type SetupErrors = Partial<Record<"margins" | "header" | "footer", string>>;

function length(s: string): number | undefined {
  const m = /^(\d+(?:\.\d+)?|\.\d+)(mm|cm|in|pt)$/.exec(s.toLowerCase());
  if (!m) return undefined;
  const v = parseFloat(m[1]);
  return m[2] === "mm" ? (v * 72) / 25.4 : m[2] === "cm" ? (v * 720) / 25.4 : m[2] === "in" ? v * 72 : v;
}

function textError(text: string): string {
  // Control characters are removed by the engine, so they do not count.
  const t = Array.from(text.replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/g, ""));
  if (t.length > MAX_TEXT) return `At most ${MAX_TEXT} characters; there are ${t.length}.`;
  const s = t.join("");
  for (let i = 0; i < s.length; ) {
    if (s[i] !== "{") { i++; continue; }
    if (s[i + 1] === "{") { i += 2; continue; }
    const end = s.indexOf("}", i);
    if (end < 0) return "A { is never closed; write {{ for a literal {.";
    const name = s.slice(i + 1, end);
    if (!PLACEHOLDERS.includes(name)) return `Unknown placeholder {${name}}; the known ones are ${PLACEHOLDERS.map((p) => `{${p}}`).join(", ")}.`;
    i = end + 1;
  }
  return "";
}

export function checkPageSetup(v: PdfSetup): SetupErrors {
  const errors: SetupErrors = {};
  const parts = v.margins.trim() === "" ? ["0.5in"] : v.margins.trim().split(/\s+/);
  let m: [number, number, number, number] | undefined;
  if (parts.length > 4) {
    errors.margins = `Give one to four lengths, such as 20mm or "25mm 20mm"; there are ${parts.length}.`;
  } else {
    const pt = parts.map(length);
    const badAt = pt.findIndex((x) => x === undefined);
    if (badAt >= 0) {
      errors.margins = `Write the margins as lengths with mm, cm, in or pt, such as 20mm; "${parts[badAt]}" is not one.`;
    } else {
      const [a, b = a, c = a, d = b] = pt as number[];
      m = [a, b, c, d];
    }
  }
  if (m) {
    // The paper of "auto" is not known here: the smaller of A4 and Letter each way.
    const [w, h] = { a4: [595, 842], a5: [420, 595], letter: [612, 792], legal: [612, 1008] }[v.pageSize] ?? [595, 792];
    if (m[1] + m[3] > w / 2 + 1e-9) errors.margins = "The left and right margins may take at most half the paper width.";
    else if (m[0] + m[2] > h / 2 + 1e-9) errors.margins = "The top and bottom margins may take at most half the paper height.";
  }
  const header = textError(v.header);
  if (header) errors.header = header;
  else if (v.header.replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/g, "") !== "" && m && m[0] < MIN_TEXT_MARGIN - 1e-6) errors.header = "A header needs a top margin of at least 10 mm.";
  const footer = textError(v.footer);
  if (footer) errors.footer = footer;
  else if (v.footer.replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/g, "") !== "" && m && m[2] < MIN_TEXT_MARGIN - 1e-6) errors.footer = "A footer needs a bottom margin of at least 10 mm.";
  return errors;
}

/** A text field of the page setup, built as the output file field is (same label, same input), with its help and its error line under it. */
function textField(id: number, field: string, label: string, placeholder: string, help: string) {
  const input = el("input", "zen-buildsite-out");
  input.type = "text";
  input.id = `zen-buildsite-${field}-${id}`;
  input.dataset.field = field; // the id of the option in apps/zenmark/export-options.json
  input.autocomplete = "off";
  input.spellcheck = false;
  input.placeholder = placeholder;
  const l = el("label", "zen-buildsite-label", label);
  l.htmlFor = input.id;
  const note = el("p", "zen-buildsite-note", help);
  note.id = `${input.id}-help`;
  const error = el("p", "zen-buildsite-error");
  error.id = `${input.id}-error`;
  error.setAttribute("role", "alert");
  error.hidden = true;
  input.setAttribute("aria-describedby", `${note.id} ${error.id}`);
  return { label: l, input, note, error };
}

/** The services behind the form (apps/zenmark exportpdf.go); `on` is the event side of the api. */
export interface PdfApi {
  /** The assembly of the build; without the editor feature there is no Save as folder defaults. Absent: everything. */
  build?: BuildInfo;
  pdfDefaults(): Promise<PdfOptions>;
  /** Without confirm: the preview text, nothing written. With it: writes export.pdf in .zenmd.yml and returns the same text. */
  savePdfDefaults(o: PdfOptions, confirm: boolean): Promise<string>;
  /** The native save panel; "" when cancelled. */
  pickPdfFile(): Promise<string>;
  /** Returns once the export has begun; pdf:export says how it ended. */
  runPdfExport(o: PdfRun): Promise<void>;
  previewPdf(o: PdfRun): Promise<void>;
  revealExport(): Promise<void>;
  openExport(): Promise<void>;
  on(event: "pdf:export", fn: (r: PdfExported) => void): () => void;
}

/** The PDF written last is recorded here (the windows share one origin); the form shows it. */
export const LAST_PDF_KEY = "zen.lastPdfExport";
export function lastPdfExport(): { path: string; at: number } | undefined {
  try {
    const v = JSON.parse(localStorage.getItem(LAST_PDF_KEY) ?? "null");
    if (v && typeof v.path === "string" && typeof v.at === "number") return v;
  } catch { /* no storage */ }
  return undefined;
}
function rememberPdf(path: string): void {
  try { localStorage.setItem(LAST_PDF_KEY, JSON.stringify({ path, at: Date.now() })); } catch { /* no storage: the form just shows no last file */ }
}

export type PdfFormOptions = {
  api: PdfApi;
  doc: Document;
  /** The open folder's path, "" for none. */
  root(): string;
  /** The page the main window shows, "" for none: This section needs one. */
  currentPage(): string;
  /** Paths with unsaved changes in editor windows ("zen:config/workspace" is .zenmd.yml). */
  unsaved?(): string[];
};
export type PdfForm = {
  el: HTMLFormElement;
  /** Reads the folder's PDF defaults into the form; an export that runs, or a result on show, stays unless force is set. */
  refresh(force?: boolean): Promise<void>;
  focus(): void;
  /** An export is running. */
  busy(): boolean;
  destroy(): void;
};

export function createPdfForm(opts: PdfFormOptions): PdfForm {
  const { api, doc } = opts;
  const id = nextId();
  const preview = button("Preview…", () => void showPreview());
  const shell = createShell({
    progressLabel: "Exporting the PDF", progressText: "Exporting…", primary: "Export PDF", secondary: [preview],
    canSave: hasFeature(api, "editor"), onSave: () => void saveDefaults(), onCancel: () => stop(),
  });
  const { form, options, last, progress, progressText, cancel, result, error, status, primary: exportBtn, saveLink } = shell;

  // ---- the options: where, then the choices
  const field = pathField(id, "Output file", "exports/pdf", () => void pick());
  const { input: out, choose } = field;
  const pages = radioGroup(id, "pages", "Pages", [{ value: "all", label: "All" }, { value: "section", label: "This section" }]);
  const [allPages, section] = pages.radios;
  const drafts = check("drafts", "Include drafts");
  const cover = check("cover", "Cover and contents");
  const open = check("open", "Open when done");
  const size = radioGroup(id, "pagesize", "Page size", PAPERS.map(([value, label]) => ({ value, label })));
  const margins = textField(id, "margins", "Margins", DEFAULT_SETUP.margins, "One to four lengths as in CSS, in mm, cm, in or pt: 20mm, or 25mm 20mm for top-bottom and left-right.");
  const placeholders = PLACEHOLDERS.map((p) => `{${p}}`).join(" ");
  const header = textField(id, "header", "Header", "", `Above every page but the cover. ${placeholders}. Needs a top margin of 10 mm.`);
  const footer = textField(id, "footer", "Footer", "", `Below every page but the cover. ${placeholders}. Needs a bottom margin of 10 mm.`);
  const texts = [margins, header, footer];
  options.append(field.label, field.row, pages.label, pages.group, drafts.l, cover.l, size.label, size.group);
  for (const t of texts) options.append(t.label, t.input, t.note, t.error);
  options.append(open.l);

  const inputs = [out, allPages, section, drafts.i, cover.i, ...size.radios, ...texts.map((t) => t.input), open.i];
  let state: "form" | "exporting" | "result" = "form";
  let destroyed = false;
  let filledFor: string | null = null;
  let ready: Promise<void> = Promise.resolve();
  const rootNow = () => opts.root();

  function lock(on: boolean): void {
    for (const i of inputs) i.disabled = on;
    choose.disabled = saveLink.disabled = preview.disabled = on;
    if (!on) updateSection();
  }
  /** This section is the page that is open and the pages under it: without a page there is none. */
  function updateSection(): void {
    const has = opts.currentPage() !== "";
    section.disabled = !has;
    if (!has && section.checked) allPages.checked = true;
  }
  function setup(): PdfSetup {
    return { pageSize: size.radios.find((r) => r.checked)?.value ?? DEFAULT_SETUP.pageSize, margins: margins.input.value.trim(), header: header.input.value, footer: footer.input.value };
  }
  function read(): PdfRun {
    return { out: out.value.trim().replace(/^\.\//, ""), drafts: drafts.i.checked, cover: cover.i.checked, open: open.i.checked, section: section.checked, ...setup() };
  }
  function fill(o: PdfOptions): void {
    out.value = shownOut(rootNow(), o.out);
    drafts.i.checked = o.drafts;
    cover.i.checked = o.cover;
    open.i.checked = o.open;
    allPages.checked = true;
    section.checked = false;
    const v = { ...DEFAULT_SETUP, ...Object.fromEntries(Object.entries({ pageSize: o.pageSize, margins: o.margins, header: o.header, footer: o.footer }).filter(([, x]) => x !== undefined)) } as PdfSetup;
    for (const r of size.radios) r.checked = r.value === v.pageSize;
    margins.input.value = v.margins;
    header.input.value = v.header;
    footer.input.value = v.footer;
    validate();
  }

  /** A page setup that is wrong shows its error under the field and keeps Export disabled. */
  let invalid = false;
  function validate(): void {
    const errors = checkPageSetup(setup());
    for (const [name, t] of [["margins", margins], ["header", header], ["footer", footer]] as const) {
      const text = errors[name] ?? "";
      t.error.textContent = text;
      t.error.hidden = text === "";
      if (text) t.input.setAttribute("aria-invalid", "true"); else t.input.removeAttribute("aria-invalid");
    }
    invalid = Object.keys(errors).length > 0;
    if (state === "form" && rootNow() !== "") exportBtn.disabled = invalid;
  }
  for (const t of texts) t.input.addEventListener("input", validate);
  for (const r of size.radios) r.addEventListener("change", validate);

  function reset(): void {
    state = "form";
    result.hidden = true;
    result.replaceChildren();
    progress.hidden = true;
    shell.showForm(true);
    lock(false);
    exportBtn.disabled = invalid;
    error.textContent = status.textContent = "";
    shell.clearPreview();
  }

  function showLast(root: string): void {
    last.replaceChildren();
    const l = lastPdfExport();
    if (state !== "form" || root === "" || !l) return;
    last.append(`Last PDF: ${l.path.split(/[\\/]/).pop()}, ${new Date(l.at).toLocaleTimeString()}. `);
    last.append(actionButton(shell, "Show in Finder", () => api.revealExport(), "zen-buildsite-link"));
  }

  async function refresh(force = false): Promise<void> {
    const root = rootNow();
    shell.none.hidden = root !== "";
    shell.showForm(!(root === "" || state === "result"));
    updateSection();
    if (root === "") {
      exportBtn.disabled = true;
      preview.disabled = true;
      filledFor = null;
      last.replaceChildren();
      return;
    }
    showLast(root);
    if (state === "exporting") return;
    if (state === "result" && root === filledFor && !force) return;
    if (state === "result") reset();
    shell.showForm(true);
    preview.disabled = false;
    exportBtn.disabled = invalid;
    if (root === filledFor && !force) return;
    filledFor = root;
    fill({ out: `${root}/exports/pdf`, drafts: false, cover: true, open: true, ...DEFAULT_SETUP });
    ready = api.pdfDefaults().then(fill, (err) => { if (!destroyed) error.textContent = message(err); });
    await ready;
  }

  async function pick(): Promise<void> {
    try {
      const file = await api.pickPdfFile();
      if (file && !destroyed) out.value = shownOut(rootNow(), file);
    } catch (err) {
      error.textContent = message(err);
    }
  }

  async function showPreview(): Promise<void> {
    error.textContent = status.textContent = "";
    try {
      await api.previewPdf(read());
    } catch (err) {
      error.textContent = message(err);
    }
  }

  async function saveDefaults(): Promise<void> {
    const { section: _section, ...o } = read();
    void _section;
    await saveDefaultsFlow(shell, (confirm) => api.savePdfDefaults(o, confirm), opts.unsaved?.() ?? []);
  }

  // ---- exporting: the app does the work in a window of its own and says how it went
  const offExport = api.on("pdf:export", (r) => {
    if (state !== "exporting") return;
    if (r.error || !r.path) {
      back(r.error || "The PDF was not written.");
      return;
    }
    rememberPdf(r.path);
    showResult(r.path);
  });

  function back(text: string): void {
    state = "form";
    lock(false);
    exportBtn.disabled = invalid;
    progress.hidden = true;
    error.textContent = text;
    exportBtn.focus();
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    if (state !== "form" || rootNow() === "" || invalid) return;
    error.textContent = status.textContent = "";
    shell.clearPreview();
    await ready;
    if (destroyed) return;
    state = "exporting";
    lock(true);
    exportBtn.disabled = true;
    last.replaceChildren();
    progress.hidden = false;
    progressText.textContent = "Exporting…";
    setBar(shell, 0, 0);
    try {
      await api.runPdfExport(read());
    } catch (err) {
      if (!destroyed && state === "exporting") back(message(err));
    }
  });

  /** Cancel stops waiting; a file that is written later is not shown. */
  function stop(): void {
    if (state !== "exporting") return;
    back("");
  }

  function showResult(path: string): void {
    state = "result";
    progress.hidden = true;
    shell.showForm(false);
    const summary = el("p", "zen-buildsite-summary");
    summary.setAttribute("role", "status");
    summary.textContent = `Saved ${path.split(/[\\/]/).pop()}.`;
    const opener = actionButton(shell, "Open", () => api.openExport(), "primary");
    const reveal = actionButton(shell, "Show in Finder", () => api.revealExport());
    const again = button("Export Again", () => { reset(); exportBtn.focus(); });
    const actions = el("div", "zen-buildsite-actions");
    actions.append(opener, reveal, again);
    result.replaceChildren(summary, actions);
    result.hidden = false;
    if (form.contains(doc.activeElement) || doc.activeElement === doc.body) opener.focus();
  }

  // Esc cancels the wait; otherwise it is left to Settings (which leaves the page).
  form.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || state !== "exporting") return;
    e.preventDefault();
    e.stopPropagation();
    stop();
  });

  return {
    el: form,
    refresh,
    focus() {
      if (state === "exporting") cancel?.focus();
      else if (state === "result") result.querySelector<HTMLElement>(".primary")?.focus();
      else exportBtn.focus();
    },
    busy: () => state === "exporting",
    destroy() {
      destroyed = true;
      offExport();
      form.remove();
    },
  };
}
