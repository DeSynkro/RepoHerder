// Applies the saved theme before the stylesheet paints, then wires the toggle.
(() => {
  const key = "repoherder-theme";
  const root = document.documentElement;
  let saved = null;
  try {
    saved = localStorage.getItem(key);
  } catch (_) {
    saved = null;
  }
  if (saved === "light" || saved === "dark") {
    root.dataset.theme = saved;
  }

  const media = window.matchMedia("(prefers-color-scheme: dark)");
  const effective = () =>
    root.dataset.theme || (media.matches ? "dark" : "light");
  const label = () =>
    effective() === "dark" ? "Switch to light mode" : "Switch to dark mode";

  function syncLabel() {
    const button = document.getElementById("theme-toggle");
    if (button) {
      button.setAttribute("aria-label", label());
    }
  }

  function toggle() {
    const next = effective() === "dark" ? "light" : "dark";
    root.dataset.theme = next;
    try {
      localStorage.setItem(key, next);
    } catch (_) {
      // A blocked localStorage should not stop the toggle.
    }
    syncLabel();
  }

  document.addEventListener("DOMContentLoaded", () => {
    const button = document.getElementById("theme-toggle");
    if (button) {
      button.addEventListener("click", toggle);
    }
    syncLabel();
  });

  if (media.addEventListener) {
    media.addEventListener("change", syncLabel);
  }
})();
