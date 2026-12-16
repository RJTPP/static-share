// The editor: the files of a site, the text of one of them, and a preview of the whole site. It also
// starts a new site from pasted code.

import { $, $$, fill, h } from "../html.js";
import { icon } from "../icons.js";
import { alphabetical, size, t } from "../words.js";
import { call, keep, site as find } from "../api.js";
import { codeBox, colour, languageOf, point, withoutFence } from "../code.js";
import { starter } from "../starter.js";
import { preview } from "../preview.js";
import { actions, busy, cancel, closeDialog, dialogs, field, forms, heading, inputs, openDialog, refuse, shell, toast } from "../ui.js";
import { leaving, route } from "../route.js";
import { drop } from "../upload.js";
import { gateFields, readGate } from "../gate.js";
import { aliasField, attempt, filesLive } from "./site.js";
import { isPicture } from "./files.js";

const isText = (path) => /\.(html?|css|m?js|json|webmanifest|txt|md|csv|xml|svg)$/i.test(path);
const isPage = (path) => /\.html?$/i.test(path);
const longest = 1_000_000; // the largest file to edit, in bytes
const first = "index.html";

// The draft that is open: its id and address, the site it belongs to, its files, the one that is
// shown, the page in the preview, and what the owner changed. A file knows its text once it was read,
// and "stored" is the text that the server has.
let draft = null;
let wide = false;
let tab = "edit";

const current = () => draft.files.find((f) => f.path === draft.at);
const address = (path) => path.split("/").map(encodeURIComponent).join("/");
const server = (path) => `drafts/${draft.id}/files/${address(path)}`;

/* reading and writing */

async function read(file) {
  if (file.text !== undefined || file.picture) return;
  const response = await fetch(`/api/${server(file.path)}`);
  if (!response.ok) throw Object.assign(new Error(t("error.server")), { status: response.status });
  if (isText(file.path) && file.size <= longest) file.text = file.stored = await response.text();
  else if (isPicture(file.path)) file.picture = await picture(file.path, await response.blob());
}
const picture = (path, blob) => {
  const type = /\.svg$/i.test(path) ? "image/svg+xml" : blob.type;
  return URL.createObjectURL(new Blob([blob], { type }));
};

// Changes go to the server one after the other, so the last one always wins.
let queue = Promise.resolve();
let later;
function write(path, body) {
  const mine = draft;
  const work = () => (draft === mine ? call("PUT", server(path), body instanceof Blob ? body : new Blob([body])) : undefined);
  const done = queue.then(work);
  queue = done.catch(() => {});
  return done;
}

// changed says that the draft is not what is live, and shows it in the preview.
function changed() {
  draft.changed = true;
  draft.anyway = false;
  say("");
  const button = $(".foot .btn:not(.bare)");
  if (button) button.textContent = t(draft.site ? "edit.publish" : "edit.next");
}

// save sends every text that the server does not have yet. A failure leaves them marked, so the next
// save tries again and nothing is published without them.
async function save() {
  clearTimeout(later);
  later = undefined;
  for (const file of draft.files) {
    if (file.text === undefined || file.text === file.stored) continue;
    const { text } = file;
    await write(file.path, text);
    file.stored = text;
  }
  await queue;
}

function typed() {
  const file = current();
  file.size = new Blob([file.text]).size;
  changed();
  clearTimeout(later);
  later = setTimeout(() => attempt(save().then(() => show())), 350);
}

// hold keeps the owner from changing files while they are being published.
function hold(on) {
  const part = $(".compose .edit");
  if (part) part.inert = on;
}

/* the page */

const say = (text) => fill($("#edit-problem"), text && h`<span class="err">${icon("alert", true)}<span>${text}</span></span>`);

const tabs = () => h`<div class="only-s seg" role="tablist" aria-label="${t("edit.view")}">${[["edit", "edit.edit", "edit"], ["view", "edit.preview", "show"]].map(([value, name, picture]) =>
  h`<button type="button" role="tab" data-do="editTab" data-value="${value}" aria-selected="${String(tab === value)}">${icon(picture)}${t(name)}</button>`)}</div>`;

export const deviceSizes = (action, on) => h`<div class="seg" role="group" aria-label="${t("edit.size")}">${[[false, "edit.phone"], [true, "edit.computer"]].map(([value, name]) =>
  h`<button type="button" data-do="${action}" data-value="${value ? "wide" : ""}" aria-pressed="${String(on === value)}">${t(name)}</button>`)}</div>`;

const view = () => h`<div class="row between"><h2 class="small">${t("edit.preview")} <span class="dim" id="page-name">${draft.page === first ? "" : draft.page}</span></h2>${deviceSizes("editWide", wide)}</div>
<div class="device ${wide ? "pc" : "ph"}" id="device">${preview(draft.preview + address(draft.page), t("edit.preview"), wide ? 1280 : 390)}</div>`;

const tools = () => {
  const files = [...draft.files].sort((a, b) => (b.path === first) - (a.path === first) || alphabetical(a.path, b.path));
  return h`<select class="in" id="pick" data-in="pickFile" aria-label="${t("edit.file")}">${files.map((f) => h`<option ${f.path === draft.at && "selected"}>${f.path}</option>`)}</select>
${draft.at !== first && h`<button type="button" class="ib" data-do="deleteFile" aria-label="${t("edit.deleteFile", { name: draft.at })}" data-tip="${t("edit.deleteTip")}">${icon("delete")}</button>`}
<button type="button" class="btn soft adds" data-do="dialog" data-name="addFile" aria-label="${t("edit.addFile")}">${icon("plus")}<span class="pc">${t("edit.add")}</span></button>
${!draft.site && draft.at === first && h`<button type="button" class="btn soft" data-do="pasteCode">${icon("copy")}${t("edit.pasteButton")}</button>`}`;
};

const box = () => {
  const file = current();
  if (file.text !== undefined) return codeBox(file.text, languageOf(file.path), file.path);
  return h`<div class="picbox">${file.picture ? h`<img src="${file.picture}" alt="${file.path}">` : h`<span class="blob">${icon("file")}</span><p class="dim">${t(isText(file.path) ? "edit.tooLong" : "edit.notText")}</p>`}
<p class="small dim">${size(file.size)}</p>
<label class="btn soft sm filebtn">${t("edit.replace")}<input type="file" data-in="replaceFile" aria-label="${t("edit.replaceFile", { name: file.path })}"></label></div>`;
};

async function page(site, files, at) {
  draft.at = files.some((f) => f.path === at) ? at : first;
  draft.page = isPage(draft.at) ? draft.at : first;
  await read(current());
  leaving.guard(() => Boolean(draft?.changed), forget);
  setTimeout(colour);
  return shell(h`<form class="compose ed" data-tab="${tab}" data-form="publishDraft" novalidate>${tabs()}
<div class="edit stack l"><div class="stack t">${heading(t(site ? "edit.title" : "edit.paste"))}${site && h`<p class="dim">${t("edit.hint")}</p>`}</div>
<section class="panel pad stack m"><div class="ftools" id="tools">${tools()}</div><div id="codebox">${box()}</div></section></div>
<div class="view" id="view">${view()}</div>
<div class="foot"><p class="why" id="edit-problem" role="status"></p><a class="btn bare" href="${site ? `/sites/${site.id}/files` : "/new"}">${t("app.cancel")}</a><button class="btn">${t(site ? "edit.publish" : "edit.next")}</button></div></form>`,
  { back: site ? [`/sites/${site.id}/files`, t("files.title")] : ["/new", t("sites.new")] });
}

// resumes says whether there is work on this page already. That is so when the owner had to log in
// again in the middle of it.
const resumes = (site) => Boolean(draft?.changed) && draft.site === site;

async function open(body) {
  forget();
  tab = "edit";
  const answer = await call("POST", "drafts", body);
  draft = { ...answer, changed: false };
}

// editPage opens the files of a site. at is the file to start with.
export async function editPage(id, at = "") {
  const site = find(id);
  if (!site || site.template) return undefined;
  if (resumes(id)) return page(site, draft.files, draft.at);
  await open({ site: id });
  draft.site = id;
  return page(site, draft.files, decodeURIComponent(at));
}

// codePage starts a new site with a small page that works.
export async function codePage() {
  if (resumes(undefined)) return page(null, draft.files, draft.at);
  await open({});
  const text = starter(t("starter.title"), t("starter.heading"), t("starter.text"));
  await write(first, text);
  draft.files = [{ path: first, size: text.length, text, stored: text }];
  return page(null, draft.files, first);
}

// forget throws the draft away when the owner leaves.
export function forget() {
  if (!draft) return;
  clearTimeout(later);
  later = undefined;
  for (const file of draft.files) if (file.picture) URL.revokeObjectURL(file.picture);
  if (!draft.published) call("DELETE", `drafts/${draft.id}`).catch(() => {});
  draft = null;
}

let opening = 0;

// openFile shows another file. The preview follows when it is a page.
async function openFile(path, { load = false } = {}) {
  const mine = draft;
  const turn = ++opening;
  // Until the other file is here, what the owner types still belongs to the one on the screen.
  await read(draft.files.find((f) => f.path === path));
  if (draft !== mine || turn !== opening) return;
  draft.at = path;
  fill($("#tools"), tools());
  fill($("#codebox"), box());
  colour();
  if (isPage(path) && draft.page !== path) show(path);
  else if (load) show();
}

// show loads the preview again, or another page of the site in it.
function show(path = draft?.page) {
  if (!draft) return;
  draft.page = path;
  // Replacing the page keeps the browser's back button for the app itself.
  $("#device iframe")?.contentWindow.location.replace(draft.preview + address(path));
  $("#page-name").textContent = path === first ? "" : path;
}

// A link inside the preview leads to another page of the site.
addEventListener("message", (e) => {
  if (!draft || e.source !== $("#device iframe")?.contentWindow || typeof e.data?.page !== "string") return;
  const base = new URL(draft.preview).pathname;
  if (!e.data.page.startsWith(base)) return;
  let path = decodeURIComponent(e.data.page.slice(base.length));
  if (path === "" || path.endsWith("/")) path += first;
  if (!draft.files.some((f) => f.path === path)) return;
  draft.page = path;
  $("#page-name").textContent = path === first ? "" : path;
});

/* what the owner does */

inputs.code = (code) => {
  if (!draft) return inputs.templateCode?.(code);
  current().text = code.value;
  colour();
  return typed();
};
inputs.pickFile = async (input) => {
  await attempt(openFile(input.value));
  const pick = $("#pick");
  if (!pick) return;
  pick.value = draft.at; // also when the file could not be read
  pick.focus();
};
actions.editTab = (button) => {
  tab = button.dataset.value;
  $(".compose").dataset.tab = tab;
  for (const other of $$("[data-do=editTab]")) other.setAttribute("aria-selected", other === button);
};
actions.editWide = (button) => {
  wide = Boolean(button.dataset.value);
  fill($("#view"), view());
  $(`[data-do=editWide][data-value="${button.dataset.value}"]`).focus();
};

actions.deleteFile = () => attempt((async () => {
  await save();
  const file = current();
  const mine = draft;
  // The file is kept here until the owner leaves, so it can come back.
  const body = file.text ?? await (await fetch(`/api/${server(file.path)}`)).blob();
  await call("DELETE", server(file.path));
  draft.files = draft.files.filter((f) => f !== file);
  if (draft.page === file.path) draft.page = first;
  changed();
  await openFile(first, { load: true });
  $("#pick").focus();
  toast(t("edit.deleted", { name: file.path }), () => attempt((async () => {
    if (draft !== mine) return;
    await write(file.path, body);
    if (file.text !== undefined) file.stored = file.text;
    put(file);
    changed();
    await openFile(file.path, { load: true });
  })()));
})());

const take = async (path, file) => {
  await write(path, file);
  return { path, size: file.size };
};
const put = (file) => { draft.files = [...draft.files.filter((f) => f.path !== file.path), file]; };

inputs.replaceFile = (input, [file]) => file && attempt((async () => {
  const path = draft.at;
  put(await take(path, file));
  changed();
  await openFile(path, { load: true });
  toast(t("edit.replaced", { name: path }));
})());

dialogs.addFile = () => ({
  title: t("edit.addFile"),
  body: h`${drop("add-files", "addFiles", t("edit.drop"), t("edit.kinds"), "multiple", true)}
${field("file-name", t("edit.orEmpty"), { max: 120, more: h`placeholder="${t("edit.example")}" autocapitalize="none" spellcheck="false" autocomplete="off"` })}`,
  foot: h`${cancel()}<button class="btn" data-do="createFile">${t("edit.createFile")}</button>`,
});
inputs.addFiles = (input, files) => files.length && attempt((async () => {
  if (files.some((f) => /\.zip$/i.test(f.name))) return toast(t("edit.zip"));
  await save();
  const known = draft.files.some((f) => f.path === files[0].name);
  for (const file of files) put(await take(file.name, file));
  changed();
  closeDialog(null);
  await openFile(files.at(-1).name, { load: true });
  return toast(files.length > 1 ? t("edit.addedMany", { n: files.length }) : t(known ? "edit.replaced" : "edit.added", { name: files[0].name }));
})());
actions.createFile = (button) => {
  const path = $("#file-name").value.trim().replace(/^\/+/, "");
  if (!path) return refuse("file-name", t("edit.nameNeeded"));
  if (!/^[\p{L}\p{N}_][\p{L}\p{N}_.\- /]*$/u.test(path) || path.includes("..") || !isText(path)) return refuse("file-name", t("edit.nameBad"));
  if (draft.files.some((f) => f.path.toLowerCase() === path.toLowerCase())) return refuse("file-name", t("edit.nameTaken"));
  return busy(button, async () => {
    await save();
    await write(path, "");
    put({ path, size: 0, text: "", stored: "" });
    changed();
    closeDialog(null);
    await openFile(path);
    $("#code").focus();
  }, (problem) => refuse("file-name", problem.message));
};

const setText = (text) => {
  current().text = text;
  $("#code").value = text;
  colour();
  typed();
};
actions.pasteCode = async () => {
  const mine = draft;
  const before = current().text;
  let text = null;
  try { text = await navigator.clipboard.readText(); } catch {}
  if (draft !== mine) return;
  if (text === null) { // the browser does not allow it, so the owner presses the keys
    $("#code").focus();
    $("#code").select();
    toast(t(matchMedia("(pointer: coarse)").matches ? "edit.pasteHold" : "edit.pasteKeys"));
    return;
  }
  if (!text.trim()) {
    toast(t("edit.nothing"));
    return;
  }
  setText(withoutFence(text));
  toast(t("edit.pasted"), () => { if (draft === mine && draft.at === first) setText(before); });
};

/* publishing */

// problemFound tells the owner what a visitor would miss, or that the site has newer files. A second
// press goes on anyway.
function problemFound({ kind, link }) {
  const button = $(".foot .btn:not(.bare)");
  if (kind === "newer") {
    draft.replace = true;
    say(t("edit.newer"));
    button.textContent = t("edit.replaceNewer");
    return;
  }
  draft.anyway = true;
  say(t(kind === "missing" ? "edit.missing" : "edit.links", { link }));
  button.textContent = t(draft.site ? "edit.anyway" : "edit.goOn");
}

async function publish(details = {}) {
  const answer = await call("POST", `drafts/${draft.id}/publish`, { ...details, anyway: Boolean(draft.anyway), replace: Boolean(draft.replace) });
  if (answer.problem) {
    problemFound(answer.problem);
    return undefined;
  }
  draft.published = true;
  draft.changed = false;
  keep(answer.site);
  return answer.site;
}

const titleOf = (text) => new DOMParser().parseFromString(text, "text/html").title.trim().slice(0, 100);

forms.publishDraft = (form, button) => {
  point(null);
  if (!draft.files.find((f) => f.path === first)?.size) return say(t("edit.empty"));
  return busy(button, async () => {
    hold(true);
    await save();
    if (draft.site) {
      const site = await publish();
      if (!site) return hold(false);
      await route.go(`/sites/${site.id}`, { replace: true });
      return filesLive(site);
    }
    hold(false); // a new site has a dialog in front of it
    // A new site needs its name and link first. The check comes before those.
    if (!draft.anyway) {
      const { problem } = await call("POST", `drafts/${draft.id}/check`, {});
      if (problem) return problemFound(problem);
    }
    await read(draft.files.find((f) => f.path === first));
    return openDialog("details");
  }, (problem) => {
    hold(false);
    say(problem.message);
  });
};

// The last questions before a new site is live. Templates use the same dialog.
export const detailsDialog = (name, action) => ({
  title: t("edit.details"),
  wide: true,
  body: h`${field("name", t("name.title"), { value: name, max: 100, help: t("new.onlyYou") })}${aliasField("alias", "")}
<div class="stack t"><h3>${t("gate.title")}</h3><div class="flush">${gateFields(null)}</div></div>`,
  foot: h`<button class="btn bare" data-do="close">${t("edit.back")}</button><button class="btn" data-do="${action}">${t("check.publish")}</button>`,
});
// readDetails returns them, or undefined when something is missing, which it points out.
export function readDetails() {
  const name = $("#name").value.trim();
  if (!name) return refuse("name", t("name.needed"));
  const gate = readGate(null);
  return gate === undefined ? undefined : { name, alias: $("#alias").value, gate };
}
export const detailsProblem = (problem) => (problem.message === t("name.needed") ? refuse("name", problem.message) : refuse("alias", problem.message));

dialogs.details = () => detailsDialog(titleOf(draft.files.find((f) => f.path === first).text || ""), "publishCode");
actions.publishCode = (button) => {
  const details = readDetails();
  if (!details) return undefined;
  draft.anyway = true; // the check was before this dialog
  return busy(button, async () => {
    const site = await publish(details);
    closeDialog(null);
    await route.go(`/sites/${site.id}/live`, { replace: true });
  }, detailsProblem);
};

