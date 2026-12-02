// Global UI behaviour: bottom-left toasts and in-place repo actions.
(() => {
  function toastStack() {
    let stack = document.querySelector(".toast-stack");
    if (!stack) {
      stack = document.createElement("div");
      stack.className = "toast-stack";
      stack.setAttribute("aria-live", "polite");
      document.body.appendChild(stack);
    }
    return stack;
  }

  function dismiss(toast) {
    if (!toast || !toast.isConnected) {
      return;
    }
    toast.classList.add("toast-hide");
    window.setTimeout(() => toast.remove(), 260);
  }

  function showToast(message, kind) {
    if (!message) {
      return;
    }
    const toast = document.createElement("div");
    toast.className = "toast " + (kind === "error" ? "toast-error" : "toast-ok");
    toast.setAttribute("role", kind === "error" ? "alert" : "status");
    toast.textContent = message;
    toastStack().appendChild(toast);
    window.setTimeout(() => dismiss(toast), 5000);
  }

  // Do not repeat the same flash message on a refresh.
  const url = new URL(window.location.href);
  if (url.searchParams.has("notice") || url.searchParams.has("error")) {
    url.searchParams.delete("notice");
    url.searchParams.delete("error");
    window.history.replaceState(null, "", url.pathname + url.search + url.hash);
  }

  for (const toast of document.querySelectorAll(".toast")) {
    window.setTimeout(() => dismiss(toast), 5000);
  }

  document.addEventListener("submit", async (event) => {
    const form = event.target;
    if (!(form instanceof HTMLFormElement)) {
      return;
    }
    const action = form.getAttribute("action") || "";
    const isRepoAction =
      action.endsWith("/sync") ||
      action.endsWith("/pause") ||
      action === "/repos/sync-all";
    if (!isRepoAction) {
      return;
    }

    event.preventDefault();
    const button = form.querySelector('button[type="submit"]');
    if (button) {
      button.disabled = true;
    }

    try {
      const response = await fetch(form.action, {
        method: "POST",
        body: new URLSearchParams(new FormData(form)),
        credentials: "same-origin",
        redirect: "follow",
      });

      let notice = "";
      let error = "";
      try {
        const finalURL = new URL(response.url);
        notice = finalURL.searchParams.get("notice") || "";
        error = finalURL.searchParams.get("error") || "";
      } catch (_) {
        // Keep the generic fallback below.
      }

      if (notice) {
        showToast(notice, "ok");
      }
      if (error) {
        showToast(error, "error");
      }
      if (!notice && !error && !response.ok) {
        showToast("Action failed. Check the server log.", "error");
      }

      if (typeof window.repoHerderRefresh === "function") {
        window.repoHerderRefresh();
      }
    } catch (_) {
      showToast("Could not reach the server.", "error");
    } finally {
      if (button) {
        button.disabled = false;
      }
    }
  });
})();
