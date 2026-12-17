// Filling in a template: the questions, the design and a preview that follows the typing. It makes a
// new site, or changes the answers of one.

import { $, $$, fill, h } from "../html.js";
import { icon } from "../icons.js";
import { t } from "../words.js";
import { call, file as fetchFile, keep, part, Problem, site as find } from "../api.js";
import { actions, busy, closeDialog, dialogs, field, forms, heading, hold, inputs, message, openDialog, refuse, shell, toast } from "../ui.js";
import { leaving, route } from "../route.js";
import { canvas, example, examples, fromApp, isExample, loadTemplates, publishedName, repaint, scriptOf, styleOf, template, typeOf } from "../templates.js";
import { questionsOf, render, rowsOf } from "../render.js";
import { drop, save, saved } from "../db.js";
import { newName, shrink } from "../photo.js";
import { detailsDialog, detailsProblem, deviceSizes, readDetails } from "./editor.js";
import { attempt, filesLive } from "./site.js";

// What is being filled in: the template, the answers, the design, the photos by name, and the site
// if it exists already. A new one is also kept in this browser, under "key": fresh is true while the
// last change is not stored yet, and unsafe when this browser does not store anything.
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
  const photo = q.cols.find((c) => c.type === "photo")?.key;
  const at = (i) => h`data-key="${q.key}" data-at="${i}"`;
  const tool = (action, name, i, label, off) => h`<button type="button" class="ib" data-do="${action}" ${at(i)} aria-label="${t(label, { what, n: i + 1 })}" ${off && "disabled"}>${icon(name)}</button>`;
  const one = (row, i) => {
    const tools = h`<span class="tools">${list.length > 1 && h`${tool("rowUp", "up", i, "fill.up", i === 0)}${tool("rowDown", "fold", i, "fill.down", i === list.length - 1)}`}${tool("rowDrop", "close", i, "fill.remove")}</span>`;
    const cells = q.cols.filter((c) => c.type !== "photo").map((c) => {
      const common = h`data-in="cell" ${at(i)} data-part="${c.key}" ${c.max && h`maxlength="${c.max}"`} placeholder="${c.label}" aria-label="${q.item} ${i + 1}: ${c.label}"`;
      return c.type === "list" || c.type === "long" ? h`<textarea class="in" ${common}>${`\n${row[c.key] || ""}`}</textarea>`
        : h`<input class="in" ${/url|email/.test(c.type) && h`autocapitalize="none" spellcheck="false" inputmode="${c.type}"`} ${common} value="${row[c.key] || ""}">`;
    });
    return q.photos ? h`<div class="one2 pic"><div class="holds">${picture(row[photo])}${tag(row[photo])}</div><div class="cells">${cells}${tools}</div></div>`
      : h`<div class="one2"><div class="rh">${q.item} ${i + 1}${tools}</div><div class="cells">${cells}</div></div>`;
  };
  const add = q.photos ? h`<label class="btn soft filebtn">${t("fill.addMany", { what })}<input type="file" multiple accept="image/*" data-in="rowPhotos" data-key="${q.key}" aria-label="${t("fill.addMany", { what })}"></label>`
    : h`<button type="button" class="btn soft" data-do="rowAdd" data-key="${q.key}">${t("fill.addOne", { what })}</button>`;
  return h`<div class="rows2" id="q-${q.key}" tabindex="-1">${list.map(one)}${list.filter((row) => !isExample(row[photo])).length < q.max && add}</div>`;
}

const shapes = { date: "date", time: "time", phone: "tel", email: "email", url: "url" };
function asked(q) {
  const id = `q-${q.key}`;
  const value = open.answers[q.key];
  const hidden = q.if && !open.answers[q.if] && "hidden";
  if (q.type === "rows") return rows(q);
  if (q.type === "choice") {
    return h`<div class="f" ${hidden}><p class="lab" id="${id}-l">${q.label}</p><div class="seg" role="group" id="${id}" tabindex="-1" aria-labelledby="${id}-l" aria-describedby="${id}-m">${q.options.map(([option, name]) =>
      h`<button type="button" data-do="pickAnswer" data-key="${q.key}" data-value="${option}" aria-pressed="${String(value === option)}">${name}</button>`)}</div><div id="${id}-m" aria-live="polite"></div></div>`;
  }
  if (q.type === "photo") {
    return h`<div class="f" ${hidden}><p class="lab">${q.label}</p><div class="row">${value && h`<div class="holds">${picture(value, "ph0")}${tag(value)}</div>`}
<label class="btn soft filebtn">${t(value ? "fill.change" : "fill.choose")}<input type="file" accept="image/*" id="${id}" aria-describedby="${id}-m" data-in="onePhoto" data-key="${q.key}" aria-label="${q.label}: ${t("fill.choose")}"></label>
${value && h`<button type="button" class="btn bare" data-do="dropPhoto" data-key="${q.key}">${t("fill.removePhoto")}</button>`}</div><div id="${id}-m" aria-live="polite"></div></div>`;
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
    const blob = fromApp(path) ? await example(path) : open?.pictures.get(path);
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

const status = () => (open.site ? "" : h`<span>${t(open.unsafe ? "fill.notKept" : open.kept ? "fill.kept" : "fill.step")}</span>${open.kept && h`<button type="button" class="btn bare sm" data-do="startOver">${t("fill.startOver")}</button>`}`);

function page() {
  const { site } = open;
  leaving.guard(() => Boolean(open?.changed && (open.site || open.unsafe)), end);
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
      for (const q of questionsOf(one)) if (fits(q, before.answers[q.key])) open.answers[q.key] = before.answers[q.key];
      if (one.styles.some(([style]) => style === before.style)) open.style = before.style;
      open.pictures = new Map(before.pictures);
      open.kept = true;
    }
  }
  return page();
}

// fits tells whether an answer from before still belongs to a question. The template can have changed.
const fits = (q, value) => (q.type === "rows" ? Array.isArray(value) && value.every((row) => row && typeof row === "object" && Object.values(row).every((x) => typeof x === "string"))
  : typeof value === "string" && (q.type !== "choice" || q.options.some(([option]) => option === value)));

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
  const { pictures } = open;
  await Promise.all(photosIn(one, answers).map(async (path) => {
    try {
      pictures.set(path, await fetchFile(id, path, typeOf(path)));
    } catch (problem) {
      if (problem.status !== 404) throw problem; // without its photos the site must not be published again
    }
  }));
  return page();
}

// end forgets what is on the screen. What was typed for a new site stays in this browser.
function end() {
  if (!open) return;
  clearTimeout(later);
  if (open.key && open.changed && !open.published) keepDraft();
  forgetDraft();
  for (const address of addresses.values()) URL.revokeObjectURL(address);
  addresses.clear();
  openAnyway = replace = false;
  open = null;
}

// eachPhoto calls back with the place of each picture: the object that holds its name, and the key.
function eachPhoto(one, answers, then) {
  for (const q of questionsOf(one)) {
    if (q.type === "photo" && answers[q.key]) then(answers, q.key);
    if (q.type !== "rows") continue;
    for (const c of q.cols.filter((col) => col.type === "photo")) for (const row of answers[q.key] || []) if (row[c.key]) then(row, c.key);
  }
}
// photosIn lists the pictures that belong to this site, so not those that the app still has.
function photosIn(one, answers) {
  const all = new Set();
  eachPhoto(one, answers, (at, key) => { if (!fromApp(at[key])) all.add(at[key]); });
  return [...all];
}

/* keeping what was typed */

function keepDraft() {
  const { key, answers, style, pictures, template: one } = open;
  const used = new Set(photosIn(one, answers));
  open.fresh = false;
  return save(key, { answers: structuredClone(answers), style, pictures: [...pictures].filter(([path]) => used.has(path)) });
}

function changed() {
  open.changed = open.fresh = true;
  say("");
  openAnyway = replace = false;
  words();
  repaint($(".compose"));
  clearTimeout(later);
  later = setTimeout(async () => {
    if (!open?.key) return;
    const mine = open;
    const safe = await keepDraft();
    if (open !== mine || open.kept && safe !== open.unsafe) return;
    Object.assign(open, { kept: safe, unsafe: !safe });
    fill($("#kept"), status());
  }, 400);
}
// Closing the page or going to another app stores what was typed last.
const storeNow = () => { if (open?.key && open.fresh && !open.published) keepDraft(); };
addEventListener("pagehide", storeNow);
addEventListener("beforeunload", storeNow);
document.addEventListener("visibilitychange", () => { if (document.hidden) storeNow(); });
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
  const photo = cols.find((c) => c.type === "photo").key;
  const own = () => open.answers[key].filter((row) => !isExample(row[photo])); // the examples have done their work
  const label = input.closest("label");
  label.classList.add("wait");
  const names = await add(files.slice(0, max - own().length));
  if (!names.length) return label.classList.remove("wait");
  const list = own(); // the owner may have changed it meanwhile
  const room = max - list.length;
  if (files.length > room) toast(t("fill.tooMany", { n: max }));
  open.answers[key] = [...list, ...names.slice(0, room).map((name) => ({ [photo]: name }))];
  return again(cell(key, list.length));
};
let latest = 0; // of two photos for one question, the one chosen last counts
inputs.onePhoto = async (input, [file]) => {
  if (!file) return;
  const mine = ++latest;
  const [name] = await add([file]);
  if (!name || mine !== latest) return;
  open.answers[input.dataset.key] = name;
  again(`[data-in=onePhoto][data-key="${input.dataset.key}"]`);
};
actions.dropPhoto = (button) => {
  open.answers[button.dataset.key] = "";
  again(`[data-in=onePhoto][data-key="${button.dataset.key}"]`);
};

/* publishing */

const noAnswer = () => new Problem(0, { error: t("error.noAnswer") });

// whole returns the answers and all their pictures. The site gets its own copy of the examples that
// the owner left in, so it looks like the preview.
async function whole() {
  const answers = structuredClone(open.answers);
  const pictures = new Map(open.pictures);
  const taken = new Set();
  eachPhoto(open.template, answers, (at, key) => {
    if (!fromApp(at[key])) return;
    taken.add(at[key]);
    at[key] = publishedName(at[key]);
  });
  for (const path of taken) {
    const blob = await example(path);
    if (!blob) throw noAnswer(); // never publish a page without its picture
    pictures.set(publishedName(path), blob);
  }
  return { answers, pictures };
}

// missing points out the first question that needs an answer.
function missing(answers) {
  const q = questionsOf(open.template).find((one) => one.required && !(one.if && !answers[one.if])
    && (one.type === "rows" ? !rowsOf(one, answers).length : !String(answers[one.key] ?? "").trim()));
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
async function files(answers, pictures) {
  const { template: one, style } = open;
  const css = styleOf(one);
  const js = scriptOf(one);
  const page = render(one.page, one, answers, style);
  const all = [["index.html", page], ["style.css", css]];
  if (js && page.includes("page.js")) all.push(["page.js", js]);
  for (const [name, text] of Object.entries(one.extra || {})) if (page.includes(name)) all.push([name, render(text, one, answers, style)]);
  if (css.includes("font.woff2")) all.push(["font.woff2", await fetch("/_static-share/font.woff2").then((r) => r.blob()).catch(() => { throw noAnswer(); })]);
  for (const path of photosIn(one, answers)) if (pictures.has(path)) all.push([path, pictures.get(path)]);
  return all;
}

// What has been sent but is not live: a draft on the server. It goes when the owner changes something.
let sent = "";
function forgetDraft() {
  if (sent) call("DELETE", `drafts/${sent}`).catch(() => {});
  sent = "";
}

// The owner has seen what is wrong and goes on anyway.
let openAnyway = false;
let replace = false;
const words = () => { const button = $(".foot .btn:not(.bare)"); if (button) button.textContent = t(open.site ? "edit.publish" : "edit.next"); };
function problemFound({ kind, link }) {
  const button = $(".foot .btn:not(.bare)");
  if (kind === "newer") {
    replace = true;
    say(t("edit.newer"));
    button.textContent = t("edit.replaceNewer");
    return;
  }
  openAnyway = true;
  say(t(kind === "missing" ? "fill.missing" : "edit.links", { link }));
  button.textContent = t(open.site ? "edit.anyway" : "edit.goOn");
}

// send makes the files and gives them to the server, where they wait.
async function send() {
  forgetDraft();
  const { answers, pictures } = await whole();
  const { site, template: one, style, version } = open;
  const { id } = await call("POST", "drafts", site ? { site: site.id, empty: true, version } : {});
  sent = id;
  for (const [name, body] of await files(answers, pictures)) await call("PUT", `drafts/${id}/files/${part(name)}`, body instanceof Blob ? body : new Blob([body]));
  await call("PUT", `drafts/${id}/made`, { template: one, answers, style });
}

// publish puts them live. It returns nothing when the owner has to decide first.
async function publish(details = {}) {
  const answer = await call("POST", `drafts/${sent}/publish`, { ...details, anyway: openAnyway, replace });
  if (answer.problem) {
    problemFound(answer.problem);
    return undefined;
  }
  sent = "";
  keep(answer.site);
  return answer.site;
}

async function done() {
  clearTimeout(later);
  open.published = true;
  open.changed = false;
  if (open.key) await drop(open.key);
}

forms.fill = (form, button) => {
  if (missing(open.answers)) return undefined;
  return busy(button, async () => {
    hold(true);
    await send();
    if (!open.site) { // a new site needs its name and link first; the check comes before those
      const { problem } = openAnyway ? {} : await call("POST", `drafts/${sent}/check`, {});
      hold(false);
      return problem ? problemFound(problem) : openDialog("made");
    }
    const site = await publish();
    if (!site) return hold(false);
    await done();
    await route.go(`/sites/${site.id}`, { replace: true });
    return filesLive(site);
  }, (problem) => {
    hold(false);
    say(problem.message);
  });
};

dialogs.made = () => detailsDialog(String(open.answers.title || open.answers.name || open.template.name).trim().slice(0, 100), "publishMade");
actions.publishMade = (button) => {
  const details = readDetails();
  if (!details) return undefined;
  openAnyway = true; // the check was before this dialog
  return busy(button, async () => {
    const site = await publish(details);
    await done();
    closeDialog(null);
    await route.go(`/sites/${site.id}/live`, { replace: true });
  }, detailsProblem);
};
