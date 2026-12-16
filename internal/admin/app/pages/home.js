// The first page: what is unfinished, how often sites were opened, and the ones in use.

import { h } from "../html.js";
import { icon } from "../icons.js";
import { t } from "../words.js";
import { state } from "../api.js";
import { bySitePanel, opened, opensPanel, when } from "../opens.js";
import { preview } from "../preview.js";
import { star } from "../star.js";
import { tile } from "../tile.js";
import { heading, shell } from "../ui.js";
import { empty } from "./sites.js";

const unfinished = (up) => h`<section class="panel need">${tile({ ...up, icon: {} })}<h2>${up.name}</h2><p class="warnt">${t("sites.toFix", { n: up.problems })}</p><a class="btn soft sm" href="/check/${up.id}">${t("sites.continue")}</a></section>`;

const card = (site) => h`<li class="card"><div aria-hidden="true" inert>${preview(site.preview, site.name, 1280, "thumb")}</div>
<div class="txt"><div class="stack t"><h3><a href="/sites/${site.id}">${site.name}</a></h3><p class="small dim">${site.last ? t("home.opened", { when: when(site.last) }) : t("opens.notYet")}</p></div>
<button class="ib" data-do="copy" data-id="${site.id}" aria-label="${t("sites.copyOf", { name: site.name })}" data-tip="${t("sites.copy")}">${icon("copy")}</button></div></li>`;

export function homePage() {
  if (!state.sites.length && !state.waiting.length) return empty("/");
  const some = state.sites.some(opened);
  const recent = state.sites.filter((site) => site.live)
    .sort((a, b) => b.last.localeCompare(a.last) || b.updated.localeCompare(a.updated)).slice(0, 4);
  return shell(h`<div class="stack l page"><div class="row between">${heading(t("nav.home"))}<a class="btn" href="/new">${icon("plus")}${t("sites.new")}</a></div>
${state.waiting.map(unfinished)}
<div class="hm ${some && "full"}"><section class="panel opens ${!some && "none"}">${star(some ? "happy" : "asleep", "home")}${some ? opensPanel() : h`<p class="count">${t("home.none")}</p><p class="dim">${t("home.noneText")}</p>`}</section>${some && bySitePanel()}</div>
${recent.length > 0 && h`<section class="stack m"><div class="row between"><h2>${t("home.recent")}</h2><a class="more" href="/sites">${t("sites.allSites")}</a></div><ul class="recent">${recent.map(card)}</ul></section>`}</div>`, { here: "/" });
}
