(function () {
  var saved = null;
  try {
    saved = localStorage.getItem("theme");
  } catch (_) {}
  if (saved === "dark" || saved === "light") {
    document.documentElement.setAttribute("data-theme", saved);
  }

  function currentTheme() {
    var attr = document.documentElement.getAttribute("data-theme");
    if (attr === "dark" || attr === "light") {
      return attr;
    }
    return window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches
      ? "dark"
      : "light";
  }

  function syncThemeLabel() {
    var el = document.getElementById("theme-label");
    if (!el) return;
    var cur = currentTheme();
    el.textContent = cur === "dark" ? "Light" : "Dark";
  }

  function toggleTheme() {
    var next = currentTheme() === "dark" ? "light" : "dark";
    document.documentElement.setAttribute("data-theme", next);
    try {
      localStorage.setItem("theme", next);
    } catch (_) {}
    syncThemeLabel();
  }

  document.addEventListener("DOMContentLoaded", function () {
    syncThemeLabel();
    var btn = document.getElementById("theme-toggle");
    if (btn) {
      btn.addEventListener("click", toggleTheme);
    }
  });
})();
