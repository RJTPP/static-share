// The gallery of templates.

import { h } from "../html.js";
import { t } from "../words.js";
import { actions, heading, shell } from "../ui.js";
import { canvas, examples, loadTemplates, templates } from "../templates.js";
import { route } from "../route.js";

let kind = "all";

// example shows a template in one of its designs with its own example answers.
export const sample = (one, options, style = one.styles[0][0]) => {
  const answers = examples(one);
  return canvas(() => ({ template: one, answers, style }), options);
};

export async function templatesPage() {
  await loadTemplates();
  const kinds = ["all", "personal", "work"];
  const list = templates.filter((one) => kind === "all" || one.kind === kind);
  return shell(h`<div class="stack l"><div class="row between">${heading(t("templates.title"))}</div>
<div class="chips" role="group" aria-label="${t("templates.kind")}">${kinds.map((value) => h`<button data-do="templateKind" data-value="${value}" aria-pressed="${String(kind === value)}">${t(`templates.${value}`)}</button>`)}</div>
<ul class="gal">${list.map(card)}</ul></div>`, { here: "/templates" });
}

const card = (one) => h`<li class="card"><div aria-hidden="true" inert>${sample(one, { name: "thumb" })}</div>
<div class="txt"><div class="stack t"><h2><a href="/new/template/${one.id}">${one.name}</a></h2><p class="small dim">${one.about}</p></div></div></li>`;

actions.templateKind = async (button) => {
  kind = button.dataset.value;
  await route.draw({ stay: true });
  document.querySelector(`[data-do=templateKind][data-value=${kind}]`).focus();
};
