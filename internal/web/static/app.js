// RepoHerder's only JavaScript. It refreshes the repository list in place and
// applies sort/view changes without reloading the page. Every control still
// works with JavaScript disabled.
(() => {
  const list = document.getElementById("repo-list");
  const count = document.getElementById("repo-count");
  if (!list || !count) {
    return;
  }

  const sortForm = document.querySelector(".sort-form");
  const sortSelect = document.getElementById("sort");
  const refreshLink = document.getElementById("refresh-repos");
  const viewLinks = Array.from(document.querySelectorAll(".view-toggle a"));

  let timer = null;
  let requestID = 0;
  let lastHTML = list.innerHTML;
  let currentSort = list.dataset.sort || "category";
  let currentView = list.dataset.view || "comfortable";

  function updateURL(sort, view) {
    const url = new URL(window.location.href);
    url.searchParams.set("sort", sort);
    url.searchParams.set("view", view);
    window.history.replaceState(null, "", url.pathname + url.search);
  }

  function updateControls(sort, view) {
    if (sortSelect) {
      sortSelect.value = sort;
    }
    for (const link of viewLinks) {
      const active = link.dataset.view === view;
      link.classList.toggle("button-primary", active);
      const url = new URL(link.href, window.location.origin);
      url.searchParams.set("sort", sort);
      url.searchParams.set("view", link.dataset.view);
      link.href = url.pathname + url.search;
    }
    list.dataset.sort = sort;
    list.dataset.view = view;
  }

  async function load(sort, view, updateControlsAndURL) {
    if (document.hidden) {
      return;
    }

    const id = ++requestID;
    try {
      const url = new URL("/api/repos", window.location.origin);
      url.searchParams.set("sort", sort);
      url.searchParams.set("view", view);

      const response = await fetch(url, {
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
      if (id !== requestID) {
        return;
      }

      currentSort = sort;
      currentView = view;
      count.textContent = data.count;
      if (data.html !== lastHTML) {
        list.innerHTML = data.html;
        lastHTML = data.html;
      }
      if (updateControlsAndURL) {
        updateControls(sort, view);
        updateURL(sort, view);
      }
    } catch (_) {
      // A temporary network error is not worth interrupting the page.
    }
  }

  function start() {
    if (!timer) {
      timer = window.setInterval(() => load(currentSort, currentView, false), 5000);
    }
  }

  function stop() {
    if (timer) {
      window.clearInterval(timer);
      timer = null;
    }
  }

  if (sortForm) {
    sortForm.addEventListener("submit", (event) => {
      event.preventDefault();
      const sort = sortSelect ? sortSelect.value : currentSort;
      load(sort, currentView, true);
    });
  }

  if (refreshLink) {
    refreshLink.addEventListener("click", (event) => {
      event.preventDefault();
      load(currentSort, currentView, false);
    });
  }

  for (const link of viewLinks) {
    link.addEventListener("click", (event) => {
      event.preventDefault();
      const sort = sortSelect ? sortSelect.value : currentSort;
      load(sort, link.dataset.view, true);
    });
  }

  document.addEventListener("visibilitychange", () => {
    if (document.hidden) {
      stop();
    } else {
      load(currentSort, currentView, false);
      start();
    }
  });

  if (!document.hidden) {
    start();
  }
})();
