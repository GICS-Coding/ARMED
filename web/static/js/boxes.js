(function () {
  "use strict";

  var SVG_NS = "http://www.w3.org/2000/svg";

  // 方框坐标以照片原始尺寸的百分比存储；SVG viewBox 固定为 0 0 100 100，
  // 由 preserveAspectRatio=none 拉伸到容器尺寸，实现多分辨率一致。
  function renderBoxes(stage, boxes) {
    var svg = stage.querySelector("svg.box-overlay");
    if (!svg) {
      return;
    }
    while (svg.firstChild) {
      svg.removeChild(svg.firstChild);
    }
    svg.setAttribute("viewBox", "0 0 100 100");
    svg.setAttribute("preserveAspectRatio", "none");

    boxes.forEach(function (box) {
      var rect = document.createElementNS(SVG_NS, "rect");
      rect.setAttribute("x", clampPercent(box.x));
      rect.setAttribute("y", clampPercent(box.y));
      rect.setAttribute("width", clampPercent(box.w));
      rect.setAttribute("height", clampPercent(box.h));
      rect.setAttribute("class", box.status === "pending_research" ? "box-rect box-pending" : "box-rect");
      rect.setAttribute("vector-effect", "non-scaling-stroke");
      if (box.id) {
        rect.setAttribute("data-box-id", String(box.id));
      }

      var label = box.label || box.note || "";
      if (label) {
        var title = document.createElementNS(SVG_NS, "title");
        title.textContent = label;
        rect.appendChild(title);
      }
      rect.addEventListener("click", function (event) {
        event.stopPropagation();
        showBoxCard(stage, box, rect);
        focusItemCard(box.id);
      });
      svg.appendChild(rect);
    });
  }

  function showBoxCard(stage, box, rect) {
    var pop = stage.querySelector(".box-pop");
    if (!pop) {
      pop = document.createElement("div");
      pop.className = "box-pop";
      stage.appendChild(pop);
    }
    while (pop.firstChild) {
      pop.removeChild(pop.firstChild);
    }
    var title = document.createElement("strong");
    title.textContent = box.item_name || "单品";
    pop.appendChild(title);

    var meta = [];
    if (box.item_category) {
      meta.push(box.item_category);
    }
    if (box.item_model) {
      meta.push(box.item_model);
    }
    if (box.item_authenticity) {
      meta.push(authenticityLabel(box.item_authenticity));
    }
    if (meta.length) {
      var sub = document.createElement("span");
      sub.className = "box-pop-sub";
      sub.textContent = meta.join(" · ");
      pop.appendChild(sub);
    }
    if (box.note) {
      var note = document.createElement("span");
      note.className = "box-pop-note";
      note.textContent = box.note;
      pop.appendChild(note);
    }
    if (box.status === "pending_research") {
      var status = document.createElement("span");
      status.className = "box-pop-status";
      status.textContent = "待考据";
      pop.appendChild(status);
    }

    var rr = rect.getBoundingClientRect();
    var sr = stage.getBoundingClientRect();
    var left = rr.left - sr.left;
    var top = rr.bottom - sr.top + 6;
    left = Math.min(Math.max(left, 8), Math.max(stage.clientWidth - 230, 8));
    if (top + 120 > stage.clientHeight) {
      top = Math.max(rr.top - sr.top - 96, 8);
    }
    pop.style.left = left + "px";
    pop.style.top = top + "px";
    pop.classList.add("visible");
  }

  function authenticityLabel(value) {
    var labels = {
      genuine: "公发正品",
      commercial_version: "商业版",
      replica: "复刻",
      prop: "重演道具",
      unknown: "未知"
    };
    return labels[value] || value;
  }

  function hideBoxCards() {
    Array.prototype.forEach.call(document.querySelectorAll(".box-pop.visible"), function (pop) {
      pop.classList.remove("visible");
    });
  }

  function focusItemCard(boxID) {
    if (!boxID) {
      return;
    }
    var cards = document.querySelectorAll(".item-card[data-box-id]");
    Array.prototype.forEach.call(cards, function (card) {
      card.classList.toggle("item-card-active", card.getAttribute("data-box-id") === String(boxID));
    });
    var target = document.querySelector('.item-card[data-box-id="' + String(boxID) + '"]');
    if (target) {
      target.scrollIntoView({ behavior: "smooth", block: "nearest" });
    }
  }

  function clampPercent(value) {
    var number = Number(value);
    if (!isFinite(number) || number < 0) {
      return "0";
    }
    return String(Math.min(number, 100));
  }

  function init() {
    var stages = document.querySelectorAll("[data-boxes]");
    Array.prototype.forEach.call(stages, function (stage) {
      var raw = stage.getAttribute("data-boxes") || "[]";
      var boxes;
      try {
        boxes = JSON.parse(raw);
      } catch (err) {
        window.console.warn("方框数据解析失败", err);
        return;
      }
      if (Array.isArray(boxes)) {
        renderBoxes(stage, boxes);
      }
    });

    Array.prototype.forEach.call(document.querySelectorAll("[data-box-toggle]"), function (button) {
      button.addEventListener("click", function () {
        var overlays = document.querySelectorAll(".box-overlay");
        if (!overlays.length) {
          return;
        }
        var hidden = overlays[0].classList.toggle("box-hidden");
        button.textContent = hidden ? "显示方框" : "隐藏方框";
      });
    });

    document.addEventListener("click", function (event) {
      if (event.target.closest && event.target.closest(".box-pop")) {
        return;
      }
      if (event.target.classList && event.target.classList.contains("box-rect")) {
        return;
      }
      hideBoxCards();
    });

    Array.prototype.forEach.call(document.querySelectorAll("[data-box-filter-pending]"), function (button) {
      button.addEventListener("click", function () {
        var overlays = document.querySelectorAll(".box-overlay");
        if (!overlays.length) {
          return;
        }
        var filtered = overlays[0].classList.toggle("filter-pending");
        button.classList.toggle("active", filtered);
        button.textContent = filtered ? "显示全部方框" : "仅待考据";
      });
    });
  }

  window.ArmedBoxes = { renderBoxes: renderBoxes };

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
