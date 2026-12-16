// Finds the first mistake in a template and says where it is, in words.

import { t } from "./words.js";
import { types } from "./render.js";

// Names that a page can use and that belong to no question.
const always = ["style", "where", "span", "n", "i", "date", "first", "rest", "items", "count", "many", "line", "time", "text", "end"];

// readQuestions returns the JSON of the questions, or the mistake in it.
export function readQuestions(text) {
  try {
    return { value: JSON.parse(text) };
  } catch (error) {
    const at = /position (\d+)/.exec(error.message) || /line (\d+)/.exec(error.message);
    if (!at) return { mistake: { file: "questions", text: t("template.badJSON") } };
    const line = error.message.includes("position") ? text.slice(0, Number(at[1])).split("\n").length : Number(at[1]);
    return { mistake: { file: "questions", line, text: t("template.badLine", { line }) } };
  }
}

// mistakeIn looks at the page and the questions. It returns { file, line, text }, or null.
export function mistakeIn(page, questions, value) {
  const wrong = (key, values, line) => ({ file: "questions", line, text: t(`template.${key}`, values) });
  const lineOf = (name, found) => questions.split("\n").findIndex((l) => l.includes(`"${name}"`) && l.includes(JSON.stringify(found))) + 1 || undefined;

  if (!Array.isArray(value?.groups) || !value.groups.length) return wrong("noQuestions");
  if (!Array.isArray(value.styles) || !value.styles.length) return wrong("noStyle");
  if (!value.styles.every((s) => Array.isArray(s) && s.length === 2 && /^[a-z][a-z0-9-]*$/.test(s[0]) && s[1] && typeof s[1] === "string")) return wrong("badStyle", {}, lineOf("styles", value.styles));

  const keys = new Set(always);
  for (const group of value.groups) {
    if (!group?.name || !Array.isArray(group.questions) || !group.questions.length) return wrong("badGroup");
    for (const q of group.questions) {
      if (!q?.key) return wrong("noKey", { name: group.name });
      if (!types.includes(q.type)) return wrong("badType", { type: q.type ?? "" }, lineOf("type", q.type));
      const cols = Array.isArray(q.cols) ? q.cols : [];
      if (q.type === "rows" && (!q.item || !cols.length || !cols.every((c) => c?.key && types.includes(c.type) && !["rows", "choice"].includes(c.type)))) return wrong("badRows", { key: q.key }, lineOf("key", q.key));
      if (q.type === "choice" && !(Array.isArray(q.options) && q.options.length && q.options.every((o) => Array.isArray(o) && o.length === 2))) return wrong("badChoice", { key: q.key }, lineOf("key", q.key));
      keys.add(q.key);
      for (const c of cols) keys.add(c.key);
    }
  }

  const open = [];
  const lineAt = (index) => page.slice(0, index).split("\n").length;
  const onPage = (key, name, index) => ({ file: "page", line: lineAt(index), text: t(`template.${key}`, { name }) });
  for (const match of page.matchAll(/\{\{([#^/]?)([\w.]+)\}\}/g)) {
    const [, kind, name] = match;
    if (kind === "/") {
      if (open.pop()?.name !== name) return onPage("notOpen", name, match.index);
      continue;
    }
    if (!keys.has(name.split(".")[0])) return onPage("unknown", name, match.index);
    if (kind && open.some((one) => one.name === name)) return onPage("notClosed", name, open.find((one) => one.name === name).index);
    if (kind) open.push({ name, index: match.index });
  }
  const last = open.pop();
  return last ? onPage("notClosed", last.name, last.index) : null;
}
