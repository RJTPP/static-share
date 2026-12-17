// The help of the template editor. It opens over the editor, at the part that is being written.

import { $, fill, h, raw } from "../html.js";
import { icon } from "../icons.js";
import { t } from "../words.js";
import { paint } from "../code.js";
import { types } from "../render.js";
import snippets from "../snippets.js";
import { actions, dialogs, ticked, toast } from "../ui.js";
import { copyText } from "./site.js";

const languages = { page: "template", style: "css", questions: "json" };

const kinds = () => h`<dl>${types.map((type) => h`<dt><code>${type}</code></dt><dd>${t(`kinds.${type}`)}</dd>`)}</dl>`;
const example = (part, name, code) => h`<div class="snippet"><code>${raw(paint(languages[part], code).trimEnd())}</code><button type="button" class="ib" data-do="copySnippet" data-part="${part}" data-name="${name}" aria-label="${t("help.copy", { what: t(`help.${name}`) })}">${icon("copy")}</button></div>`;

const text = (part) => h`<div class="seg" role="group" aria-label="${t("template.file")}">${Object.keys(snippets).map((name) =>
  h`<button type="button" data-do="helpPart" data-value="${name}" aria-pressed="${String(part === name)}">${t(`template.${name}`)}</button>`)}</div>
<p class="dim">${t(`help.${part}`)}</p>
${Object.entries(snippets[part]).map(([name, code]) => h`<section class="stack t"><h3>${t(`help.${name}`)}</h3>${code ? example(part, name, code) : kinds()}${more[name] && h`<p class="help">${t(more[name])}</p>`}</section>`)}`;
const more = { date: "help.dateMore", list: "help.listMore", rows: "help.rowsMore", colours: "help.coloursMore", asked: "help.askedMore", group: "help.groupMore", designs: "help.designsMore" };

dialogs.templateHelp = (part) => ({
  title: t("help.title"),
  wide: true,
  body: h`<div class="stack l" id="help">${text(part)}</div>`,
  foot: h`<button class="btn soft" data-do="copyHelp">${icon("copy")}${t("help.all")}</button><button class="btn" data-do="close">${t("app.close")}</button>`,
});
actions.helpPart = (button) => {
  const { value } = button.dataset;
  fill($("#help"), text(value));
  $("#dialog .db").scrollTop = 0;
  $(`#help [data-value="${value}"]`).focus();
};
actions.copySnippet = async (button) => {
  if (await copyText(snippets[button.dataset.part][button.dataset.name])) ticked(button);
  else toast(t("check.copyFailed"));
};
