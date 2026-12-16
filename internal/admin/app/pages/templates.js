// The gallery of templates, and what can be done with each.

import { $, h } from "../html.js";
import { icon } from "../icons.js";
import { t } from "../words.js";
import { call } from "../api.js";
import { actions, busy, closeDialog, closeMenu, dialogs, heading, inputs, item, keep, openMenu, shell, toast } from "../ui.js";
import { canvas, examples, loadTemplates, template, templates } from "../templates.js";
import { drop as area } from "../upload.js";
import { drop as forgetDraft } from "../db.js";
import { route } from "../route.js";
import { attempt, copyText } from "./site.js";

let kind = "all";

// sample shows a template in one of its designs with its own example answers.
export const sample = (one, options, style = one.styles[0][0]) => {
  const answers = examples(one);
  return canvas(() => ({ template: one, answers, style }), options);
};

const own = () => templates.some((one) => one.kind === "own");

export async function templatesPage() {
  await loadTemplates();
  if (kind === "own" && !own()) kind = "all";
  const kinds = ["all", "personal", "work", ...(own() ? ["own"] : [])];
  const list = templates.filter((one) => kind === "all" || one.kind === kind);
  return shell(h`<div class="stack l"><div class="row between">${heading(t("templates.title"))}<button class="btn soft" data-do="dialog" data-name="addTemplate">${icon("plus")}${t("template.add")}</button></div>
<div class="chips" role="group" aria-label="${t("templates.kind")}">${kinds.map((value) => h`<button data-do="templateKind" data-value="${value}" aria-pressed="${String(kind === value)}">${t(`templates.${value}`)}</button>`)}</div>
<ul class="gal">${list.map(card)}</ul></div>`, { here: "/templates" });
}

const card = (one) => h`<li class="card"><div aria-hidden="true" inert>${sample(one, { name: "thumb" })}</div>
<div class="txt row"><div class="stack t grow"><h2><a href="/new/template/${one.id}">${one.name}</a></h2><p class="small dim">${one.about}</p></div>
<button class="ib" data-do="templateMenu" data-id="${one.id}" aria-label="${t("template.moreFor", { name: one.name })}" aria-haspopup="menu" aria-expanded="false">${icon("more")}</button></div></li>`;

actions.templateKind = async (button) => {
  kind = button.dataset.value;
  await route.draw({ stay: true });
  $(`[data-do=templateKind][data-value=${kind}]`).focus();
};

actions.templateMenu = (button) => {
  const { id } = button.dataset;
  const mine = template(id).kind === "own";
  const about = h`data-id="${id}"`;
  openMenu(button, button.getAttribute("aria-label"), [
    mine && item("visit", "edit", t("template.edit"), h`data-to="/templates/${id}"`),
    item("copyTemplate", "copy", t("template.copy"), about),
    item("downloadTemplate", "download", t("template.download"), about),
    mine && h`<hr>${item("dialog", "delete", t("template.delete"), h`data-name="deleteTemplate" data-id="${id}"`, true)}`,
  ]);
};
actions.downloadTemplate = (button) => {
  closeMenu(true);
  const link = document.createElement("a");
  link.href = `/api/templates/${button.dataset.id}/download`;
  link.download = "";
  link.click();
};
actions.copyTemplate = (button) => {
  closeMenu();
  const one = template(button.dataset.id);
  return attempt((async () => {
    const { id } = await call("POST", `templates/${one.id}/copy`, { name: t("template.copyName", { name: one.name }) });
    await loadTemplates(true);
    await route.go(`/templates/${id}`);
    toast(t("template.copied"));
  })());
};

/* adding one */

dialogs.addTemplate = () => ({
  title: t("template.addTitle"),
  body: h`<div id="template-file">${area("template-zip", "templateFile", t("template.drop"), t("template.limit"), h`accept=".zip"`)}</div><div id="template-problem" role="alert"></div><p class="help">${t("template.trust")}</p>
<section class="note good"><div class="row">${icon("star")}<div class="stack t grow"><h3>${t("template.ai")}</h3><p>${t("template.aiText")}</p></div></div><button class="btn sm" data-do="copyHelp">${icon("copy")}${t("template.aiCopy")}</button></section>
<section class="split"><div class="stack t"><h3>${t("template.write")}</h3><p class="dim">${t("template.writeText")}</p></div><button class="btn soft" data-do="visit" data-to="/templates/new">${icon("edit")}${t("template.writeButton")}</button></section>`,
  foot: h`<button class="btn bare" data-do="close">${t("app.close")}</button>`,
});
inputs.templateFile = async (input, [file]) => {
  if (!file) return;
  const place = $("#template-problem");
  const say = (text) => { if (place.isConnected) place.innerText = text; };
  say("");
  place.className = "err";
  const form = new FormData();
  form.set("file", file);
  try {
    const { id } = await call("POST", "templates/upload", form);
    await loadTemplates(true);
    kind = "all";
    closeDialog(null);
    await route.draw({ stay: true });
    toast(t("template.added", { name: template(id).name }));
  } catch (problem) {
    if (problem.status === undefined) throw problem;
    say(problem.message);
  }
  input.value = "";
};
actions.copyHelp = async () => {
  const text = await (await fetch(new URL("../template-help.txt", import.meta.url))).text();
  toast(t(await copyText(text) ? "template.aiCopied" : "check.copyFailed"));
};

/* deleting one */

dialogs.deleteTemplate = (id) => ({
  title: t("delete.title", { name: template(id).name }),
  body: h`<p>${t("delete.text")}</p>`,
  foot: h`${keep(t("delete.keep"))}<button class="btn bad" data-do="deleteTemplate" data-id="${id}">${t("template.deleteButton")}</button>`,
});
actions.deleteTemplate = (button) => {
  const { id, name } = template(button.dataset.id);
  return busy(button, async () => {
    await call("DELETE", `templates/${id}`);
    await forgetDraft(`new ${id}`);
    await loadTemplates(true);
    closeDialog(null);
    await route.draw({ stay: true });
    $("h1").focus({ preventScroll: true });
    toast(t("delete.done", { name }));
  });
};
