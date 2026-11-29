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

      var label = box.label || box.note || "";
      if (label) {
        var title = document.createElementNS(SVG_NS, "title");
        title.textContent = label;
        rect.appendChild(title);
      }
      svg.appendChild(rect);
    });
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
  }

  window.ArmedBoxes = { renderBoxes: renderBoxes };

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
