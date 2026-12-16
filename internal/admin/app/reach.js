// Asks whether the share address answers. The owner's pages may not ask other addresses, so a page
// that can do nothing else does it for them.

import { state } from "./api.js";

// reach returns yes, other (something else answers there) or no.
export function reach(url) {
  return new Promise((resolve) => {
    const frame = document.createElement("iframe");
    frame.hidden = true;
    frame.src = "/reach";
    const end = (found) => {
      removeEventListener("message", hear);
      clearTimeout(limit);
      frame.remove();
      resolve(found);
    };
    const hear = (e) => {
      if (e.source !== frame.contentWindow) return;
      if (e.data.reach === "ready") frame.contentWindow.postMessage({ url }, "*");
      else end(["yes", "other"].includes(e.data.found) ? e.data.found : "no");
    };
    const limit = setTimeout(end, 18000, "no");
    addEventListener("message", hear);
    document.body.append(frame);
  });
}

let asked = "";
let answer = null;

// answers remembers the result while the app is open. An address that asks for a login first, as
// with Cloudflare Access, counts as "other", and a preview may still work there.
export function answers() {
  if (asked !== state.shareUrl) {
    asked = state.shareUrl;
    answer = asked ? reach(asked).then((found) => found !== "no") : Promise.resolve(false);
  }
  return answer;
}
