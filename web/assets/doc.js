/* The print button on a document page; kept out of the page so the strict
   content-security policy needs no inline script. */
(function () {
  "use strict";
  var b = document.getElementById("print");
  if (b) { b.addEventListener("click", function () { window.print(); }); }
})();
