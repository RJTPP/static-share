// Every page works without this script. It adds copying, sharing, dropping files and progress.
"use strict";

for (const button of document.querySelectorAll("[data-copy], [data-copy-from]")) {
  const label = button.textContent;
  button.hidden = false;
  button.addEventListener("click", async () => {
    const source = button.dataset.copyFrom && document.querySelector(button.dataset.copyFrom);
    const copied = await copy(source ? source.value : button.dataset.copy);
    if (!copied && source) {
      source.closest("details").open = true;
      source.select();
    }
    button.textContent = copied ? "Copied" : "Could not copy";
    setTimeout(() => { button.textContent = label; }, 2000);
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
  for (const type of ["dragenter", "dragover"]) {
    drop.addEventListener(type, (event) => { event.preventDefault(); drop.classList.add("over"); });
  }
  for (const type of ["dragleave", "drop"]) {
    drop.addEventListener(type, () => drop.classList.remove("over"));
  }
  drop.addEventListener("drop", (event) => {
    event.preventDefault();
    if (event.dataTransfer.files.length) input.files = event.dataTransfer.files;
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
