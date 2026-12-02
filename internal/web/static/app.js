// RepoHerder's only JavaScript. It refreshes the repository list in place so
// clone status and newly added repositories appear without a full page load.
// Every action still works with JavaScript disabled.
(() => {
  const list = document.getElementById("repo-list");
  const count = document.getElementById("repo-count");
  if (!list || !count) {
    return;
  }

  let timer = null;
  let lastHTML = list.innerHTML;

  async function refresh() {
    if (document.hidden) {
      return;
    }

    try {
      const response = await fetch("/api/repos" + window.location.search, {
        headers: { Accept: "application/json" },
        cache: "no-store",
      });

      if (response.status === 401) {
        window.location.href = "/login";
        return;
      }
      if (!response.ok) {
        return;
      }

      const data = await response.json();
      count.textContent = data.count;
      if (data.html !== lastHTML) {
        list.innerHTML = data.html;
        lastHTML = data.html;
      }
    } catch (_) {
      // A temporary network error is not worth interrupting the page.
    }
  }

  function start() {
    if (!timer) {
      timer = window.setInterval(refresh, 5000);
    }
  }

  function stop() {
    if (timer) {
      window.clearInterval(timer);
      timer = null;
    }
  }

  document.addEventListener("visibilitychange", () => {
    if (document.hidden) {
      stop();
    } else {
      refresh();
      start();
    }
  });

  if (!document.hidden) {
    start();
  }
})();
