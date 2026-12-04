// Sets the theme before the first paint (src/lib/themeChoice.ts owns the
// format and keeps the attribute in step afterwards). A classic script in
// <head>, because the page's CSP allows no inline script.
/* global window, document */
(function () {
  var choice;
  try {
    choice = window.localStorage.getItem("graphvein.theme.v1");
  } catch {
    choice = null;
  }
  if (choice !== "light" && choice !== "dark") {
    choice = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  }
  document.documentElement.setAttribute("data-theme", choice);
})();
