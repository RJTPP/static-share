// The star. It is quiet by itself and answers when somebody comes near.

import { $, $$, h } from "./html.js";
import { star as drawing } from "./art.js";

const calm = matchMedia("(prefers-reduced-motion: reduce)");
const met = new Set();

// star draws it in a mood: happy, asleep or lost. It climbs up only the first time at a place, or
// for a big moment. After that it is simply there.
export function star(mood, place, big = false) {
  const fresh = big || !met.has(mood + place);
  met.add(mood + place);
  return h`<span class="peek alive p-${mood} ${fresh && "rise"}" data-do="poke" aria-hidden="true">${drawing}</span>`;
}

// move plays one movement. It returns false while another one is still going.
export function move(one, name, ms) {
  if (!one || one.dataset.busy) return false;
  one.dataset.busy = "yes";
  one.classList.add(name);
  setTimeout(() => {
    one.classList.remove(name);
    delete one.dataset.busy;
  }, ms);
  return true;
}

const answers = [["hop", 620], ["wiggle", 700], ["duck", 1500]];
let turn = 0;

export function poke(one) {
  one.classList.remove("rise");
  if (one.classList.contains("p-asleep")) return void move(one, "stir", 1900);
  if (one.classList.contains("p-lost")) return void move(one, "shake", 700);
  if (move(one, ...answers[turn % answers.length])) turn++;
}

// cheer is a small smile for good news, such as a copied link.
export const cheer = () => $$(".peek.p-happy").forEach((one) => move(one, "hop", 620));

// It blinks at uneven times, and sometimes twice.
const awake = () => $$(".alive:not(.p-asleep)");
function wink(one) {
  one.classList.add("blink");
  setTimeout(() => one.classList.remove("blink"), 130);
}
function blink() {
  if (!document.hidden && !calm.matches) {
    for (const one of awake()) {
      wink(one);
      if (Math.random() < 0.2) setTimeout(wink, 300, one);
    }
  }
  setTimeout(blink, 3500 + Math.random() * 5500);
}
setTimeout(blink, 2600);

// The eyes follow a mouse that is close, glance at a tap, and then look ahead again.
function look(x, y) {
  for (const one of awake()) {
    const box = one.getBoundingClientRect();
    const right = x - (box.left + box.width * 0.44);
    const below = y - (box.top + box.height * 0.58);
    const far = Math.hypot(right, below);
    const reach = far > 460 || calm.matches ? 0 : Math.min(11, far / 14) / (far || 1);
    one.style.setProperty("--lx", `${(right * reach).toFixed(1)}px`);
    one.style.setProperty("--ly", `${(below * reach * 0.8).toFixed(1)}px`);
  }
}
const ahead = () => look(1e5, 1e5);

let rest;
let last = 0;
document.addEventListener("pointermove", (e) => {
  if (e.pointerType !== "mouse" || e.timeStamp - last < 40) return;
  last = e.timeStamp;
  look(e.clientX, e.clientY);
  clearTimeout(rest);
  rest = setTimeout(ahead, 4000);
}, { passive: true });
document.addEventListener("pointerdown", (e) => {
  if (e.pointerType === "mouse") return;
  look(e.clientX, e.clientY);
  clearTimeout(rest);
  rest = setTimeout(ahead, 1200);
}, { passive: true });
document.documentElement.addEventListener("mouseleave", ahead);

// The small one in the header laughs when the mouse reaches it.
document.addEventListener("pointerover", (e) => {
  if (e.pointerType !== "mouse") return;
  const brand = e.target.closest?.(".brand");
  if (brand && !brand.contains(e.relatedTarget)) move($(".alive", brand), "hop", 620);
});

// It does not watch while somebody types a password, and peeks with one eye if it is shown.
export function shy() {
  const one = $(".at-door .peek");
  const input = one && $("input", one.closest("form"));
  if (!input || !input.dataset.secret) return;
  const hidden = input.type === "password";
  one.classList.toggle("shy", hidden && input.value !== "");
  one.classList.toggle("sneak", !hidden && input.value !== "");
}
document.addEventListener("input", shy);
