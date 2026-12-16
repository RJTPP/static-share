// The parts that all pages share: the frame around a page, fields, dialogs, menus and messages.

import { $, $$, fill, h } from "./html.js";
import { icon } from "./icons.js";
import { mark } from "./art.js";
import { t } from "./words.js";
import { shy } from "./star.js";

// Actions answer a click on anything with data-do, inputs a change in anything with data-in, and
// forms the sending of a form with data-form. Pages add their own.
export const actions = {};
export const inputs = {};
export const forms = {};
export const dialogs = {};

/* the frame */

const places = [["/", "nav.home", "home"], ["/sites", "nav.sites", "sites"], ["/templates", "nav.templates", "templates"], ["/settings", "nav.settings", "settings"]];

export const heading = (text) => h`<h1 tabindex="-1">${text}</h1>`;

// shell puts the header around a page. back is an address and its name, right goes next to the
// theme button.
export function shell(body, { here, back, right } = {}) {
  const links = (pictures) => places.map(([to, name, picture]) =>
    h`<a href="${to}" ${to === here && h`aria-current="page"`}>${pictures && icon(picture)}${t(name)}</a>`);
  return h`<button class="btn skip" data-do="skip">${t("app.skip")}</button>
<header class="top"><div>
${back
    ? h`<a class="back" href="${back[0]}">${icon("back")}<span>${back[1]}</span></a>`
    : h`<a class="brand" href="/"><span class="alive p-happy">${mark}</span>${t("app.name")}</a><nav class="links" aria-label="${t("app.menu")}">${links(false)}</nav>`}
<span class="grow"></span>${themeButton()}${right}
</div></header>
<main id="main">${body}</main>
${!back && h`<nav class="tabs" aria-label="${t("app.menu")}">${links(true)}</nav>`}`;
}

// bare is a page without a header, for the first visit and the login.
export const bare = (body) =>
  h`${themeButton("corner")}<main id="main"><div class="col narrow mid">${body}</div></main>`;

actions.skip = () => $("h1").focus();

/* fields */

// field is a labelled input with room for a message below it. Options: value, help, optional, max,
// long (several lines), secret (a password), before (text in front), type, more (attributes).
export function field(id, label, o = {}) {
  const common = h`id="${id}" ${o.max && h`maxlength="${o.max}"`} ${(o.help || o.before) && h`aria-describedby="${id}-m"`} ${o.more}`;
  let input = o.long ? h`<textarea class="in" ${common}>${`\n${o.value || ""}`}</textarea>` : h`<input class="in" type="${o.type || "text"}" value="${o.value || ""}" ${common}>`;
  if (o.secret) {
    input = h`<div class="pre"><input class="in lp" type="password" data-secret="yes" ${common}><button type="button" class="ib" data-do="eye" aria-label="${t("app.showPassword")}" aria-pressed="false">${icon("show")}</button></div>`;
  } else if (o.before) {
    input = h`<div class="pre"><span>${o.before}</span><input class="in" value="${o.value || ""}" autocapitalize="none" spellcheck="false" autocomplete="off" ${common}></div>`;
  }
  return h`<div class="f"><label for="${id}">${label}${o.optional && h`<i>${t("app.optional")}</i>`}</label>${input}<div id="${id}-m" aria-live="polite">${o.help && h`<p class="help">${o.help}</p>`}</div></div>`;
}

// message says something below a field: a problem, or good news.
export function message(id, text, good = false) {
  const input = $(`#${id}`);
  if (!input) return;
  input.setAttribute("aria-invalid", Boolean(text) && !good);
  fill($(`#${id}-m`), text && h`<p class="${good ? "okk" : "err"}">${icon(good ? "check" : "alert", true)}${text}</p>`);
}

// refuse shows a problem below a field and goes there.
export function refuse(id, text) {
  message(id, text);
  $(`#${id}`).focus();
}

actions.eye = (button) => {
  const input = button.previousElementSibling;
  const show = input.type === "password";
  input.type = show ? "text" : "password";
  button.setAttribute("aria-pressed", show);
  button.setAttribute("aria-label", t(show ? "app.hidePassword" : "app.showPassword"));
  fill(button, icon(show ? "hide" : "show"));
  shy();
};

// The length says how good a new password is.
inputs.strength = (input) => {
  const n = input.value.length;
  const text = !n ? t("password.help") : n < 8 ? t("password.more", { n: 8 - n }) : t(n < 14 ? "password.good" : "password.strong");
  input.setAttribute("aria-invalid", "false");
  fill($(`#${input.id}-m`), h`<p class="help">${text}</p><div class="meter strength"><i data-css="width:${Math.min(100, n * 6)}%"></i></div>`);
};

/* working */

// busy shows that a button is working until the promise is done. Problems go to handle, or to a
// message at the bottom.
export async function busy(button, work, handle) {
  if (button.disabled) return;
  const before = [...button.childNodes];
  button.disabled = true;
  button.setAttribute("aria-busy", "true");
  fill(button, h`<span class="spin"></span>${button.textContent.trim()}`);
  const free = () => {
    button.disabled = false;
    button.removeAttribute("aria-busy");
    if ($(".spin", button)) button.replaceChildren(...before); // unless the work gave it other words
  };
  try {
    await work();
    if (button.isConnected) free();
  } catch (problem) {
    free();
    if (problem.status === undefined) throw problem;
    if (problem.status !== 401) (handle || ((p) => toast(p.message)))(problem);
  }
}

// hold keeps the owner from changing what is being sent.
export function hold(on) {
  const place = $(".compose .edit");
  if (place) place.inert = on;
}

// ticked turns a button's icon into a tick for a moment.
export function ticked(button) {
  const before = $("svg", button);
  if (!before || button.dataset.ticked) return;
  button.dataset.ticked = "yes";
  const holder = document.createElement("span");
  fill(holder, icon("check"));
  const tick = holder.firstChild;
  tick.classList.add("pop");
  before.replaceWith(tick);
  setTimeout(() => {
    tick.replaceWith(before);
    delete button.dataset.ticked;
  }, 1500);
}

/* messages at the bottom */

export function toast(text, undo) {
  const one = document.createElement("div");
  one.className = "toast";
  fill(one, h`<span>${text}</span>${undo && h`<button>${t("app.undo")}</button>`}`);
  if (undo) {
    $("button", one).addEventListener("click", () => {
      one.remove();
      undo();
    });
  }
  const list = $("#toasts");
  (dialog.open ? dialog : document.body).append(list); // a dialog would cover it
  list.append(one);
  while (list.children.length > 2) list.firstChild.remove();
  setTimeout(() => one.remove(), undo ? 7000 : 3500);
}

// sayLater keeps a message for after the page has loaded again.
export const sayLater = (text) => { try { sessionStorage.setItem("say", text); } catch {} };
export function said() {
  let text = "";
  try {
    text = sessionStorage.getItem("say");
    sessionStorage.removeItem("say");
  } catch {}
  if (text) toast(text);
}

/* dialogs */

const dialog = $("#dialog");
let opener = null;

// openDialog shows one of the dialogs. Each returns its title, body and buttons.
export function openDialog(name, about) {
  const { title, body, foot, wide } = dialogs[name](about);
  closeMenu();
  const toasts = $("#toasts");
  document.body.append(toasts);
  dialog.className = wide ? "wide" : "";
  fill(dialog, h`<div class="dh"><h2 id="dialog-title" tabindex="-1">${title}</h2><button class="ib" data-do="close" aria-label="${t("app.close")}">${icon("close")}</button></div><div class="db">${body}</div><div class="df">${foot}</div>`);
  if (!dialog.open) {
    opener = document.activeElement;
    dialog.showModal();
  }
  ($("[autofocus]", dialog) || $(".db input:not([type=file], [type=radio], [type=checkbox])", dialog) || $("#dialog-title")).focus();
}

// closeDialog closes it. The focus goes to what opened it, or to what a page asks for.
export function closeDialog(focus) {
  if (focus !== undefined) opener = focus;
  if (dialog.open) dialog.close();
}

dialog.addEventListener("close", () => {
  document.body.append($("#toasts"));
  dialog.replaceChildren();
  if (opener?.isConnected) opener.focus();
  opener = null;
});
dialog.addEventListener("click", (e) => { if (e.target === dialog) closeDialog(); });
// Enter presses the last button, as in a form.
dialog.addEventListener("keydown", (e) => {
  if (e.key === "Enter" && e.target.matches("input:not([type=file])")) {
    e.preventDefault();
    $(".df .btn:last-child", dialog)?.click();
  }
});

actions.close = () => closeDialog();
actions.dialog = (button) => openDialog(button.dataset.name, button.dataset.id);

export const cancel = () => h`<button class="btn bare" data-do="close">${t("app.cancel")}</button>`;
export const keep = (text) => h`<button class="btn bare" data-do="close" autofocus>${text}</button>`;

/* menus */

let menuButton = null;

export function closeMenu(back = false) {
  const menu = $(".menu");
  if (!menu) return;
  menu.remove();
  menuButton.setAttribute("aria-expanded", "false");
  if (back) menuButton.focus();
  menuButton = null;
}

// openMenu puts a menu below its button. A second click closes it.
export function openMenu(button, label, items) {
  const was = menuButton === button;
  closeMenu();
  if (was) return;
  menuButton = button;
  button.setAttribute("aria-expanded", "true");
  const menu = document.createElement("div");
  menu.className = "menu";
  menu.setAttribute("role", "menu");
  menu.setAttribute("aria-label", label);
  fill(menu, items);
  document.body.append(menu);
  const box = button.getBoundingClientRect();
  const high = menu.offsetHeight;
  const above = box.bottom + high + 8 > innerHeight && box.top > high;
  menu.style.left = `${Math.max(8, box.right - menu.offsetWidth) + scrollX}px`;
  menu.style.top = `${(above ? box.top - high - 4 : box.bottom + 4) + scrollY}px`;
  ($("[aria-checked=true]", menu) || $("button", menu)).focus();
}

// item is a line in a menu. more holds further attributes.
export const item = (action, picture, text, more, bad) =>
  h`<button role="menuitem" class="${bad && "bad"}" data-do="${action}" ${more}>${icon(picture)}${text}</button>`;

export const choice = (action, value, text, on, picture) =>
  h`<button role="menuitemradio" aria-checked="${String(on)}" data-do="${action}" data-value="${value}">${picture && icon(picture)}${text}<span class="tick">${icon("check")}</span></button>`;

document.addEventListener("keydown", (e) => {
  const menu = $(".menu");
  if (!menu) return;
  const all = $$("button", menu);
  const at = all.indexOf(document.activeElement);
  if (e.key === "Escape") {
    closeMenu(true);
    e.preventDefault();
  } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
    all[(at + (e.key === "ArrowDown" ? 1 : -1) + all.length) % all.length].focus();
    e.preventDefault();
  } else if (e.key === "Tab") {
    closeMenu();
  }
});
addEventListener("resize", () => closeMenu());

/* light and dark */

const device = matchMedia("(prefers-color-scheme: dark)");
export const modes = [["", "theme.system", "device"], ["light", "theme.light", "sun"], ["dark", "theme.dark", "moon"]];

export const mode = () => {
  try { return localStorage.getItem("theme") || ""; } catch { return ""; }
};
const dark = () => document.documentElement.dataset.mode === "dark";

export function themeButton(place = "") {
  const [, name] = modes.find(([value]) => value === mode());
  return h`<button class="ib ${place}" data-do="theme" aria-label="${t("theme.now", { name: t(name) })}" data-tip="${t("theme.label")}" aria-haspopup="menu" aria-expanded="false">${icon(dark() ? "moon" : "sun")}</button>`;
}

function show() {
  document.documentElement.dataset.mode = mode() || (device.matches ? "dark" : "light");
  const button = $("[data-do=theme]");
  if (button) button.outerHTML = String(themeButton(button.classList.contains("corner") ? "corner" : ""));
}
device.addEventListener("change", show);

// setMode cross-fades the whole page at once, so text never sits on a half-changed background.
export function setMode(value) {
  try { localStorage.setItem("theme", value); } catch {}
  const page = document.documentElement;
  page.classList.add("still");
  const done = () => page.classList.remove("still");
  if (document.startViewTransition && !matchMedia("(prefers-reduced-motion: reduce)").matches) {
    document.startViewTransition(show).finished.finally(done);
  } else {
    show();
    setTimeout(done, 60);
  }
}

actions.theme = (button) =>
  openMenu(button, t("theme.label"), modes.map(([value, name, picture]) => choice("setMode", value, t(name), mode() === value, picture)));
actions.setMode = (button) => {
  closeMenu(true);
  setMode(button.dataset.value);
  for (const other of $$("[data-mode-choice]")) other.setAttribute("aria-pressed", other.dataset.value === button.dataset.value);
};
