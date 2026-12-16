// How often sites were opened: the chart, and the share of each site.

import { $, fill, h } from "./html.js";
import { icon } from "./icons.js";
import { format, t } from "./words.js";
import { site as find, state } from "./api.js";
import { tile } from "./tile.js";
import { actions } from "./ui.js";

const all = 182; // days that the server sends at most: three months, and the three before

// Days, and the words for the time before.
const ranges = [[7, "opens.week", "opens.weekBefore"], [30, "opens.month", "opens.monthBefore"], [91, "opens.quarter", "opens.quarterBefore"]];
let range = 7;
let picked = null; // the bar that was chosen

const sum = (list) => list.reduce((a, b) => a + b, 0);

// Days are counted from 0, half a year ago, to 181, today. The list of a site ends with today.
const between = (site, from, to) => {
  const start = all - site.opens.length;
  return sum(site.opens.slice(Math.max(0, from - start), Math.max(0, to - start)));
};
const date = (day) => {
  const d = new Date(`${state.today}T12:00:00`);
  d.setDate(d.getDate() - (all - 1) + day);
  return d;
};

export const opened = (site) => site.opens.length > 0;
export const lately = (site) => between(site, all - 7, all);

// bars are days, or weeks when there would be too many.
function bars() {
  const width = range === 91 ? 7 : 1;
  return Array.from({ length: range / width }, (_, i) => {
    const from = all - range + i * width;
    const d = date(from);
    const near = { day: "numeric", month: "short" };
    let short = "";
    if (range === 7) short = format(d, { weekday: "narrow" });
    else if (range === 30 ? i % 7 === 1 : i % 4 === 0) short = format(d, near);
    const long = width === 7 ? t("opens.weekOf", { day: format(d, { day: "numeric", month: "long" }) }) : format(d, { weekday: "short", day: "numeric", month: "long" });
    return { from, to: from + width, short, long };
  });
}

function shown() {
  if (picked === null) return [all - range, all];
  const bar = bars()[picked];
  return [bar.from, bar.to];
}

const number = (n) => {
  const [before, after] = t("opens.count", { n, count: "\n" }).split("\n");
  return h`${before}<b>${n}</b>${after}`;
};

function chart(sites) {
  const list = bars();
  const counts = list.map((bar) => sum(sites.map((site) => between(site, bar.from, bar.to))));
  const top = Math.max(4, ...counts);
  const total = sum(counts);
  const before = sum(sites.map((site) => between(site, all - 2 * range, all - range)));
  const words = t(ranges.find(([days]) => days === range)[2]);
  const more = total - before;
  const note = picked === null
    ? h`<p class="small dim cmp">${before > 0 && (more === 0 ? t("opens.same", { before: words }) : t(more > 0 ? "opens.more" : "opens.fewer", { count: Math.abs(more), before: words }))}</p>`
    : h`<p class="pickd"><button class="ib" data-do="barBy" data-value="-1" aria-label="${t("opens.earlier")}" ${picked === 0 && "disabled"}>${icon("back")}</button><span>${list[picked].long}</span>
<button class="ib" data-do="barBy" data-value="1" aria-label="${t("opens.later")}" ${picked === list.length - 1 && "disabled"}>${icon("next")}</button><button class="btn bare sm" data-do="bar" data-value="">${t("opens.all")}</button></p>`;
  const near = picked ?? list.length - 1;
  return h`<div class="sthead"><p class="count" role="status">${number(picked === null ? total : counts[picked])}</p>
<div class="seg" role="group" aria-label="${t("opens.time")}">${ranges.map(([days, name]) => h`<button data-do="range" data-value="${days}" aria-pressed="${String(range === days)}">${t(name)}</button>`)}</div>${note}</div>
<div class="bars r${range}" role="group" aria-label="${t("opens.chart")}" data-css="--n:${list.length}">${list.map((bar, i) =>
    h`<button data-do="bar" data-value="${i}" aria-pressed="${String(picked === i)}" aria-label="${bar.long}, ${t("opens.count", { n: counts[i], count: counts[i] })}" class="${i === list.length - 1 && "now"}" tabindex="${i === near ? 0 : -1}"><em>${counts[i] || ""}</em><i data-css="height:${counts[i] ? Math.max(6, (counts[i] / top) * 100) : 0}%"></i><span>${bar.short}</span></button>`)}</div>`;
}

// percents are whole numbers that always add up to 100.
export function percents(counts) {
  const total = sum(counts);
  if (!total) return counts.map(() => 0);
  const exact = counts.map((n) => (n / total) * 100);
  const whole = exact.map(Math.floor);
  const left = Math.round(100 - sum(whole));
  for (const [, i] of exact.map((n, i) => [n - whole[i], i]).sort((a, b) => b[0] - a[0]).slice(0, left)) whole[i]++;
  return whole;
}

// parts returns the sites that were opened in the time that is shown, the most opened first, each
// with its count and its percentage.
function parts() {
  const [from, to] = shown();
  const list = state.sites.map((site) => ({ site, n: between(site, from, to) })).filter((one) => one.n).sort((a, b) => b.n - a.n);
  const shares = percents(list.map((one) => one.n));
  return list.map((one, i) => ({ ...one, percent: shares[i] }));
}

function bySite() {
  const list = parts();
  const total = sum(list.map((one) => one.n));
  const rows = list.map(({ site, n, percent }) => h`<li>${tile(site)}<div><p><a href="/sites/${site.id}">${site.name}</a><b>${percent ? `${percent}%` : "<1%"}</b></p>
<span class="meter"><i data-css="width:${(n / total) * 100}%"></i></span><small>${t("opens.count", { n, count: n })}</small></div></li>`);
  return h`<h2>${t("opens.bySite")}</h2>${rows.length ? h`<ul>${rows.slice(0, 5)}</ul>` : h`<p class="dim">${t("opens.none")}</p>`}
${rows.length > 5 && h`<details><summary>${t("opens.moreSites", { n: rows.length - 5 })}${icon("next")}</summary><ul>${rows.slice(5)}</ul></details>`}`;
}

/* words for when it was */

const ago = new Intl.RelativeTimeFormat(t("app.locale"), { numeric: "auto" });
// when says how long ago something was. Days change at midnight, as on a calendar.
export function when(text) {
  const at = new Date(text);
  const minutes = Math.floor((Date.now() - at) / 60000);
  if (minutes < 1) return t("opens.now");
  if (minutes < 60) return ago.format(-minutes, "minute");
  const midnight = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate());
  const days = Math.round((midnight(new Date()) - midnight(at)) / 864e5);
  if (days === 0) return ago.format(-Math.floor(minutes / 60), "hour");
  if (days < 7) return ago.format(-days, "day");
  if (days < 60) return ago.format(-Math.round(days / 7), "week");
  return ago.format(-Math.round(days / 30), "month");
}

const shareLine = (site) => {
  const part = parts().find((one) => one.site.id === site.id);
  return [part && (part.percent ? t("opens.share", { percent: part.percent }) : t("opens.smallShare")), site.last && t("opens.last", { when: when(site.last) })].filter(Boolean).join(" ");
};

/* on the pages */

// opensPanel is for Home, and sitePanel for the page of one site.
export const opensPanel = () => {
  picked = null;
  return h`<div id="opens">${chart(state.sites)}</div>`;
};
export const bySitePanel = () => h`<section class="panel pad bysite" id="by-site">${bySite()}</section>`;
export const sitePanel = (site) => {
  picked = null;
  return h`<section class="panel opens sm">${opened(site)
    ? h`<div id="opens" data-site="${site.id}">${chart([site])}</div><p class="small dim" id="share-line">${shareLine(site)}</p>`
    : h`<p class="count">${t("opens.notYet")}</p>`}</section>`;
};

function redraw(focus) {
  const place = $("#opens");
  const site = place.dataset.site && find(place.dataset.site);
  fill(place, chart(site ? [site] : state.sites));
  if ($("#by-site")) fill($("#by-site"), bySite());
  if (site) $("#share-line").textContent = shareLine(site);
  const next = $(focus, place);
  (next?.disabled ? $(".bars [aria-pressed=true]", place) : next)?.focus({ preventScroll: true });
}
actions.range = (button) => {
  range = Number(button.dataset.value);
  picked = null;
  redraw(`[data-do=range][data-value="${range}"]`);
};
// Pressing the chosen bar again shows everything.
actions.bar = ({ dataset: { value } }) => {
  picked = value === "" || Number(value) === picked ? null : Number(value);
  redraw(value === "" ? ".bars .now" : `.bars [data-value="${value}"]`);
};
actions.barBy = ({ dataset: { value } }) => {
  picked += Number(value);
  redraw(`[data-do=barBy][data-value="${value}"]`);
};

// The bars are one stop for the Tab key. The arrow keys go from one to the next.
document.addEventListener("keydown", (e) => {
  const bar = e.target.closest?.(".bars button");
  if (!bar || !["ArrowLeft", "ArrowRight", "Home", "End"].includes(e.key)) return;
  e.preventDefault();
  const list = [...bar.parentElement.children];
  const at = { ArrowLeft: list.indexOf(bar) - 1, ArrowRight: list.indexOf(bar) + 1, Home: 0, End: list.length - 1 }[e.key];
  if (!list[at]) return;
  bar.tabIndex = -1;
  list[at].tabIndex = 0;
  list[at].focus();
});
