// The small square that stands for a site: its icon, or the first letter of its name on a pastel.

import { h, raw } from "./html.js";

// Background and letter. They stay the same in dark mode. The server picks the number.
const tones = [
  ["#c8dcf8", "#1f4a8f"], ["#f8d0da", "#8a2f4b"], ["#d6dcfa", "#37418c"],
  ["#f8e3a3", "#6d5410"], ["#dfd4f5", "#533a8a"], ["#fcdcc0", "#87481a"],
];
export const squircle = "M0 50C0 8 8 0 50 0s50 8 50 50-8 50-50 50S0 92 0 50z";

let count = 0;

// Some pictures have see-through parts, and only their corners tell a full picture from a logo. The
// server cannot look into a WebP, so it is done here, once for each picture.
const full = new Map();
async function look(url) {
  full.set(url, false);
  const picture = new Image();
  picture.src = url;
  try { await picture.decode(); } catch { return; }
  const side = 64;
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = side;
  const pen = canvas.getContext("2d", { willReadFrequently: true });
  pen.drawImage(picture, 0, 0, side, side);
  const solid = (x, y) => pen.getImageData(x, y, 1, 1).data[3] > 240;
  if (![[0, 0], [side - 1, 0], [0, side - 1], [side - 1, side - 1]].every(([x, y]) => solid(x, y))) return;
  full.set(url, true);
  for (const image of document.querySelectorAll(`image[href="${CSS.escape(url)}"]`)) {
    for (const [name, value] of Object.entries(place(true))) image.setAttribute(name, value);
  }
}

// place says where a picture goes. A full one covers the tile. A logo sits on it with space around.
const place = (fills) => (fills
  ? { x: 0, y: 0, width: 100, height: 100, preserveAspectRatio: "xMidYMid slice", "data-fill": "yes" }
  : { x: 16, y: 16, width: 68, height: 68, preserveAspectRatio: "xMidYMid meet", "data-fill": "" });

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
  if (image.unsure && !full.has(image.url)) look(image.url);
  const at = place(image.fill || full.get(image.url));
  return h`<clipPath id="${id}"><path d="${raw(squircle)}"/></clipPath>${base}<g clip-path="url(#${id})"><image href="${image.url}" ${Object.entries(at).map(([name, value]) => h` ${name}="${value}"`)}/></g>`;
}

export const tile = (site, choice) =>
  h`<svg class="tile ${site.live === false && !choice && "dimmed"}" viewBox="0 0 100 100" aria-hidden="true">${face(site, choice)}</svg>`;

// plain is the tile of a site that does not exist yet.
export const plain = (letter = "•", tone = 0) => tile({ letter, tone, icon: {} });
