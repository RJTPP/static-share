// The QR code of a site's link.

import { $, fill, h } from "../html.js";
import { icon } from "../icons.js";
import { t } from "../words.js";
import { call, site as find } from "../api.js";
import { face } from "../tile.js";
import { actions, busy, dialogs } from "../ui.js";
import { short } from "./site.js";

// The app's own icon, for the middle of a code. It is loaded as text, because a picture that is
// drawn on a canvas may not load others.
let ownIcon = "";
async function loadIcon() {
  if (ownIcon) return;
  const response = await fetch(new URL("../icons/icon.svg", import.meta.url));
  if (response.ok) ownIcon = `data:image/svg+xml,${encodeURIComponent(await response.text())}`;
}

// shapesOf asks for the codes of a site, and for what else drawing them needs.
export async function shapesOf(id) {
  const [shapes] = await Promise.all([call("GET", `sites/${id}/qr`), loadIcon()]);
  return shapes;
}

const hasIcon = (site) => Boolean(site.icon.choice === "own" ? site.icon.own : site.icon.choice === "site" && site.icon.found);

// code draws the squares, with an icon in the middle: site, app or none.
export function code(site, shapes, middle) {
  const mark = middle === "none" ? "" : h`<svg data-mark x="${shapes.markAt}" y="${shapes.markAt}" width="${shapes.markSize}" height="${shapes.markSize}" viewBox="0 0 100 100">${middle === "site" && hasIcon(site) ? face(site) : h`<image href="${ownIcon}" width="100" height="100" data-fill="yes"/>`}</svg>`;
  return h`<div class="qr"><svg data-qr viewBox="0 0 ${shapes.size} ${shapes.size}" role="img" aria-label="${t("qr.for", { link: short(site) })}"><path data-modules d="${shapes.path}" fill="#000"/>${mark}</svg></div>`;
}

let codes = null;
let middle = "app";

dialogs.qr = (id) => {
  const site = find(id);
  codes = null;
  middle = hasIcon(site) ? "site" : "app";
  shapesOf(id).then((answer) => {
    codes = answer;
    show(site);
  }, () => {});
  return {
    title: t("qr.title"),
    body: h`<div id="qr-code"><div class="qr"></div></div><p class="dim center">${short(site)}</p><div class="stack m"><h3>${t("qr.middle")}</h3><div class="seg" id="qr-middle">${middles(site)}</div></div>`,
    foot: h`<button class="btn" data-do="downloadQR" data-id="${id}">${icon("download")}${t("qr.download")}</button>`,
  };
};

const middles = (site) => {
  const one = (value) => h`<button data-do="qrMiddle" data-value="${value}" data-id="${site.id}" aria-pressed="${String(middle === value)}">${t(`qr.${value}`)}</button>`;
  return h`${hasIcon(site) ? one("site") : h`<button data-do="dialog" data-name="icon" data-id="${site.id}">${t("qr.add")}</button>`}${one("app")}${one("none")}`;
};

function show(site) {
  const place = $("#qr-code");
  if (place && codes) fill(place, code(site, middle === "none" ? codes.plain : codes.marked, middle));
}

actions.qrMiddle = (button) => {
  const site = find(button.dataset.id);
  middle = button.dataset.value;
  show(site);
  fill($("#qr-middle"), middles(site));
  $(`#qr-middle [data-value=${middle}]`).focus();
};

actions.downloadQR = (button) => busy(button, async () => {
  const blob = await paint($("[data-qr]", $("#qr-code")), 2048);
  const link = document.createElement("a");
  link.href = URL.createObjectURL(blob);
  link.download = `${find(button.dataset.id).name.replace(/[\\/:*?"<>|]/g, "-")}.png`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
});

// paint draws the code as a PNG of at least the given size.
async function paint(drawing, least) {
  const units = drawing.viewBox.baseVal.width;
  const scale = Math.ceil(least / units); // whole pixels keep the edges sharp
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = units * scale;
  const pen = canvas.getContext("2d");
  pen.fillStyle = "#fff";
  pen.fillRect(0, 0, canvas.width, canvas.height);
  pen.scale(scale, scale);
  pen.fillStyle = "#000";
  pen.fill(new Path2D($("[data-modules]", drawing).getAttribute("d")));

  const mark = $("[data-mark]", drawing);
  if (mark) {
    const number = (element, name) => Number(element.getAttribute(name) || 0);
    pen.translate(number(mark, "x"), number(mark, "y"));
    pen.scale(number(mark, "width") / 100, number(mark, "width") / 100);
    const tile = $("[data-tile]", mark);
    const image = $("image", mark);
    if (tile) {
      const shape = new Path2D(tile.getAttribute("d"));
      pen.fillStyle = tile.getAttribute("fill");
      pen.fill(shape);
      pen.clip(shape);
    }
    if (image) {
      const picture = new Image();
      picture.src = image.getAttribute("href");
      await picture.decode();
      const box = number(image, "width");
      const pick = image.dataset.fill ? Math.max : Math.min;
      const fit = pick(box / picture.naturalWidth, box / picture.naturalHeight);
      const width = picture.naturalWidth * fit;
      const height = picture.naturalHeight * fit;
      pen.imageSmoothingQuality = "high";
      pen.drawImage(picture, number(image, "x") + (box - width) / 2, number(image, "y") + (box - height) / 2, width, height);
    }
  }
  return new Promise((done, fail) => {
    canvas.toBlob((blob) => (blob ? done(blob) : fail(new Error("no picture"))), "image/png");
  });
}

