(function () {
  "use strict";

  document.addEventListener("DOMContentLoaded", function () {
    // 带 data-confirm 的表单在提交前二次确认。
    var forms = document.querySelectorAll("form[data-confirm]");
    Array.prototype.forEach.call(forms, function (form) {
      form.addEventListener("submit", function (event) {
        var message = form.getAttribute("data-confirm") || "确定执行此操作？";
        if (!window.confirm(message)) {
          event.preventDefault();
        }
      });
    });

    // 提示条 6 秒后淡出。
    var flashes = document.querySelectorAll(".flash");
    Array.prototype.forEach.call(flashes, function (el) {
      window.setTimeout(function () {
        el.classList.add("flash-hidden");
      }, 6000);
    });
  });
})();
