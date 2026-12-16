// A text box with colours and line numbers. The text box is an ordinary one, so typing, copying,
// undo and phone keyboards work as usual. The colours are a second layer behind it.

import { $, $$, escape, fill, h, raw } from "./html.js";

const blank = /\{\{[#^/]?[\w.]+\}\}/.source; // a place for an answer in a template

const quoted = `"(?:\\\\.|[^"\\\\\\n])*"?`;
const single = `'(?:\\\\.|[^'\\\\\\n])*'?`;
const reserved = "const let var function return if else for while do switch case break continue new class extends import export from default async await try catch finally throw of in typeof this null true false undefined".split(" ").join("|");

// What to colour in each language, the first match first: key, string, number, comment, blank.
const rules = {
  html: {
    comment: "<!--[\\s\\S]*?(?:-->|$)",
    key: "<!?/?[A-Za-z][\\w-]*|/?>",
    string: `"[^"]*"?|'[^'\\n]*'(?=[\\s/>])`,
    number: "[\\w:-]+(?==[\"'])",
  },
  template: {
    comment: "<!--[\\s\\S]*?(?:-->|$)",
    blank,
    key: "<!?/?[A-Za-z][\\w-]*|/?>",
    string: `"(?:${blank}|[^"\\n])*"?`,
    number: "[\\w:-]+(?==)",
  },
  css: {
    comment: "/\\*[\\s\\S]*?(?:\\*/|$)",
    string: `${quoted}|${single}`,
    key: "--[\\w-]+|[\\w-]+(?=\\s*:[^{}]*[;}])|@[\\w-]+",
    number: "#[\\da-fA-F]{3,8}\\b|-?(?:\\d+\\.?\\d*|\\.\\d+)(?:%|[a-z]+)?",
  },
  js: {
    comment: "//[^\\n]*|/\\*[\\s\\S]*?(?:\\*/|$)",
    string: `${quoted}|${single}|\`(?:\\\\[\\s\\S]|[^\`\\\\])*\`?`,
    key: `\\b(?:${reserved})\\b`,
    number: "\\b\\d[\\d_]*\\.?\\d*\\b",
  },
  json: {
    key: `"(?:\\\\.|[^"\\\\\\n])*"(?=\\s*:)`,
    string: quoted,
    number: "-?\\d+\\.?\\d*|\\b(?:true|false|null)\\b",
  },
};
const ready = Object.fromEntries(Object.entries(rules).map(([language, parts]) =>
  [language, { names: Object.keys(parts), all: new RegExp(Object.values(parts).map((part) => `(${part})`).join("|"), "g") }]));

const languages = { html: "html", htm: "html", svg: "html", xml: "html", css: "css", js: "js", mjs: "js", json: "json", webmanifest: "json" };
export const languageOf = (name) => languages[name.split(".").pop().toLowerCase()] || "text";

const mark = (name, text) => `<i class="k-${name}">${text}</i>`;

function coat(language, text) {
  const { names, all } = ready[language];
  let out = "";
  let at = 0;
  for (const match of text.matchAll(all)) {
    const name = names[match.slice(1).findIndex((part) => part !== undefined)];
    let part = escape(match[0]);
    if (name === "string" && language === "template") part = part.replace(new RegExp(blank, "g"), (b) => mark("blank", b));
    out += escape(text.slice(at, match.index)) + mark(name, part);
    at = match.index + match[0].length;
  }
  return out + escape(text.slice(at));
}

const longest = 40000; // beyond this the colours would make typing slow

// paint returns the text with its colours, or null for text without any.
export function paint(language, text) {
  if (text.length > longest || !ready[language]) return null;
  if (language !== "html") return `${coat(language, text)}\n`;
  // A page can hold its style and script, and those have their own colours.
  return `${text.split(/(<style\b[^>]*>[\s\S]*?<\/style>|<script\b[^>]*>[\s\S]*?<\/script>)/i).map((part, i) => {
    if (i % 2 === 0) return coat("html", part);
    const from = part.indexOf(">") + 1;
    const to = part.lastIndexOf("</");
    return coat("html", part.slice(0, from)) + coat(/^<style/i.test(part) ? "css" : "js", part.slice(from, to)) + coat("html", part.slice(to));
  }).join("")}\n`;
}

// codeBox shows text to edit. name says what it is, for a screen reader.
export const codeBox = (text, language, name) => h`<div class="codebox"><div class="under" aria-hidden="true"><pre class="paint"></pre><pre class="nums"></pre></div>
<textarea class="code" id="code" data-in="code" data-language="${language}" wrap="off" spellcheck="false" autocapitalize="none" autocomplete="off" aria-label="${name}" aria-describedby="edit-problem">${`\n${text}`}</textarea></div>`;

// colour brings the colours and the line numbers up to date with the text.
export function colour() {
  const code = $("#code");
  if (!code) return;
  const box = code.parentNode;
  const colours = paint(code.dataset.language, code.value);
  box.classList.toggle("plain", colours === null);
  fill($(".paint", box), raw(colours || ""));
  const lines = code.value.split("\n").length;
  const numbers = $(".nums", box);
  if (numbers.childElementCount !== lines) {
    fill(numbers, Array.from({ length: lines }, (_, i) => h`<span>${i + 1}</span>`));
    box.style.setProperty("--w", Math.max(2, String(lines).length));
  }
  follow(code);
}

function follow(code) {
  $(".paint", code.parentNode).style.translate = `${-code.scrollLeft}px ${-code.scrollTop}px`;
  $(".nums", code.parentNode).style.translate = `0 ${-code.scrollTop}px`;
}
document.addEventListener("scroll", (e) => { if (e.target.id === "code") follow(e.target); }, true);

// point marks a line with a mistake, and goes there if it should.
export function point(line, go = false) {
  const code = $("#code");
  if (!code) return;
  code.setAttribute("aria-invalid", line !== null);
  const numbers = $(".nums", code.parentNode);
  for (const other of $$(".off", numbers)) other.classList.remove("off");
  if (line) numbers.children[line - 1]?.classList.add("off");
  if (!go) return;
  code.focus();
  if (!line) return;
  const lines = code.value.split("\n");
  const start = lines.slice(0, line - 1).join("\n").length + (line > 1 ? 1 : 0);
  code.setSelectionRange(start, start + lines[line - 1].length);
  code.scrollTop = Math.max(0, (line - 4) * parseFloat(getComputedStyle(code).lineHeight));
}

// AI assistants put code between marks like ```html. They are taken off when pasting.
export function withoutFence(text) {
  const match = /^\s*```[\w-]*[ \t]*\r?\n([\s\S]*?)\r?\n?```\s*$/.exec(text);
  return match ? `${match[1]}\n` : text;
}
document.addEventListener("paste", (e) => {
  if (e.target.id !== "code") return;
  const text = e.clipboardData.getData("text/plain");
  const clean = withoutFence(text);
  if (clean === text) return;
  e.preventDefault();
  document.execCommand("insertText", false, clean); // the browser can undo this one
});
