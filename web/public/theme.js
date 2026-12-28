// Sets the theme and the colour preset before the first paint
// (src/lib/themeChoice.ts owns the format and keeps the attributes in step
// afterwards). A classic script in <head>, because the page's CSP allows no
// inline script.
/* global window, document */
(function () {
  var choice, preset;
  try {
    choice = window.localStorage.getItem("graphvein.theme.v1");
    preset = window.localStorage.getItem("graphvein.preset.v1");
  } catch {
    choice = preset = null;
  }
  if (choice !== "light" && choice !== "dark") {
    choice = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  }
  if (["ink", "paper", "forest", "indigo"].indexOf(preset) < 0) preset = "ink";
  document.documentElement.setAttribute("data-theme", choice);
  document.documentElement.setAttribute("data-preset", preset);
})();
