(function () {
  var root = document.documentElement;
  var q = new URLSearchParams(window.location.search);
  var requested = q.get("theme");
  var prefersDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
  root.setAttribute("data-theme", requested === "light" || requested === "dark" ? requested : (prefersDark ? "dark" : "light"));

  var activeLens = "all";
  var searchQuery = "";
  var focusedId = null;

  var themeBtn = document.getElementById("theme-toggle");
  if (themeBtn) {
    themeBtn.addEventListener("click", function () {
      var next = root.getAttribute("data-theme") === "dark" ? "light" : "dark";
      root.setAttribute("data-theme", next);
      themeBtn.textContent = next === "dark" ? "Light mode" : "Dark mode";
    });
  }

  function updateVisibility() {
    var needle = searchQuery.trim().toLowerCase();
    document.querySelectorAll(".lens-btn").forEach(function (b) {
      b.classList.toggle("active", b.dataset.lens === activeLens);
    });
    document.querySelectorAll(".node-card").forEach(function (c) {
      var lensMatch = activeLens === "all" || c.dataset.layer === activeLens || (activeLens === "samourai" && c.dataset.category === "samourai");
      var textMatch = !needle || (c.textContent || "").toLowerCase().indexOf(needle) !== -1;
      c.hidden = !(lensMatch && textMatch);
    });
    document.querySelectorAll(".layer-band").forEach(function (b) {
      var visible = b.querySelectorAll(".node-card:not([hidden])").length;
      b.hidden = visible === 0;
    });
    document.querySelectorAll("#canvas .edge-row").forEach(function (e) {
      var from = e.dataset.from || "";
      var to = e.dataset.to || "";
      var show = activeLens === "all" || e.dataset.layer === activeLens ||
        (activeLens === "samourai" && (from.indexOf("samouraiworld/") === 0 || to.indexOf("samouraiworld/") === 0));
      e.hidden = !show;
    });
  }

  function updateInspector(card) {
    var titleEl = document.getElementById("inspector-title");
    var descEl = document.getElementById("inspector-desc");
    var layerEl = document.getElementById("inspector-layer");
    var relEl = document.getElementById("inspector-relations");
    var linkEl = document.getElementById("inspector-link");
    if (!titleEl || !descEl || !layerEl || !relEl || !linkEl) return;

    if (!card) {
      titleEl.textContent = "Select any component";
      descEl.textContent = "Click any node to inspect its verified connections, layer, and upstream source repository.";
      layerEl.textContent = "Overview";
      relEl.textContent = "";
      linkEl.hidden = true;
      return;
    }

    var id = card.dataset.id || "";
    var titleNode = card.querySelector(".node-title");
    var descNode = card.querySelector(".node-desc");
    var linkNode = card.querySelector(".src-link");

    titleEl.textContent = titleNode ? titleNode.textContent : id;
    descEl.textContent = descNode ? descNode.textContent : "";
    layerEl.textContent = card.dataset.layer || "ecosystem";
    if (linkNode && linkNode.getAttribute("href")) {
      linkEl.setAttribute("href", linkNode.getAttribute("href"));
      linkEl.hidden = false;
    } else {
      linkEl.hidden = true;
    }

    while (relEl.firstChild) relEl.removeChild(relEl.firstChild);
    var count = 0;
    document.querySelectorAll("#canvas .edge-row").forEach(function (e) {
      if (e.dataset.from === id || e.dataset.to === id) {
        var li = document.createElement("li");
        li.className = "edge-row focused";
        var dir = e.dataset.from === id ? "→ " + e.dataset.to : "← " + e.dataset.from;
        var label = e.querySelector(".edge-label");
        li.textContent = dir + (label ? " · " + label.textContent : "");
        relEl.appendChild(li);
        count++;
      }
    });
    if (count === 0) {
      var empty = document.createElement("li");
      empty.className = "edge-row";
      empty.textContent = "Public ecosystem repository tracked in gnolove.";
      relEl.appendChild(empty);
    }
  }

  function applyFocus(nodeId) {
    if (!nodeId || focusedId === nodeId) {
      focusedId = null;
      document.querySelectorAll(".node-card").forEach(function (c) {
        c.classList.remove("focused");
        c.classList.remove("dimmed");
      });
      document.querySelectorAll("#canvas .edge-row").forEach(function (e) { e.classList.remove("focused"); });
      updateInspector(null);
      return;
    }
    focusedId = nodeId;
    var linked = new Set([nodeId]);
    document.querySelectorAll("#canvas .edge-row").forEach(function (e) {
      var hit = e.dataset.from === nodeId || e.dataset.to === nodeId;
      e.classList.toggle("focused", hit);
      if (hit) { linked.add(e.dataset.from); linked.add(e.dataset.to); }
    });
    var activeCard = null;
    document.querySelectorAll(".node-card").forEach(function (c) {
      var isLinked = linked.has(c.dataset.id);
      c.classList.toggle("focused", c.dataset.id === nodeId);
      c.classList.toggle("dimmed", !isLinked);
      if (c.dataset.id === nodeId) activeCard = c;
    });
    updateInspector(activeCard);
  }

  document.querySelectorAll(".lens-btn").forEach(function (btn) {
    btn.addEventListener("click", function () {
      activeLens = btn.dataset.lens || "all";
      updateVisibility();
    });
  });

  var searchInput = document.getElementById("eco-search");
  if (searchInput) {
    searchInput.addEventListener("input", function () {
      searchQuery = searchInput.value || "";
      updateVisibility();
    });
  }

  document.querySelectorAll(".node-card").forEach(function (card) {
    card.addEventListener("click", function () { applyFocus(card.dataset.id); });
    card.addEventListener("keydown", function (ev) {
      if (ev.target !== card) return;
      if (ev.key === "Enter" || ev.key === " ") {
        ev.preventDefault();
        applyFocus(card.dataset.id);
      }
    });
  });

  document.addEventListener("keydown", function (ev) {
    if (ev.key === "Escape") applyFocus(null);
  });

  var hash = new URLSearchParams(window.location.hash.replace(/^#/, ""));
  if (hash.get("lens")) activeLens = hash.get("lens");
  updateVisibility();
  if (hash.get("focus")) applyFocus(hash.get("focus"));
})();
