// The small square that stands for a site: its icon, or the first letter of its name on a pastel.

import { h, raw } from "./html.js";

// Background and letter. They stay the same in dark mode. The server picks the number.
const tones = [
  ["#c8dcf8", "#1f4a8f"], ["#f8d0da", "#8a2f4b"], ["#d6dcfa", "#37418c"],
  ["#f8e3a3", "#6d5410"], ["#dfd4f5", "#533a8a"], ["#fcdcc0", "#87481a"],
];
export const squircle = "M0 50C0 8 8 0 50 0s50 8 50 50-8 50-50 50S0 92 0 50z";

let count = 0;

// face is what is on the tile, for a drawing of 100 by 100. choice shows another icon than the
// chosen one.
export function face(site, choice = site.icon?.choice) {
  const [back, front] = tones[site.tone];
  const image = choice === "own" ? site.icon.own : choice === "site" ? site.icon.found : null;
  const base = h`<path data-tile d="${raw(squircle)}" fill="${back}"/>`;
  if (!image) {
    return h`${base}<text x="50" y="52" font-size="42" font-weight="750" fill="${front}" text-anchor="middle" dominant-baseline="central">${site.letter}</text>`;
  }
  const id = `tile${++count}`;
  // A full picture covers the tile. A logo sits on it with space around.
  const [at, side, fit] = image.fill ? [0, 100, "slice"] : [16, 68, "meet"];
  return h`<clipPath id="${id}"><path d="${raw(squircle)}"/></clipPath>${base}<g clip-path="url(#${id})"><image href="${image.url}" x="${at}" y="${at}" width="${side}" height="${side}" preserveAspectRatio="xMidYMid ${fit}" data-fill="${image.fill ? "yes" : ""}"/></g>`;
}

export const tile = (site, choice) =>
  h`<svg class="tile ${site.live === false && !choice && "dimmed"}" viewBox="0 0 100 100" aria-hidden="true">${face(site, choice)}</svg>`;

// plain is the tile of a site that does not exist yet.
export const plain = (letter = "•", tone = 0) => tile({ letter, tone, icon: {} });
