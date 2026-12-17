// Writing a template, or changing one: its name, its page, its style and its questions, with a preview
// that follows the typing.

import { $, $$, fill, h } from "../html.js";
import { icon } from "../icons.js";
import { t } from "../words.js";
import { call } from "../api.js";
import { codeBox, colour, point } from "../code.js";
import { mistakeIn, readQuestions } from "../mistakes.js";
import { render } from "../render.js";
import { actions, busy, field, forms, heading, hold, inputs, message, openDialog, refuse, shell, toast } from "../ui.js";
import { leaving, route } from "../route.js";
import { canvas, examples, loadTemplates, repaint, template } from "../templates.js";
import { deviceSizes } from "./editor.js";
import { attempt } from "./site.js";
import "./help.js";

const files = { page: "template", style: "css", questions: "json" }; // and the language of each

// What a new template starts with: a small page that works.
const beginning = {
  name: "", about: "", uses: [], js: "", extra: {}, styles: [["plain", "Plain"]],
  groups: [{ name: "The basics", open: true, questions: [
    { key: "title", label: "Title", type: "text", max: 60, required: true, sample: "Hello there" },
    { key: "text", label: "Text", type: "long", max: 2000, sample: "Change the page, its style or the questions.\n\nThis preview follows along." },
    { key: "photo", label: "Photo", type: "photo", sample: "samples/boat.svg" },
  ] }],
  page: `<!DOCTYPE html>
<html lang="en">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>{{title}}</title>
    <link rel="stylesheet" href="style.css">
  </head>
  <body class="{{style}}">
    <main>
      {{#photo}}<img src="{{photo}}" alt="">{{/photo}}
      <h1>{{title}}</h1>
      {{#text}}<p>{{text.lines}}</p>{{/text}}
    </main>
  </body>
</html>
`,
  css: `.plain { --bg: #f4f1fd; --ink: #2c2350; }
main { max-width: 640px; margin: auto; padding: 24px 20px 64px; display: grid; gap: 20px; }
img { width: 100%; border-radius: 28px; }
h1 { font-size: clamp(40px, 11vw, 68px); line-height: 1; font-weight: 800; letter-spacing: -.04em; }
p { font-size: 20px; }
`,
};

// What is open: the template it started from, its texts as they are now, and the last version of it
// that worked, which is what the preview shows.
let open = null;
let wide = false;
let tab = "edit";
let later;

const now = () => ({ template: open.works, answers: open.answers, style: open.design });

// check returns the first mistake. Without one, the preview gets the new version.
function check() {
  const { page, style, questions } = open.texts;
  const { value, mistake } = readQuestions(questions);
  const found = mistake || mistakeIn(page, questions, value);
  if (found) return found;
  const works = { ...open.from, page, css: style, styles: value.styles, groups: value.groups };
  try {
    const answers = examples(works);
    const design = works.styles.some(([name]) => name === open.design) ? open.design : works.styles[0][0];
    render(page, works, answers, design);
    Object.assign(open, { works, answers, design });
    return null;
  } catch (error) {
    console.warn(error);
    return { file: "questions", text: t("template.noFit") };
  }
}

// The questions as JSON. What is short stays on one line, so a template is easy to read.
function write(value, indent = "") {
  const flat = JSON.stringify(value, null, 1).replace(/\n\s*/g, " ").replace(/\[ /g, "[").replace(/ \]/g, "]");
  if (!value || typeof value !== "object" || JSON.stringify(value).length + indent.length < 100) return JSON.stringify(value) === JSON.stringify(JSON.parse(flat)) ? flat : JSON.stringify(value);
  const inner = `${indent}  `;
  const parts = Array.isArray(value) ? value.map((one) => inner + write(one, inner))
    : Object.entries(value).filter(([, one]) => one !== undefined).map(([key, one]) => `${inner}${JSON.stringify(key)}: ${write(one, inner)}`);
  const [start, end] = Array.isArray(value) ? "[]" : "{}";
  return `${start}\n${parts.join(",\n")}\n${indent}${end}`;
}
const questionsText = ({ styles, groups }) => `${write({ styles, groups })}\n`;
const textsOf = (one) => ({ page: one.page, style: one.css, questions: questionsText(one) });

/* the page */

const say = (found) => {
  fill($("#edit-problem"), found && h`<span class="err">${icon("alert", true)}<span>${found.text}</span></span>`);
  point(found?.file === open.file ? found.line || 0 : null);
};
const box = () => codeBox(open.texts[open.file], files[open.file], t(`template.${open.file}`));
const tabs = () => h`<div class="only-s seg" role="tablist" aria-label="${t("edit.view")}">${[["edit", "edit.edit", "edit"], ["view", "edit.preview", "show"]].map(([value, name, picture]) =>
  h`<button type="button" role="tab" data-do="templateTab" data-value="${value}" aria-selected="${String(tab === value)}">${icon(picture)}${t(name)}</button>`)}</div>`;
const designs = () => open.works.styles.length > 1 && h`<div class="seg" role="group" aria-label="${t("fill.design")}">${open.works.styles.map(([value, name]) =>
  h`<button type="button" data-do="templateDesign" data-value="${value}" aria-pressed="${String(value === open.design)}">${name}</button>`)}</div>`;
const view = () => h`<div class="row between"><h2 class="small">${t("edit.preview")}</h2>${deviceSizes("templateWide", wide)}</div><div id="designs">${designs()}</div>
<div class="device ${wide ? "pc" : "ph"}">${canvas(now, { width: wide ? 1280 : 390, live: true })}</div>`;

export async function templatePage(id) {
  await loadTemplates();
  const fresh = !id;
  const from = fresh ? { ...beginning, id: "new" } : template(id);
  if (!from || !fresh && from.kind !== "own") return undefined;
  if (open?.from.id !== from.id || !open.changed) { // otherwise the owner had to log in in between
    open = { from, name: from.name, about: from.about, texts: textsOf(from), file: "page", design: from.styles[0]?.[0], works: from, answers: examples(from), changed: false };
    tab = "edit";
    check();
  }
  leaving.guard(() => Boolean(open?.changed), () => {
    clearTimeout(later);
    open = null;
  });
  setTimeout(colour);
  return shell(h`<form class="compose ed" data-tab="${tab}" data-form="template" novalidate>${tabs()}
<div class="edit stack l"><div class="stack t">${heading(t(fresh ? "template.new" : "template.editTitle"))}${!fresh && h`<p class="dim">${t("template.hint")}</p>`}</div>
<section class="panel pad stack">${field("template-name", t("name.title"), { value: open.name, max: 60, more: h`data-in="templateName"` })}${field("template-about", t("template.about"), { value: open.about, max: 80, optional: true, more: h`data-in="templateAbout"` })}</section>
<section class="panel pad stack m"><div class="row t parts"><div class="seg grow" role="group" aria-label="${t("template.file")}">${Object.keys(files).map((name) => h`<button type="button" data-do="templateFile" data-value="${name}" aria-pressed="${String(open.file === name)}">${t(`template.${name}`)}</button>`)}</div><button type="button" class="btn soft" data-do="templateHelp" aria-label="${t("help.title")}"><span class="hw">${t("help.button")}</span><span class="hq" aria-hidden="true">?</span></button></div><div id="codebox">${box()}</div></section>
${!fresh && h`<div class="row wrap"><a class="btn soft" href="/api/templates/${id}/download" download>${icon("download")}${t("template.download")}</a><label class="btn soft filebtn">${icon("upload")}${t("template.newVersion")}<input type="file" accept=".zip" data-in="templateVersion" aria-label="${t("template.newVersion")}"></label></div>`}</div>
<div class="view" id="view">${view()}</div>
<div class="foot"><p class="why" id="edit-problem" role="status"></p><a class="btn bare" href="/templates">${t("app.cancel")}</a><button class="btn">${t("app.save")}</button></div></form>`, { back: ["/templates", t("templates.title")] });
}

/* what the owner does */

// The editor for sites passes on what is typed here.
inputs.templateCode = (code) => {
  if (!open) return;
  open.texts[open.file] = code.value;
  open.changed = true;
  colour();
  clearTimeout(later);
  const found = check();
  if (found) { // half a word is no mistake yet
    later = setTimeout(() => open && say(check()), 900);
    return;
  }
  say(null);
  fill($("#designs"), designs());
  repaint($("#view"));
};
inputs.templateName = (input) => {
  open.name = input.value;
  open.changed = true;
  if (input.value.trim()) message(input.id, "");
};
inputs.templateAbout = (input) => {
  open.about = input.value;
  open.changed = true;
};
actions.templateTab = (button) => {
  tab = button.dataset.value;
  $(".compose").dataset.tab = tab;
  for (const other of $$("[data-do=templateTab]")) other.setAttribute("aria-selected", other === button);
};
function showFile(name) {
  open.file = name;
  for (const other of $$("[data-do=templateFile]")) other.setAttribute("aria-pressed", other.dataset.value === name);
  fill($("#codebox"), box());
  colour();
}
actions.templateFile = (button) => {
  showFile(button.dataset.value);
  say(check());
};
actions.templateHelp = () => openDialog("templateHelp", open.file);
actions.templateDesign = (button) => {
  open.design = button.dataset.value;
  fill($("#designs"), designs());
  repaint($("#view"));
  $(`[data-do=templateDesign][data-value="${open.design}"]`).focus();
};
actions.templateWide = (button) => {
  wide = Boolean(button.dataset.value);
  fill($("#view"), view());
  $(`[data-do=templateWide][data-value="${button.dataset.value}"]`).focus();
};

inputs.templateVersion = (input, [file]) => file && attempt((async () => {
  input.value = "";
  const mine = open;
  const form = new FormData();
  form.set("file", file);
  const { from, template: next } = await call("POST", "templates/upload?pending", form);
  if (open !== mine) return;
  Object.assign(open, { from: { ...next, id: open.from.id, waiting: from }, name: next.name, about: next.about, texts: textsOf(next), changed: true });
  $("#template-name").value = next.name;
  $("#template-about").value = next.about;
  showFile(open.file);
  say(check());
  fill($("#view"), view());
  toast(t("template.ready"));
})());

forms.template = (form, button) => {
  const edit = () => actions.templateTab($("[data-do=templateTab][data-value=edit]"));
  if (!open.name.trim()) {
    edit();
    return refuse("template-name", t("name.needed"));
  }
  const found = check();
  if (found) {
    edit();
    if (found.file !== open.file) showFile(found.file);
    say(found);
    point(found.line || 0, true);
    return undefined;
  }
  return busy(button, async () => {
    hold(true);
    const { from, works } = open;
    const { uses, js, page, css, styles, groups } = works;
    await call(from.id === "new" ? "POST" : "PUT", from.id === "new" ? "templates" : `templates/${from.id}`,
      { name: open.name, about: open.about, uses, js, page, css, styles, groups, from: from.waiting || "" });
    open.changed = false;
    await loadTemplates(true);
    await route.go("/templates", { replace: true });
    toast(t("template.saved"));
  }, (problem) => {
    hold(false);
    say({ text: problem.message });
  });
};
