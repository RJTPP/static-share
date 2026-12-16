// Settings.

import { $, h } from "../html.js";
import { icon } from "../icons.js";
import { size, t } from "../words.js";
import { call, state } from "../api.js";
import { actions, busy, cancel, dialogs, field, forms, heading, mode, modes, refuse, shell, toast } from "../ui.js";
import { route } from "../route.js";
import { addressForm } from "./start.js";

const part = (title, body) => h`<section class="set"><h2>${title}</h2>${body}</section>`;

export function settingsPage() {
  const used = state.sites.reduce((all, site) => all + site.size, 0);
  const share = state.free > 0 ? (used / (used + state.free)) * 100 : 0;
  return shell(h`<div class="stack l">${heading(t("settings.title"))}
${part(t("settings.appearance"), h`<div class="panel pad"><div class="seg" role="group" aria-label="${t("settings.appearance")}">${modes.map(([value, name, picture]) =>
    h`<button data-do="setMode" data-mode-choice data-value="${value}" aria-pressed="${String(mode() === value)}">${icon(picture)}${t(name)}</button>`)}</div></div>`)}
${part(t("settings.addressTitle"), addressForm(state.shareUrl))}
${part(t("settings.password"), h`<form class="panel pad stack pair" data-form="password" novalidate>
${field("current", t("settings.current"), { secret: true, more: h`autocomplete="current-password"` })}
${field("password", t("settings.new"), { secret: true, help: t("password.help"), more: h`autocomplete="new-password" data-in="strength"` })}
<div><button class="btn">${t("settings.change")}</button></div></form>`)}
${part(t("settings.storage"), h`<div class="panel pad stack m"><p class="row between"><b>${t("settings.used", { size: size(used) })}</b>${state.free >= 0 && h`<span class="dim">${t("settings.free", { size: size(state.free) })}</span>`}</p><div class="meter"><i data-css="width:max(8px,${share.toFixed(2)}%)"></i></div></div>`)}
${part(t("settings.logout"), h`<div class="panel pad"><button class="btn soft" data-do="dialog" data-name="logout">${icon("logout")}${t("settings.logoutAll")}</button></div>`)}
<div class="row about"><p class="small dim">${t("settings.version", { version: state.version })}</p><a class="ib" href="https://github.com/RJTPP/static-share" target="_blank" rel="noopener" aria-label="${t("settings.github")}" data-tip="${t("settings.github")}">${icon("github")}</a></div></div>`, { here: "/settings" });
}

forms.password = (form, button) => {
  const current = $("#current").value;
  const password = $("#password").value;
  if (!current) return refuse("current", t("settings.currentNeeded"));
  if (password.length < 8) return refuse("password", t("password.short", { n: 8 }));
  return busy(button, async () => {
    await call("POST", "password", { current, password });
    await route.draw();
    toast(t("settings.changed"));
  }, (problem) => refuse(problem.message === t("login.wrong") || problem.status === 429 ? "current" : "password", problem.message));
};

dialogs.logout = () => ({
  title: t("settings.logoutAsk"),
  body: "",
  foot: h`${cancel()}<button class="btn" data-do="logout">${t("settings.logout")}</button>`,
});
actions.logout = (button) => busy(button, async () => {
  await call("POST", "logout");
  history.replaceState(null, "", "/");
  await route.enter("login");
});
