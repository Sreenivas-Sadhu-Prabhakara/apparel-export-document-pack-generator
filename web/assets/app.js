/* Apparel Export Document Pack Generator — the form. All arithmetic and every
   check happen on the server (internal/exportdoc); this file only moves the
   form to and from JSON. */
(function () {
  "use strict";

  var state = null;     // /api/state
  var current = null;   // the shipment being edited

  function byId(id) { return document.getElementById(id); }
  function api(method, path, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) { opts.headers["Content-Type"] = "application/json"; opts.body = JSON.stringify(body); }
    return fetch(path, opts).then(function (r) {
      return r.json().then(function (data) {
        if (!r.ok) { throw new Error(data.error || ("HTTP " + r.status)); }
        return data;
      });
    });
  }
  function flash(msg, level) {
    var f = byId("flash");
    f.textContent = msg; f.dataset.level = level || ""; f.hidden = !msg;
  }
  function fail(err) { flash(err.message, "bad"); window.scrollTo(0, 0); }

  function getPath(obj, path) {
    return path.split(".").reduce(function (o, k) { return o == null ? undefined : o[k]; }, obj);
  }
  function setPath(obj, path, value) {
    var keys = path.split("."), last = keys.pop();
    keys.forEach(function (k) { if (obj[k] == null) { obj[k] = {}; } obj = obj[k]; });
    obj[last] = value;
  }
  function intOf(v) { var n = parseInt(String(v).trim(), 10); return isNaN(n) ? 0 : n; }

  /* ---------- sizes text <-> list ---------- */
  function sizesText(list) {
    return (list || []).map(function (s) { return s.size + ":" + s.qty; }).join(" ");
  }
  function parseSizes(text) {
    var out = [];
    text.split(/[\s,;]+/).filter(Boolean).forEach(function (tok) {
      var m = /^([^:]+):(\d+)$/.exec(tok);
      if (!m) { throw new Error("Sizes: \"" + tok + "\" should look like M:20"); }
      out.push({ size: m[1], qty: parseInt(m[2], 10) });
    });
    return out;
  }

  /* ---------- tables ---------- */
  var styleCols = [
    ["styleNo", "text"], ["description", "text"], ["colour", "text"], ["fabric", "text"],
    ["construction", "select", ["", "knitted", "woven", "other"]], ["hsCode", "text"],
    ["quantity", "int"], ["unit", "select", ["PCS", "SETS", "PAIRS", "DOZ"]],
    ["unitPrice", "dec"], ["igstRate", "dec"]
  ];
  var cartonCols = [
    ["from", "int"], ["to", "int"], ["styleNo", "text"], ["colour", "text"], ["sizes", "sizes"],
    ["netKg", "dec"], ["grossKg", "dec"], ["lengthCm", "int"], ["widthCm", "int"], ["heightCm", "int"]
  ];

  function cell(col, value, rowLabel) {
    var el;
    if (col[1] === "select") {
      el = document.createElement("select");
      col[2].forEach(function (o) { var op = document.createElement("option"); op.value = o; op.textContent = o || "—"; el.appendChild(op); });
      el.value = value || col[2][0];
    } else {
      el = document.createElement("input");
      el.type = col[1] === "int" ? "number" : "text";
      if (col[1] === "dec") { el.inputMode = "decimal"; }
      el.value = col[1] === "sizes" ? sizesText(value) : (value == null ? "" : value);
    }
    el.dataset.f = col[0];
    el.setAttribute("aria-label", rowLabel + " " + col[0]);
    var td = document.createElement("td");
    td.appendChild(el);
    return td;
  }
  function drawTable(id, cols, rows, label) {
    var body = byId(id).querySelector("tbody");
    body.textContent = "";
    rows.forEach(function (row, i) {
      var tr = document.createElement("tr");
      cols.forEach(function (c) { tr.appendChild(cell(c, row[c[0]], label + " " + (i + 1))); });
      var td = document.createElement("td"), del = document.createElement("button");
      del.type = "button"; del.className = "rm"; del.textContent = "Remove";
      del.setAttribute("aria-label", "Remove " + label + " " + (i + 1));
      del.addEventListener("click", function () { tr.remove(); });
      td.appendChild(del); tr.appendChild(td);
      body.appendChild(tr);
    });
  }
  function readTable(id, cols) {
    return Array.prototype.map.call(byId(id).querySelectorAll("tbody tr"), function (tr) {
      var row = {};
      cols.forEach(function (c) {
        var v = tr.querySelector("[data-f='" + c[0] + "']").value;
        row[c[0]] = c[1] === "int" ? intOf(v) : c[1] === "sizes" ? parseSizes(v) : v.trim();
      });
      return row;
    });
  }

  /* ---------- form <-> shipment ---------- */
  function fill(ship) {
    current = ship;
    document.querySelectorAll("[data-s]").forEach(function (el) {
      var v = getPath(ship, el.dataset.s); el.value = v == null ? "" : v;
    });
    drawTable("styles", styleCols, ship.styles || [], "Style");
    drawTable("cartons", cartonCols, ship.cartons || [], "Carton run");
  }
  function collect() {
    var ship = { id: current.id };
    document.querySelectorAll("[data-s]").forEach(function (el) {
      setPath(ship, el.dataset.s, el.hasAttribute("data-int") ? intOf(el.value) : el.value);
    });
    ship.styles = readTable("styles", styleCols);
    ship.cartons = readTable("cartons", cartonCols);
    return ship;
  }
  function fillExporter(e) {
    document.querySelectorAll("[data-e]").forEach(function (el) { el.value = e[el.dataset.e] || ""; });
  }
  function collectExporter() {
    var e = {};
    document.querySelectorAll("[data-e]").forEach(function (el) { e[el.dataset.e] = el.value.trim(); });
    return e;
  }

  /* ---------- the pack ---------- */
  function showPack(p) {
    byId("result").hidden = false;
    var t = p.totals, money = function (m) { return fmt(m, p.currency.exp); };
    var errs = p.issues.filter(function (i) { return i.level === "error"; }).length;
    var tiles = [
      [errs, "errors", errs ? "red" : "green"], [p.issues.length - errs, "warnings", p.issues.length - errs ? "amber" : "green"],
      [p.currency.code + " " + money(t.invoiceMinor), "invoice total (" + p.shipment.incoterm + ")", ""],
      [t.pieces + " / " + t.packedPcs, "pieces invoiced / packed", t.pieces === t.packedPcs ? "green" : "red"],
      [t.cartons, "cartons", ""], [fmt(t.grossGrams, 3) + " kg", "gross weight", ""]
    ];
    var c = byId("counts"); c.textContent = "";
    tiles.forEach(function (x) {
      var d = document.createElement("div"); d.className = "c " + x[2];
      var n = document.createElement("div"); n.className = "n"; n.textContent = x[0];
      var l = document.createElement("div"); l.className = "l"; l.textContent = x[1];
      d.appendChild(n); d.appendChild(l); c.appendChild(d);
    });
    var q = "?id=" + encodeURIComponent(p.shipment.id);
    ["proforma", "invoice", "packing"].forEach(function (d) { byId("doc-" + d).href = "doc/" + d + q; });
    byId("doc-csv").href = "api/packing-list.csv" + q;
    var ul = byId("issues"); ul.textContent = "";
    if (!p.issues.length) {
      var ok = document.createElement("li"); ok.className = "ok"; ok.textContent = "No problems found. Still check the HS codes and rates with your broker.";
      ul.appendChild(ok);
    }
    p.issues.forEach(function (i) {
      var li = document.createElement("li"); li.className = i.level;
      li.textContent = i.message + "  [" + i.docs.join(", ") + "]";
      ul.appendChild(li);
    });
  }
  // fmt mirrors FormatDecimal for display only; the documents use the server's.
  function fmt(n, places) {
    var neg = n < 0, s = String(Math.abs(n)).padStart(places + 1, "0");
    var whole = s.slice(0, s.length - places), frac = s.slice(s.length - places);
    whole = whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
    return (neg ? "-" : "") + whole + (places ? "." + frac : "");
  }

  /* ---------- loading ---------- */
  function loadState(selectId) {
    return api("GET", "api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      fillExporter(s.exporter);
      var cur = byId("s-cur"); cur.textContent = "";
      s.currencies.forEach(function (c) { var o = document.createElement("option"); o.value = c.code; o.textContent = c.code + " — " + c.major; cur.appendChild(o); });
      var inco = byId("s-inco"); inco.textContent = "";
      s.incoterms.forEach(function (t) { var o = document.createElement("option"); o.value = o.textContent = t; inco.appendChild(o); });
      var pick = byId("pick"); pick.textContent = "";
      if (!s.shipments.length) {
        var none = document.createElement("option"); none.value = ""; none.textContent = "No shipments yet — start one or load the example"; pick.appendChild(none);
      }
      s.shipments.forEach(function (sh) {
        var o = document.createElement("option"); o.value = sh.id;
        o.textContent = sh.id + (sh.invoiceNo ? " · " + sh.invoiceNo : "") + (sh.buyer ? " · " + sh.buyer : "") + " — " + (sh.errors ? sh.errors + " errors" : "ready");
        pick.appendChild(o);
      });
      var id = selectId || (s.shipments[0] && s.shipments[0].id);
      if (id) { pick.value = id; return openShipment(id); }
      fill({ id: "", styles: [], cartons: [] });
      byId("result").hidden = true;
    });
  }
  function openShipment(id) {
    return api("GET", "api/shipment?id=" + encodeURIComponent(id)).then(function (p) { fill(p.shipment); showPack(p); });
  }

  /* ---------- actions ---------- */
  function save() {
    if (!current || !current.id) { return Promise.reject(new Error("Start a new shipment or open one first.")); }
    var ship;
    try { ship = collect(); } catch (e) { return Promise.reject(e); }
    return api("PUT", "api/exporter", collectExporter())
      .then(function () { return api("PUT", "api/shipment", ship); })
      .then(function (p) { return loadState(p.shipment.id); })
      .then(function () { flash("Saved. The documents below are printed from what you just saved.", "ok"); });
  }
  function startNew(copyFrom) {
    var id = byId("new-id").value.trim();
    if (!id) { flash("Type a short name for the new shipment first.", "bad"); byId("new-id").focus(); return; }
    if (state.shipments.some(function (s) { return s.id === id; })) { flash("A shipment called " + id + " already exists.", "bad"); return; }
    var ship = copyFrom ? collect() : { styles: [], cartons: [] };
    ship.id = id;
    if (copyFrom) { ship.invoiceNo = ""; ship.invoiceDate = ""; ship.proformaNo = ""; ship.proformaDate = ""; }
    api("PUT", "api/shipment", ship).then(function () { byId("new-id").value = ""; return loadState(id); }).catch(fail);
  }

  byId("ship-form").addEventListener("submit", function (e) { e.preventDefault(); save().catch(fail); });
  byId("pick").addEventListener("change", function () { if (this.value) { openShipment(this.value).catch(fail); } });
  byId("new-btn").addEventListener("click", function () { startNew(false); });
  byId("copy-btn").addEventListener("click", function () {
    if (!current || !current.id) { flash("Open a shipment to copy first.", "bad"); return; }
    try { startNew(true); } catch (e) { fail(e); }
  });
  byId("sample-btn").addEventListener("click", function () {
    api("POST", "api/sample").then(function () { return loadState("example-1"); })
      .then(function () { flash("Loaded the worked example. Its exporter details are only filled in if yours were blank.", "ok"); }).catch(fail);
  });
  byId("delete-btn").addEventListener("click", function () {
    if (!current || !current.id) { return; }
    if (!window.confirm("Delete shipment " + current.id + "? This cannot be undone.")) { return; }
    api("DELETE", "api/shipment?id=" + encodeURIComponent(current.id)).then(function () { return loadState(); }).catch(fail);
  });
  byId("add-style").addEventListener("click", function () {
    var rows = readTable("styles", styleCols); rows.push({ unit: "PCS" }); drawTable("styles", styleCols, rows, "Style");
  });
  byId("add-carton").addEventListener("click", function () {
    var rows; try { rows = readTable("cartons", cartonCols); } catch (e) { fail(e); return; }
    var last = rows[rows.length - 1];
    rows.push(last ? { from: last.to + 1, to: last.to + 1, sizes: [], lengthCm: last.lengthCm, widthCm: last.widthCm, heightCm: last.heightCm } : { from: 1, to: 1, sizes: [] });
    drawTable("cartons", cartonCols, rows, "Carton run");
  });

  loadState().catch(fail);
})();
