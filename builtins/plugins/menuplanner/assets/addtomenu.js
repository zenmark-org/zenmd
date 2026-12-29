// :::add-to-menu — the recipe page's button and its box, which put the page into a menu of the
// folder or into a new one. Go says nothing about the recipe: the action takes the page it runs
// for. Everything is set with textContent; nothing is parsed as HTML. planner.js, the plugin's
// one script, hands this block over.
const COURSES = ["Breakfast", "Starter", "Soup", "Main", "Side", "Dessert", "Drink", "Snack"];
const DAYS = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];
const MEALS = ["Breakfast", "Lunch", "Dinner"];
const NEW = ""; // the value of "New menu…"

let boxes = 0; // ids and radio groups of their own for each box

function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text) e.textContent = text;
  return e;
}

function button(text, kind, type = "button") {
  const b = el("button", `zen-btn${kind ? ` zen-btn-${kind}` : ""}`, text);
  b.type = type;
  return b;
}

function select(label, options, value) {
  const s = el("select", "zen-field");
  s.setAttribute("aria-label", label);
  for (const o of options) {
    const e = el("option", "", o);
    e.value = o;
    s.append(e);
  }
  if (value !== undefined) s.value = value;
  return s;
}

function field(text, control) {
  const label = el("label", "zm-add-field");
  label.append(el("span", "", text), control);
  return label;
}

function today() {
  const d = new Date();
  const two = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;
}

function mount(root, ctx) {
  const host = root.querySelector(".zm-add");
  if (!host || host.dataset.readonly === "true") return;
  const course = COURSES.includes(host.dataset.course) ? host.dataset.course : "Main";

  const opener = button("Add to menu");
  opener.setAttribute("aria-haspopup", "dialog");
  opener.setAttribute("aria-expanded", "false");
  host.append(opener);

  let box = null;
  const outside = (e) => {
    if (!host.contains(e.target)) close(false);
  };
  const close = (refocus = true) => {
    if (!box) return;
    box.remove();
    box = null;
    opener.setAttribute("aria-expanded", "false");
    document.removeEventListener("pointerdown", outside);
    if (refocus) opener.focus();
  };

  const open = async () => {
    const own = ++boxes;
    const form = el("form", "zen-block zm-add-box");
    box = form;
    form.setAttribute("role", "dialog");
    form.setAttribute("aria-label", "Add to menu");
    form.tabIndex = -1;
    const status = el("p", "zen-block-status zm-add-status", "Loading menus…");
    status.setAttribute("role", "status");
    const fields = el("div");
    fields.hidden = true;
    const note = el("p", "zm-add-error");
    note.setAttribute("role", "alert");
    note.hidden = true;
    const body = el("div", "zen-block-body");
    body.append(status, fields, note);
    const add = button("Add", "primary", "submit");
    add.disabled = true;
    const cancel = button("Cancel", "quiet");
    cancel.addEventListener("click", () => close());
    const bar = el("div", "zen-block-bar");
    bar.append(add, cancel);
    form.append(el("div", "zen-block-head", "Add to menu"), body, bar);
    form.addEventListener("submit", (e) => e.preventDefault());
    form.addEventListener("keydown", (e) => {
      if (e.key !== "Escape") return;
      e.preventDefault();
      e.stopPropagation();
      close();
    });
    host.append(form);
    opener.setAttribute("aria-expanded", "true");
    document.addEventListener("pointerdown", outside);
    form.focus();

    const problem = (text) => {
      note.textContent = text;
      note.hidden = !text;
    };
    let menus;
    try {
      const answer = await ctx.invoke({ op: "menus" });
      menus = Array.isArray(answer?.menus) ? answer.menus : [];
    } catch (err) {
      if (box !== form) return;
      // A website has no app behind it: nothing to offer.
      if (err.message === "runs in the zen app only") {
        close(false);
        opener.remove();
        return;
      }
      status.textContent = "";
      problem(`Could not load the menus: ${err.message}`);
      return;
    }
    if (box !== form) return;
    status.textContent = "";

    const menu = select("Menu", []);
    for (const m of menus) {
      const o = el("option", "", m.hasCourses ? m.title : `${m.title} — No Courses section`);
      o.value = m.path;
      o.disabled = !m.hasCourses;
      menu.append(o);
    }
    const fresh = el("option", "", "New menu…");
    fresh.value = NEW;
    menu.append(fresh);
    menu.value = menus.find((m) => m.hasCourses)?.path ?? NEW;

    const title = el("input", "zen-field");
    title.type = "text";
    title.setAttribute("aria-label", "Title");
    title.maxLength = 200;
    title.placeholder = `Menu for ${today()}`;
    const kinds = el("div", "zm-add-kinds");
    kinds.setAttribute("role", "radiogroup");
    kinds.setAttribute("aria-label", "Menu of");
    const [meals, weeks] = ["Meal", "Week"].map((text) => {
      const label = el("label", "zen-choice");
      const radio = el("input");
      radio.type = "radio";
      radio.name = `zm-add-kind-${own}`;
      radio.value = text.toLowerCase();
      label.append(radio, el("span", "", text));
      kinds.append(label);
      return radio;
    });
    meals.checked = true;
    const named = el("div");
    named.append(field("Title", title), kinds);
    const courses = select("Course", COURSES, course);
    const day = select("Day", DAYS, DAYS[0]);
    const meal = select("Meal", MEALS, course === "Breakfast" ? "Breakfast" : "Dinner");
    const single = field("Course", courses);
    const week = el("div");
    week.append(field("Day", day), field("Meal", meal));
    fields.append(field("Menu", menu), named, single, week);

    const isWeek = () => (menu.value === NEW ? weeks.checked : menus.find((m) => m.path === menu.value)?.week === true);
    const draw = () => {
      named.hidden = menu.value !== NEW;
      week.hidden = !isWeek();
      single.hidden = isWeek();
      problem("");
    };
    for (const c of [menu, meals, weeks]) c.addEventListener("change", draw);
    draw();
    fields.hidden = false;
    add.disabled = false;
    menu.focus();

    form.addEventListener("submit", async () => {
      if (add.disabled) return;
      add.disabled = true;
      problem("");
      const weekly = isWeek();
      const to = menu.value === NEW ? { new: { title: title.value, week: weekly } } : { menu: menu.value };
      try {
        const done = await ctx.invoke({ op: "add", ...to, course: weekly ? meal.value : courses.value, day: weekly ? day.value : "" });
        if (box !== form) return;
        const said = `${done.already ? "Already in" : "Added to"} ${done.title}`;
        const link = el("a", "", "Open");
        link.href = "#";
        link.dataset.zenLink = "internal";
        link.dataset.path = done.path;
        link.addEventListener("click", (e) => {
          e.preventDefault();
          e.stopPropagation(); // not the page's own link handling as well
          ctx.navigate(done.path);
        });
        status.textContent = said;
        status.append(" ", link);
        fields.hidden = true;
        add.hidden = true;
        cancel.textContent = "Close";
        link.focus();
      } catch (err) {
        if (box !== form) return;
        add.disabled = false;
        problem(`Could not add: ${err.message}`);
      }
    });
  };

  opener.addEventListener("click", () => (box ? close() : void open()));

  return () => {
    close(false);
    opener.remove();
  };
}

export default { mount };
