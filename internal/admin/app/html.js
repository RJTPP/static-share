// Builds pages from text. Every value is escaped unless it is itself made by h, so a site's name or
// anything else that was typed can never become part of the page.

class Html {
  constructor(text) { this.text = text; }
  toString() { return this.text; }
}

const marks = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };
export const escape = (value) => String(value).replace(/[&<>"']/g, (c) => marks[c]);

const put = (value) => {
  if (value === undefined || value === null || value === false || value === true) return "";
  if (Array.isArray(value)) return value.map(put).join("");
  return value instanceof Html ? value.text : escape(value);
};

// h`<p>${name}</p>`
export const h = (parts, ...values) =>
  new Html(parts.reduce((all, part, i) => all + part + (i < values.length ? put(values[i]) : ""), ""));

// raw marks text from our own files as safe. Never give it anything that was typed or uploaded.
export const raw = (text) => new Html(text);

// fill puts a page into an element. The page's policy forbids style attributes, so a style that is
// worked out, such as the width of a bar, is written as data-css and set here.
export function fill(element, page) {
  element.innerHTML = put(page);
  for (const e of element.querySelectorAll("[data-css]")) {
    e.style.cssText = e.dataset.css;
    delete e.dataset.css;
  }
}

export const $ = (selector, from = document) => from.querySelector(selector);
export const $$ = (selector, from = document) => [...from.querySelectorAll(selector)];
