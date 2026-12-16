// Filling in a template: the questions, the design and a preview that follows the typing. It makes a
// new site, or changes the answers of one.

import { $, $$, fill, h } from "../html.js";
import { icon } from "../icons.js";
import { t } from "../words.js";
import { call, keep, site as find } from "../api.js";
import { actions, busy, closeDialog, dialogs, field, forms, heading, inputs, message, openDialog, refuse, shell, toast } from "../ui.js";
import { leaving, route } from "../route.js";
import { canvas, example, examples, isExample, loadTemplates, repaint, scriptOf, styleOf, template } from "../templates.js";
import { questionsOf, render } from "../render.js";
import { drop, save, saved } from "../db.js";
import { newName, shrink } from "../photo.js";
import { detailsDialog, detailsProblem, deviceSizes, readDetails } from "./editor.js";
import { attempt, filesLive } from "./site.js";

// What is being filled in: the template, the answers, the design, the photos by name, and the site
// if it exists already. A new one is also kept in this browser, under "key".
let open = null;
let wide = false;
let tab = "edit";
let later;

const now = () => ({ template: open.template, answers: open.answers, style: open.style, pictures: open.pictures });
const question = (key) => questionsOf(open.template).find((q) => q.key === key);

/* the questions */

const picture = (path, name) => h`<img data-picture="${path}" alt="" class="${name}">`;
const tag = (path) => isExample(path) && h`<span class="chip example">${t("fill.example")}</span>`;

function rows(q) {
  const list = open.answers[q.key];
  const what = q.item.toLowerCase();
  const at = (i) => h`data-key="${q.key}" data-at="${i}"`;
  const tool = (action, name, i, label, off) => h`<button type="button" class="ib" data-do="${action}" ${at(i)} aria-label="${t(label, { what, n: i + 1 })}" ${off && "disabled"}>${icon(name)}</button>`;
  const one = (row, i) => {
    const tools = h`<span class="tools">${list.length > 1 && h`${tool("rowUp", "up", i, "fill.up", i === 0)}${tool("rowDown", "fold", i, "fill.down", i === list.length - 1)}`}${tool("rowDrop", "close", i, "fill.remove")}</span>`;
    const cells = q.cols.filter((c) => c.type !== "photo").map((c) => {
      const common = h`data-in="cell" ${at(i)} data-part="${c.key}" ${c.max && h`maxlength="${c.max}"`} placeholder="${c.label}" aria-label="${q.item} ${i + 1}: ${c.label}"`;
      return c.type === "list" || c.type === "long" ? h`<textarea class="in" ${common}>${`\n${row[c.key] || ""}`}</textarea>`
        : h`<input class="in" ${/url|email/.test(c.type) && h`autocapitalize="none" spellcheck="false" inputmode="${c.type}"`} ${common} value="${row[c.key] || ""}">`;
    });
    return q.photos ? h`<div class="one2 pic"><div class="holds">${picture(row.src)}${tag(row.src)}</div><div class="cells">${cells}${tools}</div></div>`
      : h`<div class="one2"><div class="rh">${q.item} ${i + 1}${tools}</div><div class="cells">${cells}</div></div>`;
  };
  const add = q.photos ? h`<label class="btn soft filebtn">${t("fill.addMany", { what })}<input type="file" multiple accept="image/*" data-in="rowPhotos" data-key="${q.key}" aria-label="${t("fill.addMany", { what })}"></label>`
    : h`<button type="button" class="btn soft" data-do="rowAdd" data-key="${q.key}">${t("fill.addOne", { what })}</button>`;
  return h`<div class="rows2" id="q-${q.key}" tabindex="-1">${list.map(one)}${list.length < q.max && add}</div>`;
}

const shapes = { date: "date", time: "time", phone: "tel", email: "email", url: "url" };
function asked(q) {
  const id = `q-${q.key}`;
  const value = open.answers[q.key];
  const hidden = q.if && !open.answers[q.if] && "hidden";
  if (q.type === "rows") return rows(q);
  if (q.type === "choice") {
    return h`<div class="f" ${hidden}><p class="lab" id="${id}">${q.label}</p><div class="seg" role="group" aria-labelledby="${id}">${q.options.map(([option, name]) =>
      h`<button type="button" data-do="pickAnswer" data-key="${q.key}" data-value="${option}" aria-pressed="${String(value === option)}">${name}</button>`)}</div></div>`;
  }
  if (q.type === "photo") {
    return h`<div class="f" ${hidden}><p class="lab">${q.label}</p><div class="row">${value && h`<div class="holds">${picture(value, "ph0")}${tag(value)}</div>`}
<label class="btn soft filebtn">${t(value ? "fill.change" : "fill.choose")}<input type="file" accept="image/*" data-in="onePhoto" data-key="${q.key}" aria-label="${q.label}: ${t("fill.choose")}"></label>
${value && h`<button type="button" class="btn bare" data-do="dropPhoto" data-key="${q.key}">${t("fill.removePhoto")}</button>`}</div></div>`;
  }
  const more = h`data-in="answer" data-key="${q.key}" ${/url|email/.test(q.type) && h`autocapitalize="none" spellcheck="false" inputmode="${q.type}"`}`;
  return h`<div class="cell ${q.half && "half"}" ${hidden}>${field(id, q.label, { value, optional: !q.required, long: q.type === "long" || q.type === "list", type: shapes[q.type] === "url" ? "text" : shapes[q.type], max: q.max, more })}</div>`;
}

const answered = (q) => Array.isArray(open.answers[q.key]) ? open.answers[q.key].length : open.answers[q.key];
function questions(first) {
  const unfolded = new Set($$("#questions details[open]").map((d) => d.dataset.group));
  return open.template.groups.map((group, i) => h`<details class="panel grp" data-group="${i}" ${(first ? group.open : unfolded.has(String(i))) && "open"}><summary><span>${group.name}</span><em>${!group.questions.some(answered) && t("fill.add")}</em></summary><div class="grid">${group.questions.map(asked)}</div></details>`);
}

// Pictures come from this browser's memory, so they are put in after the page is drawn.
async function showPictures() {
  for (const image of $$("[data-picture]")) {
    const path = image.dataset.picture;
    delete image.dataset.picture;
    const blob = isExample(path) ? await example(path) : open?.pictures.get(path);
    if (blob) image.src = addressOf(path, blob);
  }
}
const addresses = new Map();
const addressOf = (path, blob) => {
  if (!addresses.has(path)) addresses.set(path, URL.createObjectURL(blob));
  return addresses.get(path);
};

function again(focus) {
  fill($("#questions"), questions(false));
  showPictures();
  changed();
  if (focus) $(focus)?.focus();
}

/* the page */

const tabs = () => h`<div class="only-s seg" role="tablist" aria-label="${t("edit.view")}">${[["edit", "edit.edit", "edit"], ["view", "edit.preview", "show"]].map(([value, name, picture]) =>
  h`<button type="button" role="tab" data-do="fillTab" data-value="${value}" aria-selected="${String(tab === value)}">${icon(picture)}${t(name)}</button>`)}</div>`;
const view = () => h`<div class="row between"><h2 class="small">${t("edit.preview")}</h2>${deviceSizes("fillWide", wide)}</div>
<div class="device ${wide ? "pc" : "ph"}">${canvas(now, { width: wide ? 1280 : 390, live: true })}</div>`;
const designs = () => open.template.styles.length > 1 && h`<fieldset><legend class="sr">${t("fill.design")}</legend><div class="styles">${open.template.styles.map(([value, name]) =>
  h`<label><input class="sr" type="radio" name="design" value="${value}" ${value === open.style && "checked"} data-in="design"><span class="mini" aria-hidden="true" inert>${canvas(() => ({ ...now(), style: value }), { width: 390 })}</span><b>${name}</b></label>`)}</div></fieldset>`;

const status = () => (open.site ? "" : h`<span>${t(open.kept ? "fill.kept" : "fill.step")}</span>${open.kept && h`<button type="button" class="btn bare sm" data-do="startOver">${t("fill.startOver")}</button>`}`);

function page() {
  const { site } = open;
  leaving.guard(() => Boolean(open?.changed && open.site), end);
  setTimeout(showPictures);
  return shell(h`<form class="compose" data-tab="${tab}" data-form="fill" novalidate>${tabs()}
<div class="edit stack l"><div class="stack t">${heading(site ? t("fill.edit") : open.template.name)}<div class="dim kept" id="kept" role="status">${status()}</div></div>${designs()}
<div class="stack m" id="questions">${questions(true)}</div></div>
<div class="view" id="view">${view()}</div>
<div class="foot"><p class="why" id="edit-problem" role="status"></p><a class="btn bare" href="${site ? `/sites/${site.id}` : "/templates"}">${t("app.cancel")}</a><button class="btn">${t(site ? "edit.publish" : "edit.next")}</button></div></form>`,
  { back: site ? [`/sites/${site.id}`, site.name] : ["/templates", t("templates.title")] });
}

// fillPage starts a new site from a template, or goes on with what was typed before.
export async function fillPage(id) {
  await loadTemplates();
  const one = template(id);
  if (!one) return undefined;
  const key = `new ${id}`;
  if (open?.key !== key) {
    end();
    const before = await saved(key);
    tab = "edit";
    open = { key, template: one, answers: examples(one), style: one.styles[0][0], pictures: new Map(), kept: false };
    if (before) {
      const known = questionsOf(one).map((q) => q.key);
      for (const [name, value] of Object.entries(before.answers)) if (known.includes(name)) open.answers[name] = value;
      if (one.styles.some(([style]) => style === before.style)) open.style = before.style;
      open.pictures = new Map(before.pictures);
      open.kept = true;
    }
  }
  return page();
}

// answersPage changes the answers of a site. It uses the site's own copy of the template.
export async function answersPage(id) {
  const site = find(id);
  if (!site?.template) return undefined;
  if (open?.site?.id === id && open.changed) return page(); // after a new login
  end();
  await loadTemplates();
  const { template: one, answers, style } = await call("GET", `sites/${id}/made`);
  tab = "edit";
  open = { site, version: site.version, template: one, answers, style, pictures: new Map() };
  await Promise.all(photosIn(one, answers).map(async (path) => {
    const response = await fetch(`/api/sites/${id}/files/${path}`);
    if (response.ok) open.pictures.set(path, new Blob([await response.blob()], { type: /png$/.test(path) ? "image/png" : "image/jpeg" }));
  }));
  return page();
}

// end forgets what is on the screen. What was typed for a new site stays in this browser.
function end() {
  if (!open) return;
  clearTimeout(later);
  if (open.key && open.changed && !open.published) keepDraft();
  for (const address of addresses.values()) URL.revokeObjectURL(address);
  addresses.clear();
  open = null;
}

const photosIn = (one, answers) => questionsOf(one).flatMap((q) => (q.type === "photo" ? [answers[q.key]]
  : q.type === "rows" ? (answers[q.key] || []).flatMap((row) => q.cols.filter((c) => c.type === "photo").map((c) => row[c.key])) : []))
  .filter((path) => path && !isExample(path));

/* keeping what was typed */

function keepDraft() {
  const { key, answers, style, pictures, template: one } = open;
  const used = new Set(photosIn(one, answers));
  return save(key, { answers: structuredClone(answers), style, pictures: [...pictures].filter(([path]) => used.has(path)) });
}

function changed() {
  open.changed = true;
  say("");
  repaint($(".compose"));
  clearTimeout(later);
  later = setTimeout(async () => {
    if (!open?.key) return;
    await keepDraft();
    if (!open || open.kept) return;
    open.kept = true;
    fill($("#kept"), status());
  }, 400);
}
const say = (text) => fill($("#edit-problem"), text && h`<span class="err">${icon("alert", true)}<span>${text}</span></span>`);

actions.startOver = () => {
  const before = { answers: open.answers, style: open.style, pictures: open.pictures };
  const mine = open;
  const fresh = (what, kept) => attempt((async () => {
    if (open !== mine) return;
    clearTimeout(later);
    Object.assign(open, what, { kept, changed: kept });
    await (kept ? keepDraft() : drop(open.key));
    await route.draw({ stay: true });
  })());
  fresh({ answers: examples(open.template), style: open.template.styles[0][0], pictures: new Map() }, false);
  toast(t("fill.fresh"), () => fresh(before, true));
};

/* what the owner does */

actions.fillTab = (button) => {
  tab = button.dataset.value;
  $(".compose").dataset.tab = tab;
  for (const other of $$("[data-do=fillTab]")) other.setAttribute("aria-selected", other === button);
};
actions.fillWide = (button) => {
  wide = Boolean(button.dataset.value);
  fill($("#view"), view());
  $(`[data-do=fillWide][data-value="${button.dataset.value}"]`).focus();
};
inputs.design = (input) => {
  open.style = input.value;
  changed();
};
inputs.answer = (input) => {
  open.answers[input.dataset.key] = input.value;
  if (input.getAttribute("aria-invalid") === "true") message(input.id, "");
  changed();
};
inputs.cell = (input) => {
  open.answers[input.dataset.key][Number(input.dataset.at)][input.dataset.part] = input.value;
  changed();
};
actions.pickAnswer = (button) => {
  const { key, value } = button.dataset;
  open.answers[key] = value;
  again(`[data-do=pickAnswer][data-key="${key}"][data-value="${value}"]`);
};

const cell = (key, at) => `[data-in=cell][data-key="${key}"][data-at="${at}"]`;
actions.rowAdd = (button) => {
  const { key } = button.dataset;
  open.answers[key].push({});
  again(cell(key, open.answers[key].length - 1));
};
actions.rowDrop = (button) => {
  const { key } = button.dataset;
  const at = Number(button.dataset.at);
  const mine = open;
  const [row] = open.answers[key].splice(at, 1);
  again(`#q-${key}`);
  toast(t("fill.removed"), () => {
    if (open !== mine) return;
    open.answers[key].splice(at, 0, row);
    again(`[data-do=rowDrop][data-key="${key}"][data-at="${at}"]`);
  });
};
const swap = (button, by) => {
  const { key } = button.dataset;
  const list = open.answers[key];
  const at = Number(button.dataset.at);
  [list[at], list[at + by]] = [list[at + by], list[at]];
  const same = `[data-do=${button.dataset.do}][data-key="${key}"][data-at="${at + by}"]`;
  again(same);
  if ($(same)?.disabled) $(`[data-do=rowDrop][data-key="${key}"][data-at="${at + by}"]`).focus();
};
actions.rowUp = (button) => swap(button, -1);
actions.rowDown = (button) => swap(button, 1);

// add makes photos smaller and gives them names. It says which files are no pictures.
async function add(files) {
  const mine = open;
  const names = [];
  let bad = 0;
  for (const file of files) {
    try {
      const { blob, ending } = await shrink(file);
      const name = newName(ending);
      mine.pictures.set(name, blob);
      names.push(name);
    } catch {
      bad++;
    }
  }
  if (bad) toast(t("fill.badPhoto", { n: bad }));
  return open === mine ? names : [];
}
inputs.rowPhotos = async (input, files) => {
  const { key } = input.dataset;
  const { max, cols } = question(key);
  const part = cols.find((c) => c.type === "photo").key;
  const label = input.closest("label");
  label.classList.add("wait");
  const list = open.answers[key].filter((row) => !isExample(row[part])); // the examples have done their work
  const room = max - list.length;
  const names = await add(files.slice(0, room));
  if (!names.length) return label.classList.remove("wait");
  if (files.length > room) toast(t("fill.tooMany", { n: max }));
  open.answers[key] = [...list, ...names.map((name) => ({ [part]: name }))];
  return again(cell(key, list.length));
};
inputs.onePhoto = async (input, [file]) => {
  if (!file) return;
  const [name] = await add([file]);
  if (!name) return;
  open.answers[input.dataset.key] = name;
  again(`[data-in=onePhoto][data-key="${input.dataset.key}"]`);
};
actions.dropPhoto = (button) => {
  open.answers[button.dataset.key] = "";
  again(`[data-in=onePhoto][data-key="${button.dataset.key}"]`);
};

/* publishing */

// own returns the answers without the example pictures, which are never published.
function own() {
  const answers = structuredClone(open.answers);
  for (const q of questionsOf(open.template)) {
    if (q.type === "photo" && isExample(answers[q.key])) answers[q.key] = "";
    if (q.type === "rows") {
      const photos = q.cols.filter((c) => c.type === "photo");
      answers[q.key] = (answers[q.key] || []).filter((row) => !photos.some((c) => isExample(row[c.key])));
    }
  }
  return answers;
}

// missing points out the first question that needs an answer.
function missing(answers) {
  const q = questionsOf(open.template).find((one) => one.required && !(one.if && !answers[one.if])
    && (one.type === "rows" ? !answers[one.key].length : !String(answers[one.key] ?? "").trim()));
  if (!q) return false;
  actions.fillTab($("[data-do=fillTab][data-value=edit]"));
  const place = $(`#q-${q.key}`);
  place.closest("details").open = true;
  if (q.type === "rows") {
    say(t("fill.needOne", { what: q.item.toLowerCase() }));
    place.scrollIntoView({ block: "center" });
    place.focus({ preventScroll: true });
  } else {
    refuse(place.id, t("fill.needed"));
  }
  return true;
}

// files are what the site consists of.
async function files(answers) {
  const { template: one, style, pictures } = open;
  const css = styleOf(one);
  const js = scriptOf(one);
  const page = render(one.page, one, answers, style);
  const all = [["index.html", page], ["style.css", css]];
  if (js && page.includes("page.js")) all.push(["page.js", js]);
  for (const [name, text] of Object.entries(one.extra || {})) if (page.includes(name)) all.push([name, render(text, one, answers, style)]);
  if (css.includes("font.woff2")) all.push(["font.woff2", await (await fetch("/_static-share/font.woff2")).blob()]);
  for (const path of photosIn(one, answers)) if (pictures.has(path)) all.push([path, pictures.get(path)]);
  return all;
}

async function publish(details = {}) {
  const answers = own();
  const { site, template: one, style } = open;
  const { id } = await call("POST", "drafts", site ? { site: site.id, empty: true } : {});
  try {
    for (const [name, body] of await files(answers)) await call("PUT", `drafts/${id}/files/${name}`, body instanceof Blob ? body : new Blob([body]));
    await call("PUT", `drafts/${id}/made`, { template: one, answers, style });
    const answer = await call("POST", `drafts/${id}/publish`, { ...details, anyway: true, replace: true });
    keep(answer.site);
    return answer.site;
  } catch (problem) {
    call("DELETE", `drafts/${id}`).catch(() => {});
    throw problem;
  }
}

async function done() {
  clearTimeout(later);
  open.published = true;
  open.changed = false;
  if (open.key) await drop(open.key);
}

forms.fill = (form, button) => {
  if (missing(own())) return undefined;
  if (!open.site) return openDialog("made");
  return busy(button, async () => {
    const site = await publish();
    await done();
    await route.go(`/sites/${site.id}`, { replace: true });
    filesLive(site);
  }, (problem) => say(problem.message));
};

dialogs.made = () => detailsDialog(String(open.answers.title || open.answers.name || open.template.name).trim().slice(0, 100), "publishMade");
actions.publishMade = (button) => {
  const details = readDetails();
  if (!details) return undefined;
  return busy(button, async () => {
    const site = await publish(details);
    await done();
    closeDialog(null);
    await route.go(`/sites/${site.id}/live`, { replace: true });
  }, detailsProblem);
};
