// One site: what it looks like, its link, and everything that can be changed about it.

import { $, fill, h } from "../html.js";
import { icon } from "../icons.js";
import { size, t } from "../words.js";
import { call, change, refresh, site as find, state } from "../api.js";
import { tile } from "../tile.js";
import { stage } from "../stage.js";
import { drawing, preview } from "../preview.js";
import { cheer } from "../star.js";
import { actions, busy, cancel, closeDialog, closeMenu, dialogs, field, heading, inputs, item, keep, openMenu, refuse, shell, ticked, toast } from "../ui.js";
import { route } from "../route.js";
import { gateFields, readGate } from "../gate.js";
import { relist, who } from "./sites.js";
import { sitePanel } from "../opens.js";
import "./groups.js";

// short is the link without https:// and the last slash.
export const short = (site) => site.link.replace(/^https?:\/\//, "").replace(/\/$/, "");

let sleepy = false; // the star falls asleep only at the moment when a site is turned off

const line = (picture, text, hint) => h`${icon(picture)}<span>${text}</span><em>${hint}</em>${icon("next")}`;
const opens = (id, name, picture, text, hint, bad) =>
  h`<li><button class="line one ${bad && "bad"}" data-do="dialog" data-name="${name}" data-id="${id}">${line(picture, text, hint)}</button></li>`;
const leads = (to, picture, text, hint) => h`<li><a class="line one" href="${to}">${line(picture, text, hint)}</a></li>`;
const group = (...lines) => h`<ul class="panel rows clip">${lines}</ul>`;

export const menuButton = (site, attributes) =>
  h`<button class="ib" data-do="siteMenu" data-id="${site.id}" ${attributes} aria-label="${t("site.more")}" aria-haspopup="menu" aria-expanded="false">${icon("more")}</button>`;

export function linkBox(site, code = false) {
  const [host, ...rest] = short(site).split("/");
  return h`<div class="lb"><p class="url" title="${short(site)}"><span><i>${host}</i><b>/${rest.join("/")}</b></span></p>
<button class="btn full" data-do="copy" data-id="${site.id}">${icon("copy")}${t("sites.copy")}</button>
<div class="three"><button class="btn soft" data-do="share" data-id="${site.id}">${icon("share")}${t("site.share")}</button>
<button class="btn soft" data-do="dialog" data-name="qr" data-id="${site.id}">${icon(code ? "download" : "qr")}${t(code ? "live.saveCode" : "menu.qr")}</button>
<a class="btn soft" href="${site.link}" target="_blank" rel="noopener">${icon("open")}${t("site.open")}</a></div></div>`;
}

export function sitePage(id) {
  const site = find(id);
  if (!site) return undefined;
  const asleep = !site.live;
  const big = sleepy;
  sleepy = false;
  return shell(h`<div class="site"><section class="panel hero">
${stage(asleep ? h`<div class="canvas">${drawing(site.name)}</div>` : preview(site.preview, site.name), { shut: asleep, mood: asleep && "asleep", big, id: "stage" })}
<div class="who">${tile(site)}<div class="stack t">${heading(site.name)}</div></div>
${site.live ? linkBox(site) : h`<p class="dim">${t("site.offText")}</p>`}
<div class="live"><label for="live">${t(site.live ? "sites.live" : "sites.off")}</label><input class="sw" type="checkbox" role="switch" id="live" ${site.live && "checked"} data-in="live" data-id="${id}"></div>
</section>
<div class="stack l">
${sitePanel(site)}
${group(site.template && leads(`/sites/${id}/answers`, "edit", t("fill.edit"), ""), leads(`/sites/${id}/files`, "file", t("site.files"), size(site.size)))}
${group(opens(id, "gate", "lock", t("gate.title"), who(site)), opens(id, "link", "link", t("site.link"), site.alias || t("site.random")))}
${group(opens(id, "name", "edit", t("name.title"), ""), opens(id, "icon", "picture", t("icon.title"), ""))}
${group(opens(id, "delete", "delete", t("site.delete"), "", true))}
</div></div>`, { back: ["/sites", t("sites.title")], right: menuButton(site, h`data-full="yes"`) });
}

// again shows the page that the owner is on with what is true now. A page where something is being
// made stays as it is: an "Undo" from before can still be pressed there.
export async function again(focus) {
  if ($("form.compose, [data-form=create]")) return;
  if ($("#list")) relist();
  else await route.draw({ stay: true });
  if (focus) $(focus)?.focus({ preventScroll: true });
}

// save changes a site from a dialog, then says so.
const save = (id, what, text) => async () => {
  await change("PATCH", `sites/${id}`, what);
  closeDialog(null);
  await again(`[data-do=siteMenu][data-id="${id}"]`);
  toast(text);
};

/* new files */

// filesLive says that new files are live, and offers the ones before.
export const filesLive = (site) => toast(t("files.live"), () => attempt((async () => {
  await change("POST", `sites/${site.id}/undo`, { version: site.version });
  await again();
  toast(t("files.undone"));
})()));

/* turning on and off */

async function setLive(id, live, undo = true) {
  const site = await change("PATCH", `sites/${id}`, { live });
  sleepy = !live;
  await again();
  $("#live")?.focus({ preventScroll: true });
  const place = $("#stage");
  if (live && place) { // the curtains open in front of the owner's eyes
    place.classList.add("show");
    setTimeout(() => place.classList.remove("show"), 1400);
  }
  toast(t(live ? "site.wentLive" : "site.wentOff", { name: site.name }), undo && (() => attempt(setLive(id, !live, false))));
}
export const attempt = (work) => work.catch((problem) => {
  if (problem.status === undefined) throw problem;
  if (problem.status !== 401) toast(problem.message);
});
inputs.live = (input) => attempt(setLive(input.dataset.id, input.checked)).then(() => {
  const site = find(input.dataset.id);
  if (input.isConnected && site) input.checked = site.live;
});
actions.toggle = (button) => {
  closeMenu();
  attempt(setLive(button.dataset.id, !find(button.dataset.id).live));
};

/* the menu */

actions.siteMenu = (button) => {
  const { id, full } = button.dataset;
  const site = find(id);
  const about = h`data-id="${id}"`;
  const ask = (name) => h`data-name="${name}" data-id="${id}"`;
  openMenu(button, t("sites.moreFor", { name: site.name }), [
    !full && item("visit", "open", t("menu.open"), h`data-to="/sites/${id}"`),
    site.live && site.link && item("dialog", "qr", t("menu.qr"), ask("qr")),
    item("visit", "file", t("menu.files"), h`data-to="/sites/${id}/files"`),
    item("dialog", "lock", t("menu.who"), ask("gate")),
    item("dialog", "folder", t("group.move"), ask("move")),
    item("toggle", site.live ? "hide" : "show", t(site.live ? "menu.turnOff" : "menu.turnOn"), about),
    h`<hr>`,
    item("dialog", "delete", t("menu.delete"), ask("delete"), true),
  ]);
};
actions.visit = (button) => {
  closeMenu();
  route.go(button.dataset.to);
};

/* sharing */

export async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    // Browsers offer the clipboard only over https. This older way also works without it.
    const area = document.createElement("textarea");
    area.value = text;
    area.className = "sr";
    const from = document.activeElement;
    ($("dialog[open]") || document.body).append(area);
    area.select();
    const copied = document.execCommand("copy");
    area.remove();
    from?.focus({ preventScroll: true });
    return copied;
  }
}

actions.copy = async (button) => {
  const site = find(button.dataset.id);
  if (!site.link) return toast(t("site.noAddress"));
  if (!await copyText(site.link)) return toast(t("site.copyFailed"));
  cheer();
  ticked(button);
  return toast(t("site.copied"));
};
// Without a share menu, as on many computers, the link is copied.
actions.share = (button) => {
  if (!navigator.share) return actions.copy(button);
  return navigator.share({ url: find(button.dataset.id).link }).catch(() => {});
};

/* dialogs */

dialogs.name = (id) => ({
  title: t("name.title"),
  body: field("name", t("name.title"), { value: find(id).name, max: 100, help: t("new.onlyYou") }),
  foot: h`${cancel()}<button class="btn" data-do="saveName" data-id="${id}">${t("app.save")}</button>`,
});
actions.saveName = (button) => {
  const name = $("#name").value.trim();
  if (!name) return refuse("name", t("name.needed"));
  return busy(button, save(button.dataset.id, { name }, t("name.saved")), (problem) => refuse("name", problem.message));
};

dialogs.gate = (id) => ({
  title: t("gate.title"),
  body: h`<div class="flush">${gateFields(find(id).gate)}</div>${find(id).gate && h`<section class="split stack m"><div class="stack t"><h3>${t("gate.lockedOut")}</h3><p class="dim">${t("gate.lockedOutText")}</p></div><div><button class="btn soft" data-do="newRound" data-id="${id}">${t("gate.again")}</button></div></section>`}`,
  foot: h`${cancel()}<button class="btn" data-do="saveGate" data-id="${id}">${t("app.save")}</button>`,
});
actions.newRound = (button) => busy(button, async () => {
  await change("POST", `sites/${button.dataset.id}/new-round`);
  toast(t("gate.againDone"));
});
actions.saveGate = (button) => {
  const { id } = button.dataset;
  const gate = readGate(find(id).gate);
  if (gate === undefined) return undefined;
  return busy(button, save(id, { gate }, t("app.saved")));
};

export const aliasField = (id, value) =>
  field(id, t("new.readable"), { before: `${state.shareUrl.replace(/^https?:\/\//, "")}/s/`, value, max: 40, optional: true, help: t("new.readableHelp") });

dialogs.link = (id) => {
  const site = find(id);
  return {
    title: t("link.title"),
    body: h`${aliasField("alias", site.alias)}<div id="alias-taken"></div>
<section class="split"><div class="stack t"><h3>${t("link.newTitle")}</h3><p class="dim">${t("link.newText")}</p></div><button class="btn soft" data-do="dialog" data-name="newLink" data-id="${id}">${t("link.new")}</button></section>`,
    foot: h`${cancel()}<button class="btn" data-do="saveAlias" data-id="${id}">${t("app.save")}</button>`,
  };
};
actions.saveAlias = (button) => {
  const { id } = button.dataset;
  const alias = $("#alias").value.trim();
  fill($("#alias-taken"), "");
  return busy(button, save(id, { alias }, t(alias ? "link.savedOne" : "link.removed")), (problem) => {
    refuse("alias", problem.message);
    const { owner } = problem.answer;
    if (owner) {
      fill($("#alias-taken"), h`<div class="note warn"><p>${t("link.moveText", { name: owner.name })}</p><button class="btn sm" data-do="moveAlias" data-id="${id}" data-alias="${problem.answer.alias}" data-from="${owner.id}">${t("link.move")}</button></div>`);
    }
  });
};
actions.moveAlias = (button) => {
  const { id, alias, from } = button.dataset;
  return busy(button, async () => {
    await save(id, { alias, moveFrom: from }, t("link.moved"))();
    await refresh(); // the other site changed too
  });
};

dialogs.newLink = (id) => {
  const { alias, gate } = find(id);
  return {
    title: t("link.newAsk"),
    body: h`<p>${t("link.newStops")}</p>
${alias && h`<label class="chk"><input type="checkbox" id="drop-alias" checked><span><b>${t("link.dropAlias", { alias })}</b><br><span class="help">${t("link.dropAliasHelp")}</span></span></label>`}
${gate && h`<p class="help">${t(gate.kind === "question" ? "link.changeAnswer" : "link.changePassword")}</p>`}`,
    foot: h`${cancel()}<button class="btn" data-do="makeLink" data-id="${id}">${t("link.new")}</button>`,
  };
};
actions.makeLink = (button) => {
  const { id } = button.dataset;
  const dropAlias = Boolean($("#drop-alias")?.checked);
  return busy(button, async () => {
    await change("POST", `sites/${id}/new-link`, { dropAlias });
    closeDialog(null);
    await again(`[data-do=siteMenu][data-id="${id}"]`);
    toast(t("link.ready"));
  });
};

dialogs.delete = (id) => ({
  title: t("delete.title", { name: find(id).name }),
  body: h`<p>${t("delete.text")}</p>`,
  foot: h`${keep(t("delete.keep"))}<button class="btn bad" data-do="delete" data-id="${id}">${t("delete.button")}</button>`,
});
actions.delete = (button) => {
  const { name, id } = find(button.dataset.id);
  return busy(button, async () => {
    await call("DELETE", `sites/${id}`);
    state.sites = state.sites.filter((s) => s.id !== id);
    closeDialog(null);
    if ($("#list")) {
      await route.draw({ stay: true });
      $("h1").focus({ preventScroll: true });
    } else {
      await route.go("/sites", { replace: true });
    }
    toast(t("delete.done", { name }));
  });
};

/* the icon */

dialogs.icon = (id) => {
  picture = null;
  chosen++;
  const site = find(id);
  const option = (value, text, hint, picture) => h`<label class="opt"><input class="radio" type="radio" name="icon" value="${value}" ${site.icon.choice === value && "checked"}><span class="grow">${text}${hint && h`<small>${hint}</small>`}</span><span id="icon-${value}">${picture}</span></label>`;
  return {
    title: t("icon.title"),
    wide: true,
    body: h`<fieldset class="flush"><legend class="sr">${t("icon.which")}</legend>
${option("site", t("icon.site"), !site.icon.found && t("icon.noneFound"), tile(site, "site"))}
${option("own", t("icon.own"), "", site.icon.own ? tile(site, "own") : h`<span class="ib blank">${icon("picture")}</span>`)}
<div class="under-option"><label class="btn soft sm filebtn">${t("icon.choose")}<input type="file" accept="image/*" data-in="ownIcon" aria-label="${t("icon.choose")}"></label></div>
${option("letter", t("icon.letter"), "", tile(site, "letter"))}</fieldset><div id="icon-m" role="status"></div>`,
    foot: h`${cancel()}<button class="btn" data-do="saveIcon" data-id="${id}">${t("app.save")}</button>`,
  };
};

const iconProblem = (text) => fill($("#icon-m"), text && h`<p class="err">${icon("alert", true)}${text}</p>`);
let picture = null;
let chosen = 0; // a slow picture must not arrive in another dialog

// A phone's photo is often larger than the limit for an icon. It is drawn again at a small size
// before it is sent, which also leaves out where it was taken.
async function shrink(file) {
  if (file.type === "image/svg+xml") return file;
  const image = await createImageBitmap(file);
  const scale = Math.min(1, 512 / Math.min(image.width, image.height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.round(image.width * scale);
  canvas.height = Math.round(image.height * scale);
  canvas.getContext("2d").drawImage(image, 0, 0, canvas.width, canvas.height);
  const type = file.type === "image/jpeg" ? file.type : "image/png";
  return new Promise((done) => { canvas.toBlob(done, type, 0.9); });
}

inputs.ownIcon = async (input, [file]) => {
  if (!file) return;
  iconProblem("");
  picture = null;
  const mine = ++chosen;
  const place = $("#icon-own");
  $("[name=icon][value=own]").checked = true;
  try {
    const small = await shrink(file);
    if (mine !== chosen) return;
    picture = small;
    const image = document.createElement("img");
    image.alt = "";
    image.className = "tile rounded";
    image.src = URL.createObjectURL(picture);
    if (place.isConnected) place.replaceChildren(image);
  } catch {
    if (mine === chosen) iconProblem(t("icon.wrongType"));
  }
};
actions.saveIcon = (button) => {
  const { id } = button.dataset;
  const form = new FormData();
  const choice = $("[name=icon]:checked").value;
  form.set("choice", choice);
  if (choice === "own" && picture) form.set("image", picture, "icon");
  if (choice === "own" && !picture && !find(id).icon.own) return iconProblem(t("icon.none"));
  return busy(button, async () => {
    await change("POST", `sites/${id}/icon`, form);
    picture = null;
    closeDialog(null);
    await again(`[data-do=siteMenu][data-id="${id}"]`);
    toast(t("icon.saved"));
  }, (problem) => iconProblem(problem.message));
};

