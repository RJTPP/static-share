// The templates, and the small frames that show them with answers.

import { $$, h } from "./html.js";
import { call, part } from "./api.js";
import { fit } from "./preview.js";
import { questionsOf, render } from "./render.js";
import { t } from "./words.js";
import { toast } from "./ui.js";

const here = (name) => new URL(name, import.meta.url).href;
const version = import.meta.url.split("/").at(-2); // of the app: /static/<version>/templates.js

export let shared = {};
export let templates = [];
let loading = null;

// loadTemplates asks the server once, and again when the list has changed.
export function loadTemplates(again = false) {
  if (again) {
    loading = null;
    known.clear(); // a template can have new pictures
  }
  loading ??= call("GET", "templates").then((answer) => {
    ({ shared, templates } = answer);
    for (const name of answer.drawings) drawings.add(name);
  }, (problem) => {
    loading = null;
    throw problem;
  });
  return loading;
}
export const template = (id) => templates.find((one) => one.id === id);

// The answers that the app shows as an example.
export function examples(one) {
  const picture = (path) => (one.pictures?.includes(path) ? `example/${one.id}/${path}` : drawings.has(path) ? path : "");
  const answers = {};
  for (const q of questionsOf(one)) {
    let value = structuredClone(q.sample) ?? (q.type === "rows" ? [] : "");
    if (q.type === "photo") value = picture(value);
    if (q.type === "rows") {
      value = Array.isArray(value) ? value.filter((row) => row && typeof row === "object") : [];
      for (const c of q.cols.filter((one) => one.type === "photo")) for (const row of value) row[c.key] = picture(row[c.key]);
    }
    answers[q.key] = value;
  }
  return answers;
}

// Example pictures come from the app until they are published. Its drawings are named samples/..., and
// the pictures of an own template example/<id>/... A site gets its own copy of those that the owner
// leaves in, in photos/example/, so they are still known as examples when the answers are changed.
export const fromApp = (path) => typeof path === "string" && /^(samples|example)\//.test(path);
export const isExample = (path) => fromApp(path) || typeof path === "string" && path.startsWith("photos/example/");
// The names in an own template can hold anything, and some signs mean something in an address.
export const publishedName = (path) => `photos/example/${path.replace(/^example\/\w+\//, "").replace(/[^\p{L}\p{M}\p{N}./-]/gu, (sign) => `_${sign.codePointAt(0).toString(16)}_`)}`;
const kinds = { svg: "image/svg+xml", png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", gif: "image/gif", webp: "image/webp", avif: "image/avif" };
const drawings = new Set(); // the names of the app's own ones, from the server
const known = new Map();

// source is the address of an example picture. A template can name anything, and what is fetched here
// is given to its script, so only names that the server listed have an address.
function source(path) {
  if (drawings.has(path)) return here(path);
  const [, id, name] = /^example\/(\w+)\/(.+)$/.exec(path) || [];
  return id && template(id)?.pictures?.includes(name) ? `/api/templates/${id}/pictures/${part(name)}` : null;
}
export const typeOf = (path) => kinds[path.split(".").pop().toLowerCase()];
export function example(path) {
  const type = typeOf(path);
  const from = type && source(path);
  if (!from) return null;
  if (!known.has(path)) {
    const loading = fetch(from).then((r) => (r.ok ? r.blob() : null), () => null).then((blob) => blob && new Blob([blob], { type }));
    loading.then((blob) => { if (!blob) known.delete(path); }); // the next one asks again
    known.set(path, loading);
  }
  return known.get(path);
}

// Everything that a template needs besides its answers.
export const styleOf = (one) => [shared.base, ...one.uses.map((name) => shared[name])].map((part) => part?.css || "").concat(one.css).join("\n");
export const scriptOf = (one) => one.uses.map((name) => shared[name]?.js || "").concat(one.js).filter(Boolean).join("\n");

let font = null;
const inlineFont = () => {
  font ??= fetch("/_static-share/font.woff2").then((r) => r.blob()).then((blob) => new Promise((done) => {
    const reader = new FileReader();
    reader.onload = () => done(reader.result);
    reader.readAsDataURL(blob);
  }));
  return font;
};

/* the frames */

// canvas shows a template. what returns { template, answers, style, pictures }, and is asked again
// each time repaint is called. Pictures are a Map from a name to its Blob.
const shown = new Map();
let count = 0;
export function canvas(what, { width = 1280, name = "", live = false } = {}) {
  const key = String(++count);
  shown.set(key, what);
  return h`<div class="canvas fr ${name}" data-canvas="${key}" data-width="${width}" ${live && "data-live"}></div>`;
}

const ready = new WeakMap(); // a frame that has loaded, and the pictures it has

async function paint(frame) {
  const what = shown.get(frame.parentNode?.dataset.canvas);
  if (!what || !ready.has(frame)) return;
  const { template: one, answers, style, pictures = new Map() } = what();
  let page;
  try {
    page = render(one.page, one, answers, style);
  } catch (problem) { // one template with a mistake must not hide the others
    console.warn(problem);
    return;
  }
  const css = styleOf(one).replace(/url\(["']?font\.woff2["']?\)/g, `url(${await inlineFont()})`);
  const known = ready.get(frame);
  const send = [];
  for (const [, path] of page.matchAll(/<img[^>]*\bsrc="([^"]+)"/g)) {
    if (known.has(path)) continue;
    const blob = fromApp(path) ? await example(path) : pictures.get(path);
    if (!blob) continue;
    known.add(path);
    send.push([path, blob]);
  }
  frame.contentWindow?.postMessage({ id: one.id, page, css, js: scriptOf(one), pictures: send }, "*");
}

export function repaint(within = document) {
  for (const frame of $$("[data-canvas] iframe", within)) paint(frame);
}

new MutationObserver(() => {
  for (const place of $$("[data-canvas]:empty")) {
    const frame = document.createElement("iframe");
    frame.setAttribute("sandbox", "allow-scripts");
    frame.title = "live" in place.dataset ? t("edit.preview") : "";
    if (!frame.title) frame.tabIndex = -1;
    frame.src = `/frame?v=${version}`;
    let loaded = false;
    frame.addEventListener("load", () => { // a script in a template went to another page: tell it nothing more
      if (loaded) shown.delete(place.dataset.canvas);
      loaded = true;
    });
    place.append(frame);
    fit.observe(place);
  }
  // What is not on the page any more can be forgotten.
  for (const key of shown.keys()) if (Number(key) < count - 60 && !document.querySelector(`[data-canvas="${key}"]`)) shown.delete(key);
}).observe(document.body, { childList: true, subtree: true });

addEventListener("message", (e) => {
  const frame = $$("[data-canvas] iframe").find((f) => f.contentWindow === e.source);
  if (!frame || !e.data) return;
  if (e.data.frame === "ready" && !ready.has(frame)) { // only the first time, before a template runs
    ready.set(frame, new Set());
    paint(frame).then(() => setTimeout(() => frame.classList.add("on"), 40));
  } else if (typeof e.data.link === "string") {
    toast(whatItDoes(e.data.link));
  }
});

// A preview sends no messages and opens no pages. It says what would happen instead.
function whatItDoes(link) {
  const text = /[?&](?:body|text)=([^&]*)/.exec(link);
  if (/\.ics$/.test(link)) return t("fill.calendar");
  if (text) {
    try { return t("fill.message", { text: decodeURIComponent(text[1]) }); } catch {}
  }
  if (link.startsWith("tel:")) return t("fill.calls", { to: link.slice(4) });
  if (link.startsWith("mailto:")) return t("fill.writes", { to: link.slice(7) });
  return t("fill.opens", { to: link });
}
