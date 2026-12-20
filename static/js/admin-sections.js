(function () {
  function getCSRFToken() {
    var raw = document.body.getAttribute("hx-headers");
    if (!raw) return "";
    try {
      var parsed = JSON.parse(raw);
      return parsed["X-CSRF-Token"] || "";
    } catch (_) {
      return "";
    }
  }

  function rowItemID(row) {
    return row.getAttribute("data-item-id") || row.getAttribute("data-section-id") || "";
  }

  function currentIDs(list) {
    var rows = list.querySelectorAll(":scope > .sortable-row");
    var ids = [];
    for (var i = 0; i < rows.length; i++) {
      var id = rowItemID(rows[i]);
      if (id) ids.push(id);
    }
    return ids;
  }

  function refreshMoveButtons(list) {
    var rows = list.querySelectorAll(":scope > .sortable-row");
    for (var i = 0; i < rows.length; i++) {
      var upBtn = rows[i].querySelector('button[data-move-dir="-1"]');
      var downBtn = rows[i].querySelector('button[data-move-dir="1"]');
      if (upBtn) upBtn.disabled = i === 0;
      if (downBtn) downBtn.disabled = i === rows.length - 1;
    }
  }

  function showStatus(statusID, text, isError) {
    if (!statusID) return;
    var el = document.getElementById(statusID);
    if (!el) return;
    el.textContent = text;
    el.style.color = isError ? "var(--danger)" : "var(--success)";
  }

  function bindSortableContainer(list) {
    if (list.getAttribute("data-sortable-bound") === "1") {
      return;
    }
    list.setAttribute("data-sortable-bound", "1");

    var isFormSortable = list.getAttribute("data-form-sortable") === "1";
    var reorderURL = list.getAttribute("data-reorder-url") || "";
    var regionID = list.getAttribute("data-region-id") || "";
    var statusID = list.getAttribute("data-status-id") || "";
    var dragEl = null;
    var initialOrder = currentIDs(list).join(",");

    function persistServerOrder() {
      refreshMoveButtons(list);
      if (isFormSortable || !reorderURL) {
        return;
      }
      var joined = currentIDs(list).join(",");
      if (!joined || joined === initialOrder) {
        return;
      }
      initialOrder = joined;
      showStatus(statusID, "Saving order...", false);

      var params = new URLSearchParams();
      params.set("order", joined);

      fetch(reorderURL, {
        method: "POST",
        headers: {
          "Content-Type": "application/x-www-form-urlencoded",
          "X-CSRF-Token": getCSRFToken(),
          "HX-Request": "true"
        },
        body: params.toString(),
        credentials: "same-origin"
      })
        .then(function (resp) {
          if (!resp.ok) {
            throw new Error("save failed");
          }
          return resp.text();
        })
        .then(function (html) {
          if (regionID && html) {
            var region = document.getElementById(regionID);
            if (region) {
              region.outerHTML = html;
              var updated = document.getElementById(regionID);
              if (updated && window.htmx) {
                window.htmx.process(updated);
              }
              initAllSortables();
            }
          }
          showStatus(statusID, "Order saved ✓", false);
        })
        .catch(function () {
          showStatus(statusID, "Could not save order — refresh and try again", true);
        });
    }

    list.addEventListener("mousedown", function (e) {
      var interactive = e.target.closest("a, button, input, textarea, select");
      var row = e.target.closest(".sortable-row");
      if (!row || row.parentNode !== list) return;
      row.setAttribute("draggable", interactive ? "false" : "true");
    });

    list.addEventListener("dragstart", function (e) {
      var row = e.target.closest(".sortable-row");
      if (!row || row.parentNode !== list || row.getAttribute("draggable") === "false") {
        e.preventDefault();
        return;
      }
      dragEl = row;
      initialOrder = currentIDs(list).join(",");
      row.classList.add("dragging");
      if (e.dataTransfer) {
        e.dataTransfer.effectAllowed = "move";
        e.dataTransfer.setData("text/plain", rowItemID(row));
      }
    });

    list.addEventListener("dragover", function (e) {
      if (!dragEl) return;
      e.preventDefault();
      if (e.dataTransfer) {
        e.dataTransfer.dropEffect = "move";
      }
      var target = e.target.closest(".sortable-row");
      if (!target || target === dragEl || target.parentNode !== list) {
        return;
      }
      var rect = target.getBoundingClientRect();
      var after = e.clientY > rect.top + rect.height / 2;
      if (after) {
        list.insertBefore(dragEl, target.nextSibling);
      } else {
        list.insertBefore(dragEl, target);
      }
    });

    list.addEventListener("drop", function (e) {
      if (!dragEl) return;
      e.preventDefault();
    });

    list.addEventListener("dragend", function () {
      if (!dragEl) return;
      dragEl.classList.remove("dragging");
      dragEl = null;
      persistServerOrder();
    });

    list.addEventListener("click", function (e) {
      var removeBtn = e.target.closest("button[data-remove-row]");
      if (removeBtn) {
        e.preventDefault();
        var r = removeBtn.closest(".sortable-row");
        if (r && r.parentNode === list) {
          r.remove();
          refreshMoveButtons(list);
        }
        return;
      }

      var moveBtn = e.target.closest("button[data-move-dir]");
      if (!moveBtn) return;
      e.preventDefault();
      var row = moveBtn.closest(".sortable-row");
      if (!row || row.parentNode !== list) return;
      var dir = parseInt(moveBtn.getAttribute("data-move-dir"), 10);
      initialOrder = currentIDs(list).join(",");
      if (dir < 0 && row.previousElementSibling) {
        list.insertBefore(row, row.previousElementSibling);
        persistServerOrder();
      } else if (dir > 0 && row.nextElementSibling) {
        list.insertBefore(row.nextElementSibling, row);
        persistServerOrder();
      }
    });

    refreshMoveButtons(list);
  }

  function bindAddRowButtons() {
    var btns = document.querySelectorAll("button[data-add-template]");
    for (var i = 0; i < btns.length; i++) {
      var btn = btns[i];
      if (btn.getAttribute("data-add-bound") === "1") continue;
      btn.setAttribute("data-add-bound", "1");
      btn.addEventListener("click", function (e) {
        e.preventDefault();
        var b = e.currentTarget;
        var tplID = b.getAttribute("data-add-template");
        var listID = b.getAttribute("data-target-list");
        var tpl = document.getElementById(tplID);
        var list = document.getElementById(listID);
        if (!tpl || !list || !tpl.content) return;
        var clone = tpl.content.cloneNode(true);
        list.appendChild(clone);
        refreshMoveButtons(list);
        var inputs = list.querySelectorAll(".sortable-row:last-child input");
        if (inputs.length > 0) {
          inputs[0].focus();
        }
      });
    }
  }

  function initAllSortables() {
    var lists = document.querySelectorAll("[data-sortable-list], [data-form-sortable]");
    for (var i = 0; i < lists.length; i++) {
      bindSortableContainer(lists[i]);
    }
    bindAddRowButtons();
  }

  document.addEventListener("DOMContentLoaded", initAllSortables);
  document.addEventListener("htmx:afterSwap", initAllSortables);
})();
