// Runs before the page is drawn, so the owner's choice of light or dark never flashes.
(() => {
  let choice = "";
  try { choice = localStorage.getItem("theme") || ""; } catch {}
  const dark = choice ? choice === "dark" : matchMedia("(prefers-color-scheme: dark)").matches;
  document.documentElement.dataset.mode = dark ? "dark" : "light";
})();
