// A new site from a file: the form, the problems that were found, and the moment it is live.

import { $, fill, h, raw } from "../html.js";
import { icon } from "../icons.js";
import { t } from "../words.js";
import { call, keep, refresh, site as find, state } from "../api.js";
import { tile } from "../tile.js";
import { stage } from "../stage.js";
import { preview } from "../preview.js";
import { cheer } from "../star.js";
import { actions, busy, dialogs, field, forms, heading, inputs, keep as keepButton, message, refuse, shell, toast } from "../ui.js";
import { leaving, route } from "../route.js";
import { paint } from "../code.js";
import { loadTemplates, template } from "../templates.js";
import { sample } from "./templates.js";
import { gateFields, readGate } from "../gate.js";
import { area, current, forget, prepare } from "../upload.js";
import { aliasField, copyText, filesLive, linkBox } from "./site.js";
import { who } from "./sites.js";
import { code } from "./qr.js";

let queued = false; // "Create site" was pressed before the upload was done

// waysPage offers the ways to make a site.
export async function waysPage() {
  await loadTemplates();
  const fan = [["portfolio", "print"], ["birthday", "party"], ["event", "poster"]].map(([id, style]) => sample(template(id), { name: "thumb" }, style));
  return shell(h`<div class="stack l">${heading(t("new.title"))}<div class="start">
<a class="way" href="/templates"><span class="fan" aria-hidden="true" inert>${fan}</span><span class="btn">${t("new.template")}</span><span class="dim">${t("new.templateHint")}</span></a>
<a class="way" href="/new/upload"><span class="box" aria-hidden="true">${icon("upload")}<i>index.html</i><i>style.css</i><i>photo.jpg</i></span><span class="btn">${t("new.uploadTitle")}</span><span class="dim">${t("new.uploadHint")}</span></a>
<a class="way" href="/new/code"><span class="box snip" aria-hidden="true">${snippet}</span><span class="btn">${t("edit.paste")}</span><span class="dim">${t("new.codeHint")}</span></a>
</div></div>`, { back: ["/sites", t("sites.title")] });
}

const snippet = ["<h1>Hello</h1>", '<p class="new">', "  It’s me", "</p>"].map((line) => h`<code>${raw(paint("html", line).trimEnd())}</code>`);

export function uploadPage() {
  queued = false;
  prepare("uploads", t("new.drop"), changed);
  leaving.guard(() => false, () => forget());
  return shell(h`<form class="stack l" data-form="create" novalidate>${heading(t("new.uploadTitle"))}
<div class="duo"><div class="stack l">
<section class="panel pad stack"><h2 class="sr">${t("new.file")}</h2><div id="upload">${area()}</div></section>
<section class="panel pad stack"><h2 class="sr">${t("new.details")}</h2>
${field("name", t("name.title"), { max: 100, help: t("new.onlyYou"), more: h`placeholder="${t("new.example")}" data-in="newName"` })}
${aliasField("alias", "")}</section>
<section class="panel pad stack m"><h2>${t("gate.title")}</h2>${gateFields(null)}</section></div>
<aside class="panel pad stack l aside wide-only" aria-label="${t("new.summary")}">${stage(h`<div id="page" class="canvas"></div>`, { shut: true, mood: "happy", id: "stage" })}
<div id="summary">${summary()}</div></aside></div>
<div class="foot"><p class="small dim why" id="why" role="status"></p><a class="btn bare" href="/new">${t("app.cancel")}</a><button class="btn wait" id="create">${t("new.create")}</button></div></form>`, { back: ["/new", t("new.title")] });
}

const letterOf = (name) => (/[\p{L}\p{N}]/u.exec(name)?.[0] || "•").toUpperCase();
function summary() {
  const name = $("#name")?.value.trim() || t("new.yourSite");
  return h`<div class="row">${tile({ letter: letterOf(name), tone: 0, icon: {} })}<h2 class="grow">${name}</h2></div>`;
}
inputs.newName = () => {
  message("name", "");
  fill($("#summary"), summary());
};

// changed follows the upload: the curtains open when it is there, and a waiting form goes on.
function changed(upload) {
  const button = $("#create");
  if (!button) return;
  const ready = Boolean(upload?.done);
  const place = $("#stage");
  if (ready && place.classList.contains("shut")) {
    if (!$("#name").value) $("#name").value = nice(upload.done.name);
    inputs.newName();
    fill($("#page"), preview(upload.done.preview, upload.done.name)); // not live yet, but real
    cheer();
  }
  place.classList.toggle("shut", !ready);
  $("#why").textContent = upload && !ready && !upload.error ? t(upload.percent < 100 ? "upload.busy" : "upload.unpacking", { n: upload.percent }) : "";
  if (upload?.error || !upload) queued = false;
  if (button.disabled) return;
  button.classList.toggle("wait", !ready);
  button.textContent = t(queued && !ready ? "new.queued" : "new.create");
  if (ready && queued) {
    queued = false;
    button.click();
  }
}

// nice turns a file's name into one for people: my-site becomes My site.
const nice = (name) => name.replace(/[-_]+/g, " ").trim().replace(/^./, (c) => c.toUpperCase());

forms.create = (form, button) => {
  if (current && !current.error && !current.done) {
    queued = !queued;
    changed(current);
    return undefined;
  }
  if (!current?.done) {
    if (!current && !$("#upload .err")) $("#upload").insertAdjacentHTML("beforeend", String(h`<p class="err" role="alert">${icon("alert", true)}${t("upload.needed")}</p>`));
    $("#file")?.focus();
    return undefined;
  }
  const gate = readGate(null);
  if (gate === undefined) return undefined;
  const details = { name: $("#name").value, alias: $("#alias").value, gate };
  return busy(button, async () => {
    const answer = await call("POST", `uploads/${current.done.id}/publish`, details);
    forget(true);
    if (answer.upload) {
      await refresh();
      await route.go(`/check/${answer.upload}`, { replace: true });
      return;
    }
    keep(answer.site);
    await route.go(`/sites/${answer.site.id}/live`, { replace: true });
  }, (problem) => {
    if (problem.message === t("link.bad") || /“.*”/.test(problem.message)) refuse("alias", problem.message);
    else toast(problem.message);
  });
};

/* problems that were found */

let shown = null;

export async function checkPage(id) {
  shown = await call("GET", `uploads/${id}`);
  return shell(checkView(), { back: shown.siteId ? [`/sites/${shown.siteId}/files`, t("files.title")] : ["/sites", t("sites.title")] });
}

function checkView() {
  const { name, letter, tone, fixed, changes, changed: count, fixable, script, missing, more } = shown;
  const where = (list, why, text) => h`<details><summary>${t("check.details")}${icon("next")}</summary><div class="stack m small">${why && h`<p>${why}</p>`}<ul class="stack t">${list.map((p) => h`<li>${t("check.line", { file: p.file, line: p.line })} <code>${text(p)}</code></li>`)}</ul>${more && h`<p>${t("check.more")}</p>`}</div></details>`;
  const todo = (done, title, details, action) => h`<li class="todo"><span class="sign ${done && "ok"}">${icon(done ? "check" : "alert")}</span><div class="stack t grow"><h2>${title}</h2>${details}</div>${action}</li>`;
  const left = [fixable, script, missing].filter((list) => list.length).length;
  const link = (p) => p.link;
  return h`<div class="stack l"><div class="row">${tile({ letter, tone, icon: {} })}<div class="stack t">${heading(left ? t("check.title", { n: left }) : t("check.ready"))}<p class="dim">${name}</p></div></div>
<div class="duo"><ul class="panel rows clip">
${fixed && count > 0 && todo(true, t("check.fixed", { n: count }), where(changes, "", (c) => `${c.from} → ${c.to}`))}
${fixable.length > 0 && todo(false, t("check.links", { n: fixable.length }), where(fixable, t("check.linksWhy"), link), h`<button class="btn" data-do="fixLinks">${t("check.fix")}</button>`)}
${script.length > 0 && todo(false, t("check.script", { n: script.length }), where(script, t("check.scriptWhy"), link))}
${missing.length > 0 && todo(false, t("check.missing", { n: missing.length }), where(missing, t("check.missingWhy"), link))}
</ul><aside class="panel pad stack m aside"><h2>${t("check.help")}</h2><p class="dim">${t("check.helpText")}</p><button class="btn soft" data-do="copyForAI">${icon("star")}${t("check.copyAI")}</button></aside></div>
<div class="foot"><button class="btn bare red" data-do="dialog" data-name="discard">${t("check.discard")}</button><button class="btn ${left && "soft"}" data-do="publishUpload">${t(left ? "check.anyway" : "check.publish")}</button></div></div>`;
}

const goneWaiting = async () => {
  state.waiting = state.waiting.filter((up) => up.id !== shown.id);
};

actions.fixLinks = (button) => busy(button, async () => {
  shown = await call("POST", `uploads/${shown.id}/fix`, {});
  fill($("#main"), checkView());
  $("h1").focus({ preventScroll: true });
});
actions.copyForAI = async () => toast(t(await copyText(shown.forAI) ? "check.copied" : "check.copyFailed"));
actions.publishUpload = (button) => busy(button, async () => {
  const { site } = await call("POST", `uploads/${shown.id}/publish`, { anyway: true });
  goneWaiting();
  keep(site);
  if (shown.siteId) {
    await route.go(`/sites/${site.id}`, { replace: true });
    filesLive(site);
  } else {
    await route.go(`/sites/${site.id}/live`, { replace: true });
  }
});
dialogs.discard = () => ({
  title: t("check.discardTitle"),
  body: h`<p>${t("check.discardText")}</p>`,
  foot: h`${keepButton(t("check.keep"))}<button class="btn bad" data-do="discard">${t("check.discard")}</button>`,
});
actions.discard = (button) => busy(button, async () => {
  await call("DELETE", `uploads/${shown.id}`);
  goneWaiting();
  await route.go(shown.siteId ? `/sites/${shown.siteId}` : "/sites", { replace: true });
  toast(t("check.discarded"));
});

/* it is live */

export async function livePage(id) {
  const site = find(id);
  if (!site) return undefined;
  const codes = await call("GET", `sites/${id}/qr`);
  return shell(h`<div class="live-p"><div class="stack l center">${stage(preview(site.preview, site.name), { party: true, opening: true, mood: "happy" })}${heading(t("live.title", { name: site.name }))}</div>
<section class="panel pad stack l"><div class="qr-sm">${code(site, codes.marked, site.icon.found ? "site" : "app")}</div>${linkBox(site, true)}</section>
<ul class="panel rows clip"><li><button class="line one" data-do="dialog" data-name="gate" data-id="${id}">${icon("lock")}<span>${t("gate.title")}</span><em>${who(site)}</em>${icon("next")}</button></li>
<li><a class="line one" href="/sites/${id}">${icon("sites")}<span>${t("live.manage")}</span><em></em>${icon("next")}</a></li></ul></div>`, { back: ["/sites", t("sites.title")] });
}
