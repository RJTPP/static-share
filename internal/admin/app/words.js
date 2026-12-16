// Every word that the app shows comes from words.json. The server uses the same file.

const sections = await (await fetch(new URL("words.json", import.meta.url))).json();

// t("site.wentOff", { name }) fills in {name}. The value of n chooses between one and many.
export function t(key, values = {}) {
  const [section, name] = key.split(".");
  let text = sections[section]?.[name];
  if (text === undefined) {
    console.error("no words for", key);
    return key;
  }
  if (typeof text === "object") text = values.n === 1 ? text.one : text.other;
  return text.replace(/\{(\w+)\}/g, (all, part) => values[part] ?? all);
}

const locale = t("app.locale");
const decimals = new Intl.NumberFormat(locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 });

export const size = (bytes) => {
  if (bytes < 1000) return `${bytes} B`;
  if (bytes < 1e6) return `${Math.round(bytes / 1000)} KB`;
  return bytes < 1e9 ? `${decimals.format(bytes / 1e6)} MB` : `${Math.round(bytes / 1e9)} GB`;
};

export const format = (date, options) => date.toLocaleDateString(locale, options);

export const day = (date) => {
  const now = new Date();
  if (date.toDateString() === now.toDateString()) return t("app.today");
  return format(date, { day: "numeric", month: "long", year: date.getFullYear() === now.getFullYear() ? undefined : "numeric" });
};

export const alphabetical = (a, b) => a.localeCompare(b, locale, { numeric: true });
