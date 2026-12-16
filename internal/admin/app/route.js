// Moves between pages, and asks first when something would be lost.

import { h } from "./html.js";
import { t } from "./words.js";
import { actions, dialogs, openDialog } from "./ui.js";

// main.js fills in draw (shows the current address again) and enter (after a login or logout).
export const route = {
  draw: async () => {},
  enter: async () => {},
  // go opens another page. With replace, the browser's back button skips this one.
  async go(path, { replace = false } = {}) {
    if (leaving.ask(path)) return;
    history[replace ? "replaceState" : "pushState"](null, "", path);
    await route.draw();
  },
};

// leaving guards a page with unsaved work. Such a page sets unsaved to a function that says
// whether there is any, and text to the words of the question.
const none = () => false;
let to = "/";

export const leaving = {
  unsaved: none,
  clear() { leaving.unsaved = none; },
  guard(unsaved) { leaving.unsaved = unsaved; },
  // ask returns true when the owner has to decide first.
  ask(path) {
    if (!leaving.unsaved()) {
      leaving.clear();
      return false;
    }
    to = path;
    openDialog("leave");
    return true;
  },
};

dialogs.leave = () => ({
  title: t("leave.title"),
  body: h`<p>${t("leave.text")}</p>`,
  foot: h`<button class="btn bare" data-do="close" autofocus>${t("leave.stay")}</button><button class="btn" data-do="leave">${t("leave.leave")}</button>`,
});
actions.leave = () => {
  leaving.clear();
  route.go(to);
};
