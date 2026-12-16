// Starts the app, finds the page for an address and passes on clicks, typing and forms.

import { $, fill, h } from "./html.js";
import { t } from "./words.js";
import { call, onLoggedOut, refresh, state } from "./api.js";
import { actions, bare, closeDialog, closeMenu, forms, heading, inputs, said, shell, toast } from "./ui.js";
import { holder } from "./stage.js";
import { blind } from "./art.js";
import { poke } from "./star.js";
import * as start from "./pages/start.js";
import { homePage } from "./pages/home.js";
import { sitesPage } from "./pages/sites.js";
import { sitePage } from "./pages/site.js";
import { filesPage } from "./pages/files.js";
import { checkPage, livePage, uploadPage, waysPage } from "./pages/upload.js";
import { codePage, editPage } from "./pages/editor.js";
import { templatesPage } from "./pages/templates.js";
import { templatePage } from "./pages/template.js";
import { answersPage, fillPage } from "./pages/fill.js";
import { settingsPage } from "./pages/settings.js";
import { leaving, route } from "./route.js";

// Each page gets the parts of the address that are in brackets. It returns what to show, or
// undefined when there is no such thing.
const pages = [
  [/^\/$/, homePage],
  [/^\/sites$/, sitesPage],
  [/^\/sites\/([0-9a-f]{16})$/, sitePage],
  [/^\/sites\/([0-9a-f]{16})\/files$/, filesPage],
  [/^\/sites\/([0-9a-f]{16})\/live$/, livePage],
  [/^\/sites\/([0-9a-f]{16})\/edit(?:\/(.+))?$/, editPage],
  [/^\/new$/, waysPage],
  [/^\/new\/upload$/, uploadPage],
  [/^\/new\/code$/, codePage],
  [/^\/new\/template\/([0-9a-z]+)$/, fillPage],
  [/^\/sites\/([0-9a-f]{16})\/answers$/, answersPage],
  [/^\/templates$/, templatesPage],
  [/^\/templates\/new$/, templatePage],
  [/^\/templates\/([0-9a-f]{16})$/, templatePage],
  [/^\/check\/([0-9a-f]{16})$/, checkPage],
  [/^\/settings$/, settingsPage],
];

let session = "login";
let expired = false;
let drawn = ""; // the address of the page on the screen
let latest = 0;

const lost = () => shell(h`<div class="col"><div class="empty low">${holder("lost", "lost", blind)}${heading(t("error.notFound"))}<a class="btn" href="/">${t("error.goHome")}</a></div></div>`);
const broken = (problem) => shell(h`<div class="col"><div class="empty low">${holder("lost", "lost", blind)}${heading(t("error.title"))}<p class="dim">${problem.message}</p><button class="btn" data-do="again">${t("app.retry")}</button></div></div>`);

async function find(path) {
  if (session === "setup") return start.setupPage();
  if (session === "login") return start.loginPage(expired);
  if (!state.shareUrl) return start.addressPage();
  for (const [pattern, page] of pages) {
    const match = pattern.exec(path);
    if (match) return (await page(...match.slice(1))) || lost();
  }
  return lost();
}

// draw shows the page of the current address. With stay, the owner keeps their place on it.
async function draw({ stay = false } = {}) {
  const mine = ++latest;
  const path = location.pathname;
  let page;
  try {
    page = await find(path);
  } catch (problem) {
    if (problem.status === 401) return;
    if (problem.status === undefined) console.error(problem);
    page = problem.status === 404 ? lost() : broken(problem);
  }
  if (mine !== latest) return; // another page was opened meanwhile
  closeMenu();
  const y = scrollY;
  const first = !drawn;
  if (!stay) closeDialog(null);
  fill($("#root"), page);
  drawn = path;
  const title = $("#root h1");
  document.title = title ? t("app.page", { page: title.textContent }) : t("app.name");
  if (stay) {
    scrollTo(0, y);
  } else {
    scrollTo(0, 0);
    // A screen reader then starts with the new page.
    if (!first) ($("#root [autofocus]") || title)?.focus({ preventScroll: true });
  }
  document.dispatchEvent(new CustomEvent("drawn"));
}

route.draw = draw;
// After a login the lists still have to be asked for. On the first load they come with the session.
route.enter = async (where, lists) => {
  session = where;
  if (session === "in") {
    if (lists) Object.assign(state, lists);
    else await refresh();
    if (await start.ownZone()) await refresh();
  }
  await draw();
};

onLoggedOut(() => {
  if (session !== "in") return;
  session = "login";
  expired = true;
  draw();
});

Object.assign(actions, {
  poke,
  again: async () => { await begin(); },
});

/* what the owner does */

document.addEventListener("click", (e) => {
  const button = e.target.closest("[data-do]");
  const inMenu = e.target.closest(".menu");
  if (!inMenu && button?.getAttribute("aria-haspopup") !== "menu") closeMenu();
  if (button && !button.disabled) {
    if (button.tagName !== "A") e.preventDefault();
    actions[button.dataset.do](button);
    return;
  }
  const link = e.target.closest("a[href^='/']");
  if (!link || link.target || link.hasAttribute("download") || e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  route.go(link.getAttribute("href"));
});

const isFile = (e) => e.type === "file";
const answers = (e) => ["radio", "checkbox", "file"].includes(e.type) || e.tagName === "SELECT";
document.addEventListener("input", (e) => {
  if (e.target.getAttribute("aria-invalid") === "true" && !e.target.dataset.in) e.target.setAttribute("aria-invalid", "false");
  if (e.target.dataset.in && !answers(e.target)) inputs[e.target.dataset.in](e.target);
});
document.addEventListener("change", (e) => {
  if (!e.target.dataset.in || !answers(e.target)) return;
  inputs[e.target.dataset.in](e.target, isFile(e.target) ? [...e.target.files] : undefined);
});
document.addEventListener("submit", (e) => {
  e.preventDefault();
  forms[e.target.dataset.form](e.target, $("button.btn:not(.bare):not([type=button])", e.target));
});

// Files can be dropped on any area that takes them.
for (const type of ["dragenter", "dragover"]) {
  document.addEventListener(type, (e) => {
    e.preventDefault(); // a file that misses the area must not replace the page
    e.target.closest?.("[data-drop]")?.classList.add("over");
  });
}
for (const type of ["dragleave", "drop"]) {
  document.addEventListener(type, (e) => {
    if (type === "drop") e.preventDefault();
    const area = e.target.closest?.("[data-drop]");
    if (!area) return;
    area.classList.remove("over");
    const input = $("input[type=file]", area);
    if (type === "drop" && e.dataTransfer.files.length) inputs[input.dataset.in](input, [...e.dataTransfer.files]);
  });
}

addEventListener("popstate", () => {
  if (leaving.ask(location.pathname)) {
    history.pushState(null, "", drawn); // stay here until the owner has answered
    return;
  }
  draw();
});
addEventListener("beforeunload", (e) => { if (leaving.unsaved()) e.preventDefault(); });
document.addEventListener("touchstart", () => {}, { passive: true }); // lets iPhones show a press

// A tab that was away for a while shows what is true now.
let seen = Date.now();
document.addEventListener("visibilitychange", async () => {
  if (document.hidden || session !== "in" || Date.now() - seen < 30000 || leaving.unsaved()) return;
  seen = Date.now();
  try { await refresh(); } catch { return; }
  if (/^\/(sites(\/[0-9a-f]{16})?)?$/.test(location.pathname) && !$("dialog[open], .menu")) draw({ stay: true });
});
addEventListener("offline", () => toast(t("error.offline")));

async function begin() {
  try {
    const found = await call("GET", "session");
    await route.enter(found.state, found.lists);
  } catch (problem) {
    if (problem.status === undefined) console.error(problem);
    fill($("#root"), bare(h`<div class="txt">${heading(t("error.title"))}<p class="dim">${problem.message}</p></div><button class="btn" data-do="again">${t("app.retry")}</button>`));
  }
}
await begin();
said();
