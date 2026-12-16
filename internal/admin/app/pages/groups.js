// Groups of sites in the list: sections that fold, and the dialogs to change them.

import { $, $$, h } from "../html.js";
import { icon } from "../icons.js";
import { alphabetical, t } from "../words.js";
import { call, site as find, state } from "../api.js";
import { tile } from "../tile.js";
import { actions, busy, cancel, closeDialog, closeMenu, dialogs, field, inputs, item, openMenu, refuse, toast } from "../ui.js";
import { relist } from "./sites.js";
import { again, attempt } from "./site.js";

const byName = () => [...state.groups].sort((a, b) => alphabetical(a.name, b.name));
const groupOf = (id) => state.groups.find((g) => g.sites.includes(id));

// Which ones are folded is remembered by this browser. The sites without a group are "rest".
const folded = new Set((() => {
  try { return JSON.parse(localStorage.getItem("folded")) || []; } catch { return []; }
})());
const remember = () => { try { localStorage.setItem("folded", JSON.stringify([...folded])); } catch {} };

// sections puts rows into their groups. While the owner searches, all that was found is open.
export function sections(sites, row, searching) {
  const section = (id, name, list) => {
    if (searching && !list.length) return "";
    const open = searching || !folded.has(id);
    const head = h`<span>${name}</span><em aria-hidden="true">${list.length}</em><span class="sr">, ${t("group.count", { n: list.length })}</span>`;
    return h`<section class="gsec ${!open && "shut"}"><div class="gh">
<h2>${searching ? h`<span class="ght">${head}</span>` : h`<button class="ght" data-do="fold" data-id="${id}" aria-expanded="${String(open)}">${icon("fold")}${head}</button>`}</h2>
${id !== "rest" && h`<button class="ib" data-do="groupMenu" data-id="${id}" aria-label="${t("group.moreFor", { name })}" aria-haspopup="menu" aria-expanded="false">${icon("more")}</button>`}</div>
<div class="gwrap"><div>${list.length ? h`<ul class="rows sites">${list.map((site) => row(site, true))}</ul>`
    : h`<div class="gnone"><p class="dim">${t("group.none")}</p><button class="btn soft sm" data-do="dialog" data-name="group" data-id="${id}">${t("group.add")}</button></div>`}</div></div></section>`;
  };
  const rest = sites.filter((site) => !groupOf(site.id));
  return h`${byName().map((g) => section(g.id, g.name, sites.filter((site) => g.sites.includes(site.id))))}
${rest.length > 0 && section("rest", t("group.rest"), rest)}`;
}

actions.fold = (button) => {
  const open = button.getAttribute("aria-expanded") !== "true";
  if (open) folded.delete(button.dataset.id);
  else folded.add(button.dataset.id);
  remember();
  button.setAttribute("aria-expanded", open);
  button.closest(".gsec").classList.toggle("shut", !open);
};
const unfold = (id) => {
  if (folded.delete(id || "rest")) remember();
};

const more = (id) => `[data-do=groupMenu][data-id="${id}"]`;
actions.groupMenu = (button) => {
  const { id } = button.dataset;
  openMenu(button, button.getAttribute("aria-label"), [
    item("dialog", "edit", t("group.edit"), h`data-name="group" data-id="${id}"`),
    h`<hr>`,
    item("deleteGroup", "delete", t("group.delete"), h`data-id="${id}"`, true),
  ]);
};

// The same dialog makes a group and changes one.
dialogs.group = (id) => {
  const group = state.groups.find((g) => g.id === id);
  const within = (site) => Boolean(group?.sites.includes(site.id));
  const sites = [...state.sites].sort((a, b) => within(b) - within(a) || alphabetical(a.name, b.name));
  const line = (site) => {
    const other = groupOf(site.id);
    return h`<label class="opt"><input type="checkbox" class="tickb" name="in-group" value="${site.id}" ${within(site) && "checked"}>${tile(site)}<span class="grow">${site.name}${other && other !== group && h`<small>${t("group.in", { name: other.name })}</small>`}</span></label>`;
  };
  return {
    title: t(group ? "group.edit" : "group.new"),
    body: h`${field("group-name", t("name.title"), { value: group?.name, max: 40 })}<fieldset class="pick"><legend class="lab">${t("group.sites")}</legend>${sites.map(line)}</fieldset>`,
    foot: h`${cancel()}<button class="btn" data-do="saveGroup" data-id="${group?.id || ""}">${t(group ? "app.save" : "group.create")}</button>`,
  };
};
actions.saveGroup = (button) => {
  const { id } = button.dataset;
  const name = $("#group-name").value.trim();
  if (!name) return refuse("group-name", t("name.needed"));
  const sites = $$("[name=in-group]:checked").map((box) => box.value);
  return busy(button, async () => {
    const answer = await call(id ? "PATCH" : "POST", id ? `groups/${id}` : "groups", { name, sites });
    state.groups = answer.groups;
    closeDialog(null);
    relist(more(answer.id));
    toast(id ? t("group.saved") : t("group.created", { name }));
  }, (problem) => refuse("group-name", problem.message));
};

actions.deleteGroup = (button) => {
  closeMenu();
  const { id, name, sites } = state.groups.find((g) => g.id === button.dataset.id);
  attempt((async () => {
    state.groups = (await call("DELETE", `groups/${id}`)).groups;
    relist();
    $("h1").focus({ preventScroll: true });
    toast(t("group.deleted", { name }), () => attempt((async () => {
      const answer = await call("POST", "groups", { name, sites });
      state.groups = answer.groups;
      relist(more(answer.id));
    })()));
  })());
};

/* moving one site */

dialogs.move = (id) => {
  const now = groupOf(id)?.id || "";
  const option = (value, text) => h`<label class="opt"><input class="radio" type="radio" name="move" value="${value}" ${now === value && "checked"} data-in="move"><span class="grow">${text}</span></label>`;
  return {
    title: t("group.move"),
    body: h`<fieldset class="flush"><legend class="sr">${t("group.move")}: ${find(id).name}</legend>${byName().map((g) => option(g.id, g.name))}${option("", t("group.noGroup"))}${option("new", t("group.new"))}
<div class="sub" id="move-new" hidden>${field("group-name", t("name.title"), { max: 40 })}</div></fieldset>`,
    foot: h`${cancel()}<button class="btn" data-do="saveMove" data-id="${id}">${t("group.moveButton")}</button>`,
  };
};
inputs.move = (input) => {
  const fresh = input.value === "new";
  $("#move-new").hidden = !fresh;
  if (fresh) $("#group-name").focus();
};
actions.saveMove = (button) => {
  const { id } = button.dataset;
  const to = $("[name=move]:checked").value;
  const name = $("#group-name").value.trim();
  if (to === "new" && !name) return refuse("group-name", t("name.needed"));
  return busy(button, async () => {
    const answer = to === "new" ? await call("POST", "groups", { name, sites: [id] }) : await call("PUT", `sites/${id}/group`, { group: to });
    state.groups = answer.groups;
    const group = groupOf(id);
    unfold(group?.id);
    closeDialog(null);
    await again(`[data-do=siteMenu][data-id="${id}"]`);
    toast(group ? t("group.moved", { name: group.name }) : t("group.out"));
  }, (problem) => (to === "new" ? refuse("group-name", problem.message) : toast(problem.message)));
};

