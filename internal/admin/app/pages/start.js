// The first visit and the login.

import { $, fill, h } from "../html.js";
import { icon } from "../icons.js";
import { t } from "../words.js";
import { call, state } from "../api.js";
import { move, star } from "../star.js";
import { actions, bare, busy, cancel, dialogs, field, forms, heading, inputs, message, openDialog, refuse, sayLater, toast } from "../ui.js";
import { route } from "../route.js";

// door is a small form with the star on top, which closes its eyes while a password is typed.
const door = (name, body, more) =>
  h`<form class="panel pad stack perch at-door" data-form="${name}" novalidate ${more}>${star("happy", "door")}${body}</form>`;

const newPassword = h`autocomplete="new-password" data-in="strength"`;

export const setupPage = () => bare(h`
<div class="txt">${heading(t("setup.title"))}<p class="dim">${t("setup.text")}</p></div>
${door("setup", h`${field("password", t("login.password"), { secret: true, help: t("password.help"), more: newPassword })}<button class="btn">${t("setup.button")}</button>`)}`);

forms.setup = (form, button) => {
  const password = $("#password").value;
  if (password.length < 8) return refuse("password", t("password.short", { n: 8 }));
  return busy(button, async () => {
    await call("POST", "setup", { password });
    await ownZone();
    history.replaceState(null, "", "/");
    await route.enter("in");
  }, (problem) => (problem.status === 409 ? route.enter("login") : refuse("password", problem.message)));
};

export const loginPage = (expired) => bare(h`
<div class="txt">${heading(t("login.title"))}${expired && h`<p class="dim">${t("login.expired")}</p>`}</div>
${door("login", h`<div id="login-note"></div>${field("password", t("login.password"), { secret: true, more: h`autocomplete="current-password" autofocus` })}<button class="btn">${t("login.button")}</button><button type="button" class="btn bare" data-do="dialog" data-name="forgot">${t("login.forgot")}</button>`)}`);

forms.login = (form, button) => {
  const password = $("#password").value;
  if (!password) return refuse("password", t("login.needed"));
  return busy(button, async () => {
    await call("POST", "login", { password });
    await ownZone();
    await route.enter("in");
  }, (problem) => {
    if (problem.status === 429) {
      fill($("#login-note"), h`<p class="note miss" role="alert">${icon("clock")}<span>${problem.message}</span></p>`);
      return;
    }
    refuse("password", problem.message);
    $("#password").select();
    move($(".at-door .peek"), "shake", 700);
  });
};

// Days are counted in the owner's time zone. Only the browser knows it.
const ownZone = () => call("PUT", "settings", { timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC" }).catch(() => {});

dialogs.forgot = () => {
  const [before, after] = t("login.forgotText").split("{command}");
  return {
    title: t("login.forgot"),
    body: h`<p>${before}<code>docker compose exec admin /static-share forget-password</code>${after}</p>`,
    foot: h`<button class="btn" data-do="close">${t("app.close")}</button>`,
  };
};

/* the share address */

const addressField = (label, value, help) =>
  field("address", label, { type: "url", value, help, more: h`inputmode="url" autocapitalize="none" spellcheck="false" autocomplete="off" data-in="address"` });

// A guess: the admin's address without "-admin" or "admin.".
function guess() {
  const host = location.host.replace(/^admin\./, "").replace(/-admin(?=\.)/, "");
  return host === location.host || /localhost|^[\d.:]+$/.test(host) ? "" : `${location.protocol}//${host}`;
}

export const addressPage = () => bare(h`
<div class="txt">${heading(t("address.title"))}</div>
${door("address", h`${addressField(t("address.label"), guess(), t("address.later"))}<button class="btn">${t("address.continue")}</button>`)}`);

export const addressForm = (url) => h`<form class="panel pad stack" data-form="address" data-saved="${url}" novalidate>
${addressField(t("settings.addressLabel"), url)}
<div class="row"><button class="btn">${t("app.save")}</button><button type="button" class="btn soft" data-do="testAddress">${t("settings.test")}</button></div></form>`;

inputs.address = () => {
  message("address", "");
  const button = $("[data-form=address] .btn");
  if (!button.dataset.anyway) return;
  delete button.dataset.anyway;
  button.textContent = t($("[data-form=address]").dataset.saved ? "app.save" : "address.continue");
};

const typed = () => {
  const value = $("#address").value.trim().replace(/\/+$/, "");
  return value && !value.includes("://") ? `https://${value}` : value;
};

// reach asks a page that can do nothing else whether an address answers: yes, other or no.
function reach(url) {
  return new Promise((resolve) => {
    const frame = document.createElement("iframe");
    frame.hidden = true;
    frame.src = "/reach";
    const end = (found) => {
      removeEventListener("message", hear);
      clearTimeout(limit);
      frame.remove();
      resolve(found);
    };
    const hear = (e) => {
      if (e.source !== frame.contentWindow) return;
      if (e.data.reach === "ready") frame.contentWindow.postMessage({ url }, "*");
      else end(["yes", "other"].includes(e.data.found) ? e.data.found : "no");
    };
    const limit = setTimeout(end, 18000, "no");
    addEventListener("message", hear);
    document.body.append(frame);
  });
}
// wrong says what is the matter with an address, before anybody is asked about it.
function wrong(url) {
  try {
    const { hostname, pathname, search, hash } = new URL(url);
    if (pathname !== "/" || search || hash) return t("address.path");
    return hostname === location.hostname ? t("address.same") : "";
  } catch {
    return t("address.bad");
  }
}

actions.testAddress = (button) => {
  const url = typed();
  if (wrong(url)) return refuse("address", wrong(url));
  return busy(button, async () => {
    const found = await reach(url);
    message("address", t(`address.${found}`), found === "yes");
  });
};

forms.address = (form, button) => {
  const url = typed();
  const saved = form.dataset.saved;
  if (wrong(url)) return refuse("address", wrong(url));
  if (saved && url === saved) return toast(t("app.saved"));
  let found = button.dataset.anyway ? "yes" : "";
  return busy(button, async () => {
    found ||= await reach(url);
    if (found !== "yes") return;
    if (saved) openDialog("address", url);
    else await saveAddress(url);
  }).then(() => {
    if (found === "yes" || !button.isConnected) return;
    // An address that does not answer yet can still be right, so a second press saves it.
    message("address", t(`address.${found}`));
    button.textContent = t(saved ? "address.saveAnyway" : "address.anyway");
    button.dataset.anyway = "yes";
  });
};

dialogs.address = (url) => ({
  title: t("address.changeTitle"),
  body: h`<p>${t("address.changeText")}</p>`,
  foot: h`${cancel()}<button class="btn" data-do="changeAddress" data-url="${url}">${t("address.changeButton")}</button>`,
});

async function saveAddress(url) {
  try {
    await call("PUT", "settings", { shareUrl: url });
  } catch (problem) {
    if (problem.status !== 422) throw problem;
    $("#dialog").close();
    refuse("address", problem.message);
    return;
  }
  // The page may show previews only from the address it was loaded with, so it loads again.
  if (state.shareUrl) sayLater(t("address.changed"));
  location.reload();
}

actions.changeAddress = (button) => busy(button, () => saveAddress(button.dataset.url));
