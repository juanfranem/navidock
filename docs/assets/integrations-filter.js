// Filter box of the integrations overview (M16a). Plain JavaScript, no
// dependency. Without it every tile simply shows.
(function () {
  "use strict";

  function setup() {
    var grids = document.querySelectorAll(".grid.cards");
    if (!grids.length || !document.querySelector("article h1, .md-content h1"))
      return;
    var first = grids[0];
    var heading = first.previousElementSibling;
    while (heading && !/^H[1-6]$/.test(heading.tagName))
      heading = heading.previousElementSibling;
    if (!heading || document.getElementById("integrations-filter")) return;
    // Only the overview has category sections of tiles under an "## " heading
    // and an address ending in /integrations/.
    if (!/\/integrations\/?(index\.html)?$/.test(location.pathname)) return;

    var wrap = document.createElement("p");
    wrap.className = "integrations-filter";
    var label = document.createElement("label");
    label.htmlFor = "integrations-filter";
    label.textContent = "Find an integration ";
    var input = document.createElement("input");
    input.type = "search";
    input.id = "integrations-filter";
    input.placeholder = "Jellyfin, DNS, camera…";
    wrap.appendChild(label);
    wrap.appendChild(input);
    heading.parentNode.insertBefore(wrap, heading);

    input.addEventListener("input", function () {
      var q = input.value.trim().toLowerCase();
      grids.forEach(function (grid) {
        var shown = 0;
        grid.querySelectorAll("li").forEach(function (tile) {
          var match = !q || tile.textContent.toLowerCase().indexOf(q) !== -1;
          tile.hidden = !match;
          if (match) shown++;
        });
        grid.hidden = shown === 0;
        var h = grid.previousElementSibling;
        while (h && !/^H[1-6]$/.test(h.tagName)) h = h.previousElementSibling;
        if (h) h.hidden = shown === 0;
      });
    });
  }

  if (window.document$ && typeof window.document$.subscribe === "function") {
    window.document$.subscribe(setup);
  } else {
    document.addEventListener("DOMContentLoaded", setup);
  }
})();
