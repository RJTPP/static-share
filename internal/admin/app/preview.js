// Shows real pages at a small size. A site comes from the share address, which is another address
// than this one, so the browser keeps it away from the owner's pages. Until it has loaded, and if it
// does not, a drawing stands for it.

import { $$, h } from "./html.js";
import { answers } from "./reach.js";
import { t } from "./words.js";

export const drawing = (name) => h`<div class="sketch"><b>${name}</b><i></i><i></i><i></i></div>`;

// preview shows a site as on a screen of the given width.
export const preview = (url, name, width = 1280, look = "") =>
  h`<div class="canvas fr ${look}" data-preview="${url}" data-width="${width}">${drawing(name)}</div>`;

// fit keeps a page in a frame as wide as its screen, and makes the whole thing smaller.
export const fit = new ResizeObserver((all) => {
  for (const { target } of all) {
    const width = Number(target.dataset.width);
    const scale = target.clientWidth / width;
    const frame = target.querySelector("iframe");
    if (!scale || !frame) continue;
    frame.style.width = `${width}px`;
    frame.style.height = `${target.clientHeight / scale}px`;
    frame.style.transform = `scale(${scale})`;
  }
});

async function load(place) {
  const url = place.dataset.preview;
  place.dataset.preview = "";
  if (!url || !await answers() || !place.isConnected) return;
  const frame = document.createElement("iframe");
  // It may run its scripts and use its own storage, but not move this tab, open others or make a sound.
  frame.setAttribute("sandbox", "allow-scripts allow-same-origin");
  frame.allow = "autoplay 'none'; camera 'none'; microphone 'none'; geolocation 'none'";
  frame.referrerPolicy = "no-referrer";
  // Most previews are only a picture of the site. In the editor it can be used.
  if (place.closest("[inert]")) frame.tabIndex = -1;
  else frame.title = t("edit.preview");
  frame.addEventListener("load", () => setTimeout(() => frame.classList.add("on"), 60));
  frame.src = url;
  place.append(frame);
  fit.observe(place);
}

new MutationObserver(() => {
  for (const place of $$("[data-preview]:not([data-preview=''])")) load(place);
}).observe(document.body, { childList: true, subtree: true });
