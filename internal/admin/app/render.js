// Fills a template with answers. Everything is escaped, and this is the whole language:
//   {{name}}               an answer
//   {{#name}}...{{/name}}  only if there is an answer, or once for each item
//   {{^name}}...{{/name}}  only if there is none

import { escape } from "./html.js";

const raw = (html) => ({ html });
const two = (n) => String(n).padStart(2, "0");
const iso = (d) => `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;
const later = (value, days) => {
  const d = new Date(`${value}T12:00`);
  d.setDate(d.getDate() + days);
  return iso(d);
};

// A calendar file has its own rules for text.
const calendar = (text) => raw(text.replace(/([\\;,])/g, "\\$1").replace(/\r?\n/g, "\\n"));

function day(value) {
  const d = new Date(`${value}T12:00`);
  if (Number.isNaN(d.getTime())) return null;
  const f = (options) => d.toLocaleDateString("en-GB", options);
  return {
    "": value, day: d.getDate(), weekday: f({ weekday: "long" }), wd: f({ weekday: "short" }), month: f({ month: "long" }),
    short: f({ day: "numeric", month: "long" }), full: f({ weekday: "long", day: "numeric", month: "long" }), compact: value.replace(/-/g, ""),
  };
}

// Only ordinary links are kept, so an answer can never run code.
function address(value) {
  if (/^[^\s@/:]+@[^\s@/:]+\.[^\s@/]+$/.test(value)) return { "": value, href: `mailto:${value}`, host: value };
  const allowed = /^(https?|mailto|tel):/i;
  // "example.com:8080" is an address with a port, and no kind of link.
  const full = allowed.test(value) || /^[a-z][a-z\d+.-]*:/i.test(value) && !/^[\w.-]+:\d/.test(value) ? value : `https://${value}`;
  if (!allowed.test(full)) return null;
  return { "": value, href: full, host: full.replace(/^(https?:\/\/|mailto:|tel:)(www\.)?/i, "").replace(/\/$/, "") };
}

// Arabic, Hebrew, Thai and Indic letters need taller lines.
const tall = /[֐-߿ऀ-໿က-႟ក-៿]/;

// What a page can use of an answer, by the type of its question. "" is the answer itself.
const read = {
  text: (v) => ({
    "": v, length: (v.length > 34 ? "long" : v.length > 18 ? "mid" : "short") + (tall.test(v) ? " tall" : ""),
    slug: v.toLowerCase().replace(/[^a-z0-9]+/g, "-"), ics: calendar(v),
  }),
  long: (v) => ({ "": v, lines: raw(escape(v).replace(/\r?\n/g, "<br>")) }),
  date: day,
  time: (v) => ({ "": v, compact: v.replace(":", "") }),
  // A line can start with a time, such as "18:30 Dinner".
  list: (v) => ({
    "": v,
    items: v.split(/\r?\n/).map((line) => line.trim()).filter(Boolean).map((line) => {
      const m = /^(\d{1,2}[:.]\d{2}(?:\s?[ap]m)?|\d{1,2}\s?[ap]m)\s+(.+)$/i.exec(line);
      return m ? { line, time: m[1], text: m[2] } : { line, time: "", text: line };
    }),
  }),
  choice: (v) => ({ "": v }),
  photo: (v) => ({ "": v }),
  place: (v) => ({ "": v, url: raw(encodeURIComponent(v)) }),
  phone: (v) => ({ "": v, href: `tel:${v.replace(/[^\d+]/g, "")}` }),
  url: address,
  email: address,
};
export const types = [...Object.keys(read), "rows"];

const one = (type, value) => {
  const text = String(value ?? "").trim();
  return text ? read[type](text) : null;
};

export const questionsOf = (template) => template.groups.flatMap((group) => group.questions);

// rowsOf returns the rows that will be on the page. A row counts when its needed parts are there, or
// any part if none is needed.
export function rowsOf(q, answers) {
  const needed = q.cols.filter((c) => c.need);
  return (answers[q.key] || [])
    .filter((row) => (needed.length ? needed.some((c) => row[c.key]) : q.cols.some((c) => row[c.key])))
    .map((row, i) => {
      const item = { n: i + 1, i, date: q.dates && answers[q.dates] ? day(later(answers[q.dates], i)) : null };
      for (const c of q.cols) item[c.key] = one(c.type, row[c.key]);
      return item;
    })
    .filter((item) => needed.every((c) => item[c.key]));
}

function values(template, answers, style) {
  const out = { style: { "": style, [style]: true } };
  for (const q of questionsOf(template)) {
    if (q.if && !answers[q.if]) continue;
    if (q.type !== "rows") {
      const value = one(q.type, answers[q.key]);
      if (value) out[q.key] = value;
      continue;
    }
    const items = rowsOf(q, answers);
    if (items.length) out[q.key] = { items, count: items.length, many: items.length > 1, first: items[0], rest: items.slice(1) };
  }
  // Some things are worked out from several answers.
  const where = [answers.place, answers.address].filter((x) => typeof x === "string" && x).join(", ");
  out.where = { "": where, url: raw(encodeURIComponent(where)), ics: calendar(where) };
  if (out.end?.compact && out.date) {
    out.end.date = later(answers.date, answers.time && answers.end <= answers.time ? 1 : 0).replace(/-/g, "");
  }
  if (out.start) {
    const from = out.start;
    const to = answers.finish > answers.start ? day(answers.finish) : null;
    out.span = !to ? from.full : from.month === to.month ? `${from.day} to ${to.day} ${to.month}` : `${from.day} ${from.month} to ${to.day} ${to.month}`;
  }
  return out;
}

function look(scopes, name) {
  const [first, ...rest] = name.split(".");
  for (let i = scopes.length - 1; i >= 0; i--) {
    const scope = scopes[i];
    if (scope && typeof scope === "object" && Object.hasOwn(scope, first)) return rest.reduce((v, k) => v?.[k], scope[first]);
  }
  return undefined;
}

// parse reads a template once. What an answer holds is put in later and never read as a template.
function parse(text) {
  const root = { parts: [] };
  const open = [root];
  const parts = text.split(/\{\{([#^/]?)([\w.]+)\}\}/);
  root.parts.push(parts[0]);
  for (let i = 1; i < parts.length; i += 3) {
    const [kind, name, after] = parts.slice(i, i + 3);
    const at = open.at(-1);
    if (kind === "/") {
      if (at.name === name) open.pop();
    } else {
      const part = { kind, name, parts: [] };
      at.parts.push(part);
      if (kind) open.push(part);
    }
    open.at(-1).parts.push(after);
  }
  return root.parts;
}

function write(parts, scopes) {
  return parts.map((part) => {
    if (typeof part === "string") return part;
    let value = look(scopes, part.name);
    if (part.kind === "^") return value ? "" : write(part.parts, scopes);
    if (part.kind === "#") {
      if (!value) return "";
      if (Array.isArray(value)) return value.map((item) => write(part.parts, [...scopes, item])).join("");
      return write(part.parts, typeof value === "object" && !("" in value) ? [...scopes, value] : scopes);
    }
    if (value && typeof value === "object" && "" in value) value = value[""];
    if (value === undefined || value === null) return "";
    return value.html !== undefined ? value.html : escape(value);
  }).join("");
}

// render returns one text of the template, such as its page, with the answers in it.
export const render = (text, template, answers, style) => write(parse(text), [values(template, answers, style)]);
