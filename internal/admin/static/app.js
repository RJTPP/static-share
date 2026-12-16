// Every page works without this script. It adds copying, sharing, dropping files and progress.
"use strict";

const toast = document.querySelector("#toast");
let toastTimer;
function say(text) {
  toast.textContent = text;
  toast.dataset.on = "";
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { delete toast.dataset.on; }, 2500);
}

for (const button of document.querySelectorAll("[data-copy], [data-copy-from]")) {
  button.hidden = false;
  button.addEventListener("click", async () => {
    const source = button.dataset.copyFrom && document.querySelector(button.dataset.copyFrom);
    const copied = await copy(source ? source.value : button.dataset.copy);
    if (!copied && source) {
      source.closest("details").open = true;
      source.select();
    }
    say(copied ? (source ? "Details copied" : "Link copied") : "Could not copy. Select the text instead.");
  });
}

async function copy(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    // Browsers offer the clipboard only over https. This older way also works without it.
    const area = document.createElement("textarea");
    area.value = text;
    document.body.append(area);
    area.select();
    const copied = document.execCommand("copy");
    area.remove();
    return copied;
  }
}

if (navigator.share) {
  for (const button of document.querySelectorAll("[data-share]")) {
    button.hidden = false;
    button.addEventListener("click", () => navigator.share({ url: button.dataset.share }).catch(() => {}));
  }
}

for (const drop of document.querySelectorAll("[data-drop]")) {
  const input = drop.querySelector("input");
  const name = drop.querySelector("[data-file-name]");
  const size = drop.querySelector("[data-file-size]");
  input.classList.add("sr-only"); // the whole area opens the file chooser

  const show = () => {
    const file = input.files[0];
    if (!file) return;
    name.textContent = file.name;
    const mb = file.size / 1024 / 1024;
    size.textContent = `${mb < 0.1 ? "Less than 0.1" : mb.toFixed(1)} MB. Choose again to change it.`;
  };
  input.addEventListener("change", show);
  addEventListener("pageshow", show);

  for (const type of ["dragenter", "dragover"]) {
    drop.addEventListener(type, (event) => { event.preventDefault(); drop.dataset.over = ""; });
  }
  for (const type of ["dragleave", "drop"]) {
    drop.addEventListener(type, () => { delete drop.dataset.over; });
  }
  drop.addEventListener("drop", (event) => {
    event.preventDefault();
    if (!event.dataTransfer.files.length) return;
    input.files = event.dataTransfer.files;
    show();
  });
}

// A phone's photo is often larger than the limit for an icon. Draw it again at a small size before
// it is sent, which also leaves out where it was taken.
for (const input of document.querySelectorAll("[data-icon-file]")) {
  const form = input.form;
  const save = form.querySelector("button");
  const place = form.querySelector("[data-own-tile]");
  const before = [...place.childNodes];
  let latest = 0; // a slow picture must not replace one that was chosen after it

  const clear = () => {
    latest++;
    input.value = "";
    place.replaceChildren(...before);
    save.disabled = false;
  };
  for (const other of form.querySelectorAll("[name=choice]:not([value=own])")) {
    other.addEventListener("change", clear);
  }

  input.addEventListener("change", async () => {
    const file = input.files[0];
    if (!file) {
      clear();
      return;
    }
    const mine = ++latest;
    form.querySelector("[value=own]").checked = true;
    if (file.type === "image/svg+xml") {
      place.replaceChildren(...before);
      save.disabled = false;
      return;
    }
    save.disabled = true;
    try {
      const picture = await createImageBitmap(file);
      const scale = Math.min(1, 512 / Math.min(picture.width, picture.height));
      const canvas = document.createElement("canvas");
      canvas.width = Math.round(picture.width * scale);
      canvas.height = Math.round(picture.height * scale);
      canvas.getContext("2d").drawImage(picture, 0, 0, canvas.width, canvas.height);
      const type = file.type === "image/jpeg" ? file.type : "image/png";
      const small = await new Promise((done) => { canvas.toBlob(done, type, 0.9); });
      if (mine !== latest) return;
      const list = new DataTransfer();
      list.items.add(new File([small], file.name, { type }));
      input.files = list.files;
      canvas.className = "size-13 rounded-sm object-cover";
      place.replaceChildren(canvas);
      save.disabled = false;
    } catch {
      if (mine !== latest) return;
      clear();
      say("This file cannot be used as an icon. Choose another image.");
    }
  });
}

for (const button of document.querySelectorAll("[data-download-qr]")) {
  button.hidden = false;
  button.addEventListener("click", async () => {
    try {
      const blob = await drawCode(document.querySelector("[data-qr]"), 2048);
      const link = document.createElement("a");
      link.href = URL.createObjectURL(blob);
      link.download = `${button.dataset.downloadQr}.png`;
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
    } catch {
      say("Could not make the picture. Try again.");
    }
  });
}

// drawCode paints the code from the page as a PNG of at least the given size.
async function drawCode(code, least) {
  const units = code.viewBox.baseVal.width;
  const scale = Math.ceil(least / units); // whole pixels keep the edges sharp
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = units * scale;
  const pen = canvas.getContext("2d");
  pen.fillStyle = "#fff";
  pen.fillRect(0, 0, canvas.width, canvas.height);
  pen.scale(scale, scale);
  pen.fillStyle = "#000";
  pen.fill(new Path2D(code.querySelector("[data-modules]").getAttribute("d")));

  const mark = code.querySelector("[data-mark]");
  if (mark) {
    const number = (element, name) => Number(element.getAttribute(name) || 0);
    pen.translate(number(mark, "x"), number(mark, "y"));
    pen.scale(number(mark, "width") / 100, number(mark, "width") / 100);
    const tile = mark.querySelector("[data-tile]");
    const image = mark.querySelector("image");
    const picture = new Image();
    picture.src = image.getAttribute("href");
    await picture.decode();
    if (tile) {
      const shape = new Path2D(tile.getAttribute("d"));
      pen.fillStyle = getComputedStyle(tile).fill;
      pen.fill(shape);
      pen.clip(shape);
    }
    const box = number(image, "width");
    const pick = "fill" in image.dataset ? Math.max : Math.min;
    const fit = pick(box / picture.naturalWidth, box / picture.naturalHeight);
    const width = picture.naturalWidth * fit;
    const height = picture.naturalHeight * fit;
    pen.imageSmoothingQuality = "high";
    pen.drawImage(picture, number(image, "x") + (box - width) / 2, number(image, "y") + (box - height) / 2, width, height);
  }
  return new Promise((done, fail) => {
    canvas.toBlob((blob) => (blob ? done(blob) : fail(new Error("no picture"))), "image/png");
  });
}

for (const form of document.querySelectorAll("form[data-upload]")) {
  const progress = form.querySelector("progress");
  const error = form.querySelector("[data-error]");
  const button = form.querySelector("button");
  const input = form.querySelector("input[type=file]");

  const stop = (text) => {
    error.textContent = text;
    error.hidden = false;
    progress.hidden = true;
    button.disabled = false;
  };

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const limit = Number(input.dataset.maxMb);
    if (input.files[0] && input.files[0].size > limit * 1024 * 1024) {
      stop(`This file is too large. The limit is ${limit} MB.`);
      return;
    }
    error.hidden = true;
    progress.hidden = false;
    progress.value = 0;
    button.disabled = true;

    const request = new XMLHttpRequest();
    request.open("POST", form.action);
    request.setRequestHeader("Accept", "application/json");
    request.upload.addEventListener("progress", (e) => {
      if (e.lengthComputable) progress.value = (e.loaded / e.total) * 100;
    });
    request.upload.addEventListener("load", () => progress.removeAttribute("value")); // now unpacking
    request.addEventListener("load", () => {
      let answer = {};
      try { answer = JSON.parse(request.responseText); } catch {}
      if (answer.location) location.href = answer.location;
      else stop(answer.error || "Something went wrong. Try again.");
    });
    request.addEventListener("error", () => stop("The upload did not arrive. Check your connection and try again."));
    request.send(new FormData(form));
  });
}

for (const form of document.querySelectorAll("form:not([data-upload])")) {
  form.addEventListener("submit", () => {
    for (const button of form.querySelectorAll("button")) button.disabled = true;
  });
}

// Going back in the browser can restore a page with its buttons still disabled.
addEventListener("pageshow", (event) => {
  if (event.persisted) for (const button of document.querySelectorAll("button")) button.disabled = false;
});
