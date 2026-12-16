// The area that takes a file and shows how far it is. Uploading starts as soon as a file is chosen,
// so it is often done before the rest of the form is.

import { $, fill, h } from "./html.js";
import { icon } from "./icons.js";
import { size, t } from "./words.js";
import { call, send, state } from "./api.js";
import { actions, inputs } from "./ui.js";

// The upload on the screen: { name, percent, error, done (what the server said), stop }.
export let current = null;
let path = "";
let text = "";
let then = () => {};

// prepare says where files go, which words the empty area has and what to do after each change.
export function prepare(to, words, changed = () => {}) {
  forget();
  [path, text, then] = [to, words, changed];
}

// forget stops an upload that is not needed any more.
export function forget(used = false) {
  if (!current) return;
  current.stop?.();
  if (current.done?.id && !used) call("DELETE", `uploads/${current.done.id}`).catch(() => {});
  current = null;
}

// drop is an area that takes files. many says whether it takes more than one.
export const drop = (id, input, words, hint, more, many = false) => h`<div class="drop" data-drop><span class="blob">${icon("upload")}</span>
<b><span class="pc">${words} <u>${t(many ? "edit.chooseMany" : "new.choose")}</u></span><span class="ph-t"><u>${t(many ? "edit.chooseManyAlone" : "new.chooseAlone")}</u></span></b><span class="help">${hint}</span>
<input type="file" id="${id}" data-in="${input}" aria-label="${t(many ? "edit.chooseManyAlone" : "new.chooseAlone")}" ${more}></div>`;

export function area() {
  if (!current) return drop("file", "file", text, t("new.limit", { mb: state.maxUploadMB }), h`accept=".zip,.html,.htm"`);
  const { name, percent, error, done } = current;
  const working = !error && !done;
  const status = error ? t("upload.failed") : !done ? (percent < 100 ? t("upload.busy", { n: percent }) : t("upload.unpacking"))
    : t("upload.done", { size: size(done.size || 0), files: t("app.files", { n: done.count || 0 }) });
  return h`<div class="stack m"><div class="file"><span class="blob">${error ? icon("alert") : working ? h`<span class="spin"></span>` : icon("check")}</span>
<div><p class="strong">${name}</p><p class="small ${!error && "dim"}" role="status">${status}</p></div>
<button type="button" class="ib" data-do="dropFile" aria-label="${t(working ? "upload.cancel" : "upload.remove")}">${icon("close")}</button>
${working && h`<div class="meter" role="progressbar" aria-label="${name}" aria-valuenow="${percent}" aria-valuemin="0" aria-valuemax="100"><i data-css="width:${percent}%"></i></div>`}</div>
${error && h`<p class="err" role="alert">${icon("alert", true)}${error}</p><button type="button" class="btn soft" data-do="dropFile">${t("upload.another")}</button>`}</div>`;
}

const redraw = () => {
  const place = $("#upload");
  if (place) fill(place, area());
  then(current);
};

inputs.file = (input, [file]) => {
  if (!file) return;
  forget();
  const mine = { name: file.name, percent: 0 };
  current = mine;
  const refuse = (error) => {
    mine.error = error;
    redraw();
  };
  if (!/\.(zip|html?)$/i.test(file.name)) return refuse(t("upload.wrongType"));
  if (file.size > state.maxUploadMB * 1024 * 1024) return refuse(t("upload.tooLarge", { mb: state.maxUploadMB }));
  const form = new FormData();
  form.set("file", file);
  const { done, stop } = send(path, form, (percent) => {
    mine.percent = percent;
    if (current === mine) redraw();
  });
  mine.stop = stop;
  redraw();
  done.then((answer) => {
    mine.stop = undefined;
    mine.done = answer;
    if (current === mine) redraw();
  }, (problem) => {
    if (current === mine) refuse(problem.message);
  });
};

actions.dropFile = () => {
  forget();
  redraw();
  $("#file")?.focus();
};
