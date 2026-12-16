// The laptop that shows a site, with curtains that close while it is off.

import { h } from "./html.js";
import { star } from "./star.js";

// drawing stands for a site when its real page cannot be shown.
export const drawing = (name) =>
  h`<div class="canvas sketch"><b>${name}</b><i></i><i></i><i></i></div>`;

const sparkles = [["#f8e3a3", -3, 22, 17], ["#f8d0da", -9, 52, 13], ["#dfd4f5", 101, 16, 18], ["#c8dcf8", 104, 46, 13],
  ["#fcdcc0", 9, -11, 14], ["#d6dcfa", 72, -13, 17], ["#f8e3a3", 91, -5, 10], ["#fcdcc0", -6, 78, 12]];

// stage shows a page. Options: shut (curtains closed), opening (they open now), mood (of the star on
// top, if it is there), big (a big moment), party, id.
export function stage(page, o = {}) {
  return h`<div class="stage ${o.shut && "shut"} ${o.opening && "show"} ${o.mood && "starry"}" ${o.id && h`id="${o.id}"`}>
${o.mood && star(o.mood, "stage", o.big || o.party)}
${o.party && sparkles.map(([colour, left, top, side], i) =>
    h`<i class="bit" data-css="left:${left}%;top:${top}%;width:${side}px;height:${side}px;background:${colour};rotate:${i * 23}deg;animation-delay:${0.5 + i * 0.05}s"></i>`)}
<div class="scr" aria-hidden="true" inert>${page}<i class="cu l"></i><i class="cu r"></i></div><i class="base"></i></div>`;
}

export const holder = (mood, place, picture) => h`<div class="holder">${star(mood, place)}${picture}</div>`;

