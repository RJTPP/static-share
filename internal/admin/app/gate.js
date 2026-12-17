// The choice of who can open a site, as it appears in several forms.

import { $, $$, h } from "./html.js";
import { t } from "./words.js";
import { field, inputs, refuse } from "./ui.js";

// gateFields shows the choice. gate is what is set now.
export function gateFields(gate) {
  const kind = gate?.kind || "anyone";
  const option = (value) => h`<label class="opt"><input class="radio" type="radio" name="gate" value="${value}" ${kind === value && "checked"} data-in="gate"><span>${t(`gate.${value}`)}</span></label>`;
  const sub = (value, body) => h`<div class="sub" data-for="${value}" ${kind !== value && "hidden"}>${body}</div>`;
  return h`<fieldset class="gate"><legend class="sr">${t("gate.title")}</legend>
${option("anyone")}
${option("password")}
${sub("password", field("gate-password", t("gate.passwordLabel"), { secret: true, max: 200, help: kind === "password" && t("gate.keep"), more: h`autocomplete="new-password"` }))}
${option("question")}
${sub("question", h`${field("gate-question", t("gate.questionLabel"), { value: gate?.question, max: 200, more: h`placeholder="${t("gate.questionExample")}"` })}
${field("gate-answer", t("gate.answerLabel"), { max: 200, help: t(kind === "question" ? "gate.keep" : "gate.answerHelp"), more: h`autocomplete="off"` })}
<label class="row between exact"><span>${t("gate.exact")}</span><input class="sw" type="checkbox" role="switch" id="gate-exact" ${gate?.exact && "checked"}></label>`)}
<div class="sub all" data-from ${kind === "anyone" && "hidden"}>${field("gate-from", t("gate.from"), { optional: true, max: 60, value: gate?.from, help: t("gate.fromHelp") })}</div></fieldset>`;
}

inputs.gate = (input) => {
  const form = input.closest(".gate");
  for (const part of $$("[data-for]", form)) part.hidden = part.dataset.for !== input.value;
  $("[data-from]", form).hidden = input.value === "anyone";
};

// readGate returns the choice for the server: null for anyone, or undefined when something is
// missing, which it then points out. old is what was set before, whose secret can stay.
export function readGate(old) {
  const kind = $("[name=gate]:checked").value;
  if (kind === "anyone") return null;
  const from = $("#gate-from").value.trim();
  const stays = old?.kind === kind;
  if (kind === "password") {
    const secret = $("#gate-password").value;
    if (!secret.trim() && !stays) return refuse("gate-password", t("gate.passwordNeeded"));
    return { kind, secret, from };
  }
  const question = $("#gate-question").value.trim();
  const secret = $("#gate-answer").value;
  if (!question) return refuse("gate-question", t("gate.questionNeeded"));
  if (!secret.trim() && !stays) return refuse("gate-answer", t("gate.answerNeeded"));
  const exact = $("#gate-exact").checked;
  if (!secret.trim() && exact !== Boolean(old.exact)) return refuse("gate-answer", t("gate.answerAgain"));
  return { kind, question, secret, from, exact };
}
