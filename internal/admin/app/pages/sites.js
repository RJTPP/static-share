// The list of sites.

import { $, $$, fill, h } from "../html.js";
import { icon } from "../icons.js";
import { alphabetical, day, size, t } from "../words.js";
import { state } from "../api.js";
import { tile } from "../tile.js";
import { holder } from "../stage.js";
import { star } from "../star.js";
import { view } from "../art.js";
import { lately } from "../opens.js";
import { sections } from "./groups.js";
import { actions, choice, closeMenu, heading, inputs, openMenu, shell } from "../ui.js";

// What the owner chose stays while the app is open.
let search = "";
let filter = "all";
let sort = "changed";

const filters = [["all", "sites.all"], ["live", "sites.live"], ["off", "sites.off"]];
const orders = {
  changed: ["sites.lastChanged", (a, b) => b.updated.localeCompare(a.updated)],
  name: ["sites.name", (a, b) => alphabetical(a.name, b.name)],
  opens: ["sites.opens", (a, b) => lately(b) - lately(a) || b.last.localeCompare(a.last)],
  size: ["sites.size", (a, b) => b.size - a.size],
};

export const who = (site) => t(site.gate ? `who.${site.gate.kind}` : "who.anyone");

export function sitesPage() {
  if (!state.sites.length && !state.waiting.length) return empty("/sites");
  return shell(h`<div class="stack page">
<div class="row between">${heading(t("sites.title"))}<div class="row t"><button class="btn soft gnew" data-do="dialog" data-name="group" aria-label="${t("group.new")}">${icon("folder")}<span class="pc">${t("group.new")}</span></button><a class="btn" href="/new">${icon("plus")}${t("sites.new")}</a></div></div>
<div class="bar">
<div class="find">${icon("search")}<input class="in" type="search" id="search" placeholder="${t("sites.search")}" aria-label="${t("sites.searchLabel")}" value="${search}" data-in="search"></div>
<div class="seg" role="group" aria-label="${t("sites.show")}">${filters.map(([value, name]) => h`<button data-do="filter" data-value="${value}" aria-pressed="${String(filter === value)}">${t(name)}</button>`)}</div>
<button class="ib sortb" data-do="sortMenu" aria-label="${t("sites.sortFilter")}" aria-haspopup="menu" aria-expanded="false">${icon("sort")}</button>
</div>
<div id="list" class="stack" aria-live="polite">${list()}</div></div>`, { here: "/sites" });
}

export const empty = (here) => shell(h`<div class="col wide"><div class="empty low">${holder("happy", "empty", view)}${heading(t("sites.emptyTitle"))}<p class="dim">${t("sites.emptyText")}</p><div class="row wrap center"><a class="btn" href="/new/upload">${icon("upload")}${t("new.uploadTitle")}</a><a class="btn soft" href="/templates">${icon("templates")}${t("new.template")}</a></div></div></div>`, { here });

function list() {
  const text = search.trim().toLowerCase();
  const found = state.sites
    .filter((s) => (filter === "all" || (filter === "live") === s.live) && `${s.name} ${s.alias}`.toLowerCase().includes(text))
    .sort(orders[sort][1]);
  const waiting = text || filter !== "all" ? [] : state.waiting;
  if (!found.length && !waiting.length) return nothing();
  const order = (value) => h`<button data-do="order" data-value="${value}" ${value === "opens" && h`data-tip="${t("sites.opensTip")}"`} aria-pressed="${String(sort === value)}">${t(value === "changed" ? "sites.changed" : orders[value][0])}${icon("fold", true)}</button>`;
  return h`<div class="panel clip">
<div class="lh" role="group" aria-label="${t("sites.sortBy")}"><span></span>${order("name")}<span>${t("sites.who")}</span>${order("opens")}${order("changed")}${order("size")}<span></span></div>
<ul class="rows sites">${waiting.map(waitingRow)}${!state.groups.length && found.map((site) => row(site))}</ul>
${state.groups.length > 0 && sections(found, row, Boolean(text) || filter !== "all")}</div>
<p class="sr">${t("sites.shown", { n: found.length, all: state.sites.length })}</p>`;
}

const nothing = () => h`<div class="panel empty seek">${star("lost", "search")}<h2>${t("sites.none")}</h2>
<p class="dim">${search.trim() ? t("sites.noneWith", { text: search.trim() }) : t(filter === "live" ? "sites.noneLive" : "sites.noneOff")}</p>
<button class="btn soft" data-do="showAll">${t("sites.showAll")}</button></div>`;

const waitingRow = (up) => h`<li class="draft">${tile({ ...up, icon: {} })}
<div class="nm"><h2><a href="/check/${up.id}">${up.name}</a></h2><p class="meta"><span>${t("sites.toFix", { n: up.problems })}</span></p></div>
<span class="btn soft sm" aria-hidden="true">${t("sites.continue")}</span></li>`;

// Inside a group, which has a heading of its own, the name is one level below.
const title = (site, inside) => { const link = h`<a href="/sites/${site.id}">${site.name}</a>`; return inside ? h`<h3>${link}</h3>` : h`<h2>${link}</h2>`; };
const row = (site, inside = false) => h`<li>${tile(site)}
<div class="nm">${title(site, inside)}<p class="meta"><span>${site.gate && h`${icon("lock", true)}<span class="sr">${who(site)}, </span>`}${day(new Date(site.updated))}</span></p></div>
<span class="c">${site.live ? h`${site.gate && icon("lock", true)}${who(site)}` : t("sites.off")}</span>
<span class="c num">${lately(site) || ""}</span><span class="c">${day(new Date(site.updated))}</span><span class="c num">${size(site.size)}</span>
<div class="acts">${site.live
    ? h`<button class="ib" data-do="copy" data-id="${site.id}" aria-label="${t("sites.copyOf", { name: site.name })}" data-tip="${t("sites.copy")}">${icon("copy")}</button>`
    : h`<span class="chip off">${t("sites.off")}</span>`}
<button class="ib" data-do="siteMenu" data-id="${site.id}" aria-label="${t("sites.moreFor", { name: site.name })}" aria-haspopup="menu" aria-expanded="false">${icon("more")}</button></div></li>`;

// relist draws the list again and can put the focus back on something in it.
export function relist(focus) {
  const place = $("#list");
  if (!place) return;
  fill(place, list());
  if (focus) $(focus)?.focus({ preventScroll: true });
}

inputs.search = (input) => {
  search = input.value;
  relist();
};
function setFilter(value) {
  filter = value;
  for (const button of $$("[data-do=filter]")) button.setAttribute("aria-pressed", button.dataset.value === value);
  relist();
}
actions.filter = (button) => setFilter(button.dataset.value);
actions.order = (button) => {
  sort = button.dataset.value;
  relist(`.lh [data-value=${sort}]`);
};
actions.showAll = () => {
  search = "";
  $("#search").value = "";
  setFilter("all");
  $("#search").focus();
};
actions.sortMenu = (button) => openMenu(button, t("sites.sortFilter"), h`<p class="mt">${t("sites.show")}</p>
${filters.map(([value, name]) => choice("pickFilter", value, t(value === "all" ? "sites.allSites" : name), filter === value))}<hr>
<p class="mt">${t("sites.sortBy")}</p>${Object.entries(orders).map(([value, [name]]) => choice("pickOrder", value, t(name), sort === value))}`);
actions.pickFilter = (button) => {
  closeMenu(true);
  setFilter(button.dataset.value);
};
actions.pickOrder = (button) => {
  closeMenu(true);
  sort = button.dataset.value;
  relist();
};

// "/" goes to the search, as on many websites.
document.addEventListener("keydown", (e) => {
  if (e.key !== "/" || $("dialog[open]") || e.target.matches("input, textarea, select") || !$("#search")) return;
  e.preventDefault();
  $("#search").focus();
});
