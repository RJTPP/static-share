// The files of one site.

import { h } from "../html.js";
import { icon } from "../icons.js";
import { size, t } from "../words.js";
import { call, keep, site as find } from "../api.js";
import { actions, busy, heading, shell, toast } from "../ui.js";
import { filesLive } from "./site.js";
import { route } from "../route.js";
import { area, forget, prepare } from "../upload.js";
import { refresh } from "../api.js";

export const isPicture = (path) => /\.(svg|png|jpe?g|gif|webp|avif|ico|bmp)$/i.test(path);
const first = 6;

export async function filesPage(id) {
  const site = find(id);
  if (!site) return undefined;
  const { files } = await call("GET", `sites/${id}/files`);
  files.sort((a, b) => (b.path === "index.html") - (a.path === "index.html") || a.path.split("/").length - b.path.split("/").length || a.path.localeCompare(b.path));
  prepare(`sites/${id}/files`, t("files.drop"), async (upload) => {
    if (!upload?.done) return;
    const answer = upload.done;
    forget(true);
    if (answer.upload) {
      await refresh();
      await route.go(`/check/${answer.upload}`);
      return;
    }
    keep(answer.site);
    await route.draw({ stay: true });
    filesLive(answer.site);
  });
  const row = (f) => {
    const line = h`${icon(isPicture(f.path) ? "picture" : "file")}<span>${f.path}</span><span class="dim">${size(f.size)}</span>`;
    // Files of a template are made again with each change of its answers.
    return site.template ? h`<li>${line}</li>` : h`<li><a href="/sites/${id}/edit/${f.path.split("/").map(encodeURIComponent).join("/")}">${line}${icon("next")}</a></li>`;
  };
  return shell(h`<div class="stack l"><div class="stack t">${heading(t("files.title"))}<p class="dim">${t("app.files", { n: files.length })}, ${size(site.size)}</p></div>
${site.template && h`<section class="note good"><div class="row">${icon("info")}<div class="stack t grow"><h2>${t("files.made")}</h2><p>${t("files.madeText")}</p></div></div><a class="btn sm" href="/sites/${id}/answers">${t("fill.edit")}</a></section>`}
<div class="duo"><section class="panel clip"><div class="pad row between wrap"><h2 class="sr">${t("files.current")}</h2><div class="row t fa"><button class="btn soft sm" data-do="recheck" data-id="${id}">${icon("search")}${t("files.check")}</button><a class="btn soft sm" href="/api/sites/${id}/download" download>${icon("download")}${t("files.download")}</a></div></div>
<ul class="rows files top-line">${files.slice(0, first).map(row)}</ul>
${files.length > first && h`<details><summary class="line top-line">${t("files.showAll")}${icon("next")}</summary><ul class="rows files top-line">${files.slice(first).map(row)}</ul></details>`}</section>
<section class="panel pad stack"><div class="stack t"><h2>${t("files.replace")}</h2><p class="dim">${t("files.replaceText")}</p></div><div id="upload">${area()}</div></section></div></div>`, { back: [`/sites/${id}`, site.name] });
}

actions.recheck = (button) => busy(button, async () => {
  const { upload } = await call("POST", `sites/${button.dataset.id}/check`, {});
  if (!upload) return toast(t("files.fine"));
  await refresh();
  return route.go(`/check/${upload}`);
});
