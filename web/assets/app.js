/* Handicraft GST Invoice & E-Way Bill: the local interface.
 *
 * Every rule lives in the Go package behind /api. This page reads the answers
 * and draws them; it works out no tax, no verdict and no date for itself, so
 * there is no second copy of a rule to drift from the tested one.
 *
 * Everything is built with createElement and textContent, never innerHTML:
 * a buyer's name is whatever was typed, and it goes into the page as text. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  function byId(id) { return document.getElementById(id); }
  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function add(parent) { for (var i = 1; i < arguments.length; i++) if (arguments[i]) parent.appendChild(arguments[i]); return parent; }

  function flash(msg, level) {
    var b = byId("flash");
    b.textContent = msg || "";
    if (level) b.setAttribute("data-level", level); else b.removeAttribute("data-level");
    b.hidden = !msg;
    if (msg) b.scrollIntoView({ block: "nearest" });
  }

  function api(method, path, body) {
    var o = { method: method, headers: {} };
    if (body !== undefined) { o.headers["Content-Type"] = "application/json"; o.body = JSON.stringify(body); }
    return fetch(path, o).then(function (r) {
      return r.json().catch(function () { throw new Error("the tool returned " + r.status + " with no answer"); })
        .then(function (p) { if (!r.ok) throw new Error((p && p.error) || ("the tool returned " + r.status)); return p; });
    });
  }
  function fail(e) { flash(e && e.message ? e.message : String(e), "bad"); }

  /* Paise (an integer) as rupees with Indian grouping: 1,23,456.78. */
  function rs(p) {
    var neg = p < 0; if (neg) p = -p;
    var r = Math.floor(p / 100), ps = p % 100, d = String(r), out;
    if (d.length <= 3) out = d;
    else { out = d.slice(-3); d = d.slice(0, -3); while (d.length > 2) { out = d.slice(-2) + "," + out; d = d.slice(0, -2); } out = d + "," + out; }
    return (neg ? "-" : "") + "Rs " + out + "." + (ps < 10 ? "0" : "") + ps;
  }
  function pct(r) { var w = Math.floor(r / 1000), f = r % 1000; return f === 0 ? String(w) : (w + "." + String(f + 1000).slice(1)).replace(/0+$/, ""); }
  function qty(m) { var w = Math.floor(m / 1000), f = m % 1000; return f === 0 ? String(w) : (w + "." + String(f + 1000).slice(1)).replace(/0+$/, ""); }
  function ist(t) {
    if (!t || t.indexOf("0001-") === 0) return "";
    var d = new Date(t), s = new Date(d.getTime() + 330 * 60000).toISOString();
    return s.slice(8, 10) + " " + ["Jan","Feb","Mar","Apr","May","Jun","Jul","Aug","Sep","Oct","Nov","Dec"][+s.slice(5, 7) - 1] + " " + s.slice(0, 4) + ", " + s.slice(11, 16) + " IST";
  }
  /* Today in India, taken at the moment it is needed, never at page load. */
  function todayIST() { return new Date(Date.now() + 330 * 60000).toISOString().slice(0, 10); }
  function nowIST() { return new Date(Date.now() + 330 * 60000).toISOString().slice(0, 16); }

  function field(labelText, input, hint) {
    var f = el("div", "field"), l = el("label", null, labelText);
    if (!input.id) input.id = "f" + Math.random().toString(36).slice(2, 9);
    l.htmlFor = input.id;
    if (hint) { l.appendChild(document.createTextNode(" ")); l.appendChild(el("span", "hint", hint)); }
    var wrap = input.tagName === "SELECT" || input.type === "checkbox" ? input : add(el("div", "inp"), input);
    return add(f, l, wrap);
  }
  function input(type, value, attrs) {
    var i = el("input"); i.type = type; i.value = value || "";
    if (attrs) Object.keys(attrs).forEach(function (k) { i.setAttribute(k, attrs[k]); });
    return i;
  }
  function selectOf(opts, value) {
    var s = el("select");
    opts.forEach(function (o) { var op = el("option", null, o[1]); op.value = o[0]; s.appendChild(op); });
    s.value = value === undefined ? "" : value;
    return s;
  }
  function msgs(list, cls, tag) {
    if (!list || !list.length) return null;
    var ul = el("ul", "msgs " + cls);
    list.forEach(function (m) { var li = el("li"); li.appendChild(el("span", "tagk", tag)); li.appendChild(document.createTextNode(m)); ul.appendChild(li); });
    return ul;
  }
  function kv(pairs) {
    var dl = el("dl", "kv");
    pairs.forEach(function (p) { if (p) add(dl, add(el("div"), el("dt", null, p[0]), el("dd", null, p[1]))); });
    return dl;
  }

  /* ---------- state ---------- */

  var S = null;
  var stateNames = {};

  function load() {
    return api("GET", "/api/state").then(function (s) {
      S = s;
      stateNames = { 99: "Outside India" };
      s.states.forEach(function (o) { stateNames[o.code] = o.name.slice(3); });
      byId("data-file").textContent = "Your register is kept in " + s.dataFile + ". Only someone who can open that file on this computer can read it.";
      drawGate(); drawRegister(); drawRates(); drawSettings();
      return s;
    }).catch(fail);
  }

  function drawGate() {
    var g = byId("gate"), todo = [];
    if (!S.profile.name || !S.profile.gstin || !S.profile.addr) todo.push("Enter your trade name, address and GSTIN under Settings.");
    if (!S.profile.maxAato) todo.push("Enter your highest turnover in any year from 2017-18 under Settings. Until then the tool cannot say whether an invoice to a registered buyer needs an IRN, so it will not issue one.");
    if (!S.paramsConfirmed) todo.push("Check the statutory figures under Settings against current rules and confirm them. Until then every document is a draft.");
    clear(g);
    if (!todo.length) { g.hidden = true; return; }
    g.appendChild(el("strong", null, "Before the first document"));
    var ul = el("ul"); todo.forEach(function (t) { ul.appendChild(el("li", null, t)); }); g.appendChild(ul);
    g.hidden = false;
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
    if (name === "register" && S) load();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- the line editor, shared by invoices and challans ---------- */

  function blankLine() { return { desc: "", hsn: "", qty: "", unit: "pcs", price: "", row: "", ownRate: "", ownSource: "" }; }

  function LineEditor(host, onChange) {
    this.host = host; this.lines = [blankLine()]; this.cards = []; this.onChange = onChange;
    this.render();
  }
  LineEditor.prototype.render = function () {
    var self = this;
    clear(this.host); this.cards = [];
    this.lines.forEach(function (ln, i) {
      var card = el("div", "lcard"), head = el("div", "lhead"), grid = el("div", "lgrid");
      head.appendChild(el("span", null, "Line " + (i + 1)));
      if (self.lines.length > 1) {
        var rm = el("button", "linkbtn", "Remove line " + (i + 1)); rm.type = "button";
        rm.addEventListener("click", function () { self.lines.splice(i, 1); self.render(); self.onChange(); });
        head.appendChild(rm);
      }
      var desc = input("text", ln.desc, { placeholder: "Carved rosewood elephant, 12 inch" });
      var hsn = input("text", ln.hsn, { inputmode: "numeric", placeholder: "4420" });
      var q = input("text", ln.qty, { inputmode: "decimal", placeholder: "4" });
      var unit = input("text", ln.unit, { placeholder: "pcs" });
      var price = input("text", ln.price, { inputmode: "decimal", placeholder: "2,500" });
      var d = field("Goods", desc); d.className += " wide";
      add(grid, d, field("HSN", hsn), field("Quantity", q), field("Unit", unit), field("Unit price, Rs", price, "before tax"));
      var pick = selectOf([["", "— work it out to see the rows that fit —"], ["own", "Type my own rate"]], ln.row === "own" ? "own" : "");
      var pf = field("Rate-table row", pick, "you choose; the tool never picks for you"); pf.className += " rowpick";
      var own = el("div", "row2"), orate = input("text", ln.ownRate, { inputmode: "decimal", placeholder: "18" }), osrc = input("text", ln.ownSource, { placeholder: "9/2025-CT(Rate), Schedule III, S.No. ..." });
      add(own, field("Your rate, per cent", orate), field("Where you read it", osrc));
      own.hidden = ln.row !== "own";
      add(card, head, grid, pf, own);
      self.host.appendChild(card);

      function bind(inp, key, clears) {
        inp.addEventListener("change", function () {
          ln[key] = inp.value;
          if (clears && ln.row !== "own") { ln.row = ""; pick.value = ""; } // a row chosen for another HSN must not carry over
          self.onChange();
        });
      }
      bind(desc, "desc"); bind(hsn, "hsn", true); bind(q, "qty"); bind(unit, "unit"); bind(price, "price"); bind(orate, "ownRate"); bind(osrc, "ownSource");
      pick.addEventListener("change", function () { ln.row = pick.value; own.hidden = ln.row !== "own"; self.onChange(); });
      self.cards.push({ pick: pick, own: own });
    });
  };
  LineEditor.prototype.addLine = function () { this.lines.push(blankLine()); this.render(); };
  /* Offer each line the rows the server says fit it; keep a choice only if it still fits. */
  LineEditor.prototype.choices = function (choices) {
    var self = this;
    (choices || []).forEach(function (fit, i) {
      var c = self.cards[i], ln = self.lines[i];
      if (!c) return;
      var keep = ln.row;
      clear(c.pick);
      var first = el("option", null, fit && fit.length ? "— choose the row that describes these goods (" + fit.length + " fit) —" : "— no row in this tool's data fits; type your own rate —");
      first.value = ""; c.pick.appendChild(first);
      (fit || []).forEach(function (cand) {
        var r = cand.row;
        var label = (r.exempt ? "Exempt" : pct(r.rate) + "%") + " · " + (r.own ? "your row" : "S.No. " + r.serial) + " · " + r.goods + (cand.broader ? " (row is narrower than your HSN)" : "") + (cand.confirmed ? "" : " · not yet checked");
        var op = el("option", null, label); op.value = r.id; c.pick.appendChild(op);
      });
      var o = el("option", null, "Type my own rate"); o.value = "own"; c.pick.appendChild(o);
      var still = keep === "own" || (fit || []).some(function (cand) { return cand.row.id === keep; });
      ln.row = still ? keep : "";
      c.pick.value = ln.row;
      c.own.hidden = ln.row !== "own";
    });
  };
  LineEditor.prototype.value = function () { return this.lines.map(function (l) { return Object.assign({}, l); }); };

  /* A date input that was filled in for the user follows the calendar; one the user typed stays. */
  function autoDate(inp) {
    inp.value = todayIST(); inp.dataset.auto = "1";
    inp.addEventListener("input", function () { inp.dataset.auto = "0"; });
  }
  function dateOf(inp) { if (inp.dataset.auto === "1") inp.value = todayIST(); return inp.value; }

  /* ---------- result panels ---------- */

  function verdictBox(title, v) {
    var words = { "needed": "Needed", "not-needed": "Not needed", "unknown": "Cannot tell", "exempt": "Not needed (exempt goods)" };
    var b = el("div", "verdict " + v.code);
    add(b, el("p", "k", title), el("p", "v", words[v.code] || v.code), el("p", null, v.text), el("p", "rule", v.rule));
    return b;
  }

  function calcLines(calc, intra) {
    var box = el("div", "calc");
    calc.forEach(function (l, i) {
      var c = el("div", "cl"), t = el("div", "t", (i + 1) + ". " + l.desc);
      t.appendChild(el("span", "treat " + l.treatment, l.treatment));
      add(c, t, el("div", "b", "HSN " + l.hsn + " · " + l.basis));
      c.appendChild(kv([
        ["Qty", qty(l.qty) + " " + l.unit], ["Unit price", rs(l.price)], ["Taxable value", rs(l.taxable)], ["Rate", pct(l.rate) + "%"],
        intra ? ["CGST", rs(l.cgst)] : ["IGST", rs(l.igst)], intra ? ["SGST", rs(l.sgst)] : null, ["Line total", rs(l.total)]
      ]));
      box.appendChild(c);
    });
    return box;
  }

  function totalsBox(t, intra) {
    var b = el("div", "totals");
    b.appendChild(kv([["Taxable value", rs(t.taxable)], t.nonTaxed ? ["of which exempt or nil", rs(t.nonTaxed)] : null,
      intra ? ["CGST", rs(t.cgst)] : ["IGST", rs(t.igst)], intra ? ["SGST", rs(t.sgst)] : null, ["Total", rs(t.total)]]));
    b.appendChild(el("p", "hint", "Tax is worked out per line and rounded to the nearest paisa, half a paisa up. Totals are the sum of the lines. The total is not rounded to the rupee."));
    return b;
  }

  /* ---------- invoice ---------- */

  var invLines = new LineEditor(byId("i-lines"), function () { if (invChecked) checkInvoice(); });
  var invChecked = false;
  autoDate(byId("i-date"));
  byId("i-add").addEventListener("click", function () { invLines.addLine(); });

  function stateOptions(sel, blank) {
    clear(sel);
    var o = el("option", null, blank); o.value = "0"; sel.appendChild(o);
    S.states.forEach(function (s) { var op = el("option", null, s.name); op.value = s.code; sel.appendChild(op); });
  }

  function invoiceInput() {
    return {
      number: byId("i-number").value.trim(), date: dateOf(byId("i-date")), supplyDate: byId("i-supply").value,
      kind: byId("i-kind").value, sellerGstin: S.profile.gstin, sellerName: S.profile.name, sellerAddr: S.profile.addr,
      buyer: { gstin: byId("i-bgstin").value.trim(), name: byId("i-bname").value.trim(), addr: byId("i-baddr").value.trim(), state: +byId("i-bstate").value },
      pos: +byId("i-pos").value, lutRef: byId("i-lut").value.trim(), lines: invLines.value()
    };
  }

  function checkInvoice() {
    invChecked = true;
    return api("POST", "/api/invoice/preview", invoiceInput()).then(function (v) {
      invLines.choices(v.choices);
      drawInvoiceResult(v);
    }).catch(fail);
  }
  byId("i-check").addEventListener("click", checkInvoice);
  ["i-kind", "i-bgstin", "i-bstate", "i-pos", "i-date", "i-supply", "i-lut", "i-number"].forEach(function (id) {
    byId(id).addEventListener("change", function () { if (id === "i-kind") byId("i-lut-field").hidden = byId("i-kind").value.indexOf("-lut") < 0; if (invChecked) checkInvoice(); });
  });

  function drawInvoiceResult(v) {
    var host = byId("i-result"); clear(host);
    var box = el("div", "result");
    var dt = el("div", "doctype");
    add(dt, el("span", "v", v.docType || "—"), el("span", "r", v.docRule || ""));
    if (!v.ready) dt.appendChild(el("span", "stamp" + (v.errors.length ? " bad" : ""), v.errors.length ? "NOT READY" : "DRAFT"));
    box.appendChild(dt);
    add(box, msgs(v.errors, "bad", "FIX"), msgs(v.draft, "draft", "DRAFT"), msgs(v.warnings, "warn", "NOTE"));
    if (v.calc.length) {
      box.appendChild(el("p", "hint", (v.intra ? "Intra-State: CGST and SGST, half the rate each." : v.kind === "domestic" ? "Inter-State: IGST." : "Zero-rated export or SEZ supply: IGST column" + (v.kind.indexOf("-lut") > 0 ? ", nil under LUT." : ", charged and refundable.")) +
        (v.placeState ? " Place of supply: " + (stateNames[v.placeState] || v.placeState) + "." : "")));
      add(box, calcLines(v.calc, v.intra), totalsBox(v.totals, v.intra));
    }
    if (v.endorsement) box.appendChild(el("p", "hint mono", "Printed on the invoice: " + v.endorsement + " (wording as this tool has it; check it against Rule 46)."));
    add(box, add(el("div", "verdicts"), verdictBox("E-invoice (IRN)", v.irn), verdictBox("E-way bill", v.ewb)));
    var row = el("div", "btnrow"), issue = el("button", "btn primary", "Issue " + (v.docType || "invoice").toLowerCase());
    issue.type = "button"; issue.disabled = !v.ready;
    issue.addEventListener("click", function () {
      api("POST", "/api/invoice", invoiceInput()).then(function (r) {
        flash("Issued " + r.entry.invoice.number + ". It is in the Register, where you can print it." + (r.warnings && r.warnings.length ? " Note: " + r.warnings.join(" ") : ""), "ok");
        byId("i-number").value = ""; invLines.lines = [blankLine()]; invLines.render(); clear(byId("i-result")); invChecked = false;
        load();
      }).catch(fail);
    });
    row.appendChild(issue);
    if (!v.ready) row.appendChild(el("span", "hint", "Issue stays off until everything marked FIX or DRAFT is dealt with."));
    box.appendChild(row);
    host.appendChild(box);
  }

  function suggest(kind, numberId, dateId, fallback) {
    var cur = byId(numberId).value.trim(), prefix = cur.replace(/[0-9]+$/, "") || fallback;
    api("GET", "/api/next?kind=" + kind + "&prefix=" + encodeURIComponent(prefix) + "&date=" + encodeURIComponent(dateOf(byId(dateId))))
      .then(function (r) { byId(numberId).value = r.number; }).catch(fail);
  }
  byId("i-next").addEventListener("click", function () { suggest("invoice", "i-number", "i-date", "INV/"); });

  /* ---------- challan ---------- */

  var chLines = new LineEditor(byId("c-lines"), function () { if (chChecked) checkChallan(); });
  var chChecked = false;
  autoDate(byId("c-date"));
  byId("c-add").addEventListener("click", function () { chLines.addLine(); });
  byId("c-next").addEventListener("click", function () { suggest("challan", "c-number", "c-date", "DC/"); });

  function challanInput() {
    return {
      number: byId("c-number").value.trim(), date: dateOf(byId("c-date")), purpose: byId("c-purpose").value,
      goodsClass: byId("c-purpose").value === "jobwork" ? byId("c-class").value : "", event: byId("c-event").value.trim(),
      fromGstin: S.profile.gstin, fromName: S.profile.name, fromAddr: S.profile.addr,
      to: { gstin: byId("c-tgstin").value.trim(), name: byId("c-tname").value.trim(), addr: byId("c-taddr").value.trim(),
        place: byId("c-tplace").value.trim(), pin: byId("c-tpin").value.trim(), state: +byId("c-tstate").value },
      dueBack: byId("c-due").value, lines: chLines.value()
    };
  }
  function checkChallan() {
    chChecked = true;
    return api("POST", "/api/challan/preview", challanInput()).then(function (c) { chLines.choices(c.choices); drawChallanResult(c); }).catch(fail);
  }
  byId("c-check").addEventListener("click", checkChallan);
  ["c-purpose", "c-class", "c-tgstin", "c-tstate", "c-date", "c-due", "c-number", "c-tpin"].forEach(function (id) {
    byId(id).addEventListener("change", function () {
      if (id === "c-purpose") { byId("c-class-field").hidden = byId("c-purpose").value !== "jobwork"; if (byId("c-purpose").value !== "jobwork") byId("c-class").value = ""; }
      if (chChecked) checkChallan();
    });
  });

  function drawChallanResult(c) {
    var host = byId("c-result"); clear(host);
    var box = el("div", "result"), dt = el("div", "doctype");
    add(dt, el("span", "v", "Delivery challan"), el("span", "r", c.purposeName || ""));
    if (!c.ready) dt.appendChild(el("span", "stamp" + (c.errors.length ? " bad" : ""), c.errors.length ? "NOT READY" : "DRAFT"));
    box.appendChild(dt);
    add(box, msgs(c.errors, "bad", "FIX"), msgs(c.draft, "draft", "DRAFT"), msgs(c.warnings, "warn", "NOTE"));
    if (c.calc.length) {
      box.appendChild(el("p", "hint", "No tax is charged on a challan. The tax shown is at each line's rate, for the e-way bill value only."));
      add(box, calcLines(c.calc, c.intra), totalsBox(c.totals, c.intra));
    }
    var clock = el("div", "verdict " + (c.returnBy ? "unknown" : "not-needed"));
    add(clock, el("p", "k", "Return limit"), el("p", "v", c.returnBy ? "Back by " + c.returnBy : (c.purpose === "jobwork" && c.goodsClass === "tools" ? "No legal limit" : "No legal limit known to this tool")),
      el("p", null, c.clockRule || (c.purpose === "exhibition" ? "This tool knows no legal return limit for exhibition stock. It keeps your own due-back date." : "")));
    add(box, add(el("div", "verdicts"), verdictBox("E-way bill", c.ewb), clock));
    var row = el("div", "btnrow"), issue = el("button", "btn primary", "Issue challan");
    issue.type = "button"; issue.disabled = !c.ready;
    issue.addEventListener("click", function () {
      api("POST", "/api/challan", challanInput()).then(function (r) {
        flash("Issued challan " + r.entry.challan.number + ". Record its e-way bill and the goods coming back in the Register." + (r.warnings && r.warnings.length ? " Note: " + r.warnings.join(" ") : ""), "ok");
        byId("c-number").value = ""; chLines.lines = [blankLine()]; chLines.render(); clear(byId("c-result")); chChecked = false;
        load();
      }).catch(fail);
    });
    row.appendChild(issue);
    box.appendChild(row);
    host.appendChild(box);
  }

  /* ---------- register ---------- */

  var chipFor = {
    "valid": ["green", "valid"], "awaiting-irn": ["red", "not valid until its IRN is recorded"], "cancelled": ["", "cancelled"], "open": ["", "goods out"],
    "running": ["green", "e-way bill valid"], "window": ["amber", "extension window open"], "grace": ["red", "e-way bill EXPIRED"], "expired": ["red", "e-way bill expired"], "arrived": ["", "arrived"],
    "overdue": ["red", "job-work limit passed"], "soon": ["amber", "job-work limit near"], "back": ["green", "all goods back"]
  };
  function chip(code) { var c = chipFor[code] || ["", code]; return el("span", "chip " + c[0], c[1]); }

  function subForm(host, title, fields, submitText, send) {
    var f = el("form", "sub"); f.appendChild(el("p", "hint", title));
    var grid = el("div", "row3"); fields.forEach(function (x) { grid.appendChild(x[0]); }); f.appendChild(grid);
    var b = el("button", "btn primary small", submitText); b.type = "submit";
    var x = el("button", "btn ghost small", "Close"); x.type = "button"; x.addEventListener("click", function () { f.remove(); });
    add(f, add(el("div", "btnrow"), b, x));
    f.addEventListener("submit", function (e) {
      e.preventDefault();
      var vals = fields.map(function (x) { return x[1].type === "checkbox" ? x[1].checked : x[1].value; });
      send.apply(null, vals).then(function (r) {
        flash(r && r.warnings && r.warnings.length ? "Recorded. Note: " + r.warnings.join(" ") : "Recorded.", r && r.warnings && r.warnings.length ? "bad" : "ok");
        load();
      }).catch(fail);
    });
    host.appendChild(f);
    var first = f.querySelector("input,select"); if (first) first.focus();
  }
  function fi(label, type, value, attrs, hint) { var i = input(type, value, attrs); return [field(label, i, hint), i]; }
  function checkbox(label) {
    var i = input("checkbox"); var f = el("div", "field check"), l = el("label"); add(l, i, document.createTextNode(" " + label)); f.appendChild(l); return [f, i];
  }

  function drawRegister() {
    var list = byId("reg-list"); clear(list);
    var reg = S.register, counts = { irn: 0, ewb: 0, back: 0 };
    byId("reg-empty").hidden = reg.length > 0;
    reg.forEach(function (d) {
      var e = d.entry, isInv = !!e.invoice, doc = isInv ? e.invoice : e.challan;
      var card = el("div", "doc" + (d.status === "cancelled" ? " cancelled" : ""));
      var t = el("div", "dtitle");
      add(t, el("span", "num", d.number), el("span", null, d.title), chip(d.status), el("span", "amt", rs(d.total)));
      card.appendChild(t);
      var who = isInv ? (doc.buyer.name || "Unregistered buyer") + (doc.buyer.gstin ? " · " + doc.buyer.gstin : "") : (doc.to.name + ", " + doc.to.place + " · " + doc.purposeName);
      card.appendChild(el("p", "meta", "Dated " + d.date + " · " + who + " · entry " + e.id + ", recorded " + ist(e.recordedAt)));
      var facts = el("ul", "facts");
      if (d.cancelled) facts.appendChild(el("li", null, "Cancelled (entry " + d.cancelled.id + ", " + ist(d.cancelled.recordedAt) + "): " + d.cancelled.reason + ". The number stays used."));
      if (isInv) {
        facts.appendChild(el("li", null, "IRN: " + (d.irn ? d.irn + " · ack " + d.ackNo + " of " + d.ackDate : doc.irn.text)));
        if (d.status === "awaiting-irn") counts.irn++;
      }
      facts.appendChild(el("li", null, "E-way bill: " + doc.ewb.text));
      d.ewbs.forEach(function (w, i) {
        var li = el("li"); li.appendChild(chip(w.state));
        li.appendChild(document.createTextNode(" No. " + w.number + " · " + w.distanceKm + " km by " + w.mode + (w.vehicle ? " · " + w.vehicle : "") + " · generated " + ist(w.generatedAt) + ". " + w.text));
        if (w.state === "grace" || w.state === "window") counts.ewb++;
        if (w.state !== "arrived" && d.status !== "cancelled") {
          var b = el("button", "linkbtn", "Goods arrived"); b.type = "button";
          b.addEventListener("click", function () {
            subForm(card, "When did the goods on " + w.number + " arrive?", [fi("Arrived at, India time", "datetime-local", nowIST())], "Record arrival",
              function (at) { return api("POST", "/api/arrived", { id: d.ewbIds[i], at: at }); });
          });
          li.appendChild(document.createTextNode(" ")); li.appendChild(b);
        }
        facts.appendChild(li);
      });
      if (d.clock) {
        var cl = el("li"); cl.appendChild(chip(d.clock.state)); cl.appendChild(document.createTextNode(" " + d.clock.text));
        facts.appendChild(cl);
        if (d.clock.state === "overdue" || d.clock.state === "soon") counts.back++;
        if (doc.dueBack && !d.backOn) facts.appendChild(el("li", null, "Your own due-back date: " + doc.dueBack + (doc.dueBack < todayIST() ? " (passed)" : "") + "."));
      }
      d.returns.forEach(function (r) { facts.appendChild(el("li", null, "Back on " + r.on + (r.allBack ? " (everything)" : " (part)") + ": " + r.reason)); });
      card.appendChild(facts);

      var acts = el("div", "acts");
      function act(text, fn) { var b = el("button", null, text); b.type = "button"; b.addEventListener("click", fn); acts.appendChild(b); }
      act("Print", function () { printDoc(d); });
      if (d.status !== "cancelled") {
        if (isInv && doc.irn.code === "needed" && !d.irn) act("Record IRN", function () {
          subForm(card, "Copy these from the IRP after reporting the invoice there. This tool does not talk to the IRP.", [
            fi("IRN", "text", "", { maxlength: "64", placeholder: "64 characters" }), fi("Acknowledgement number", "text", ""), fi("Acknowledgement date", "date", todayIST())],
          "Record IRN", function (irn, ack, ackDate) { return api("POST", "/api/irn", { id: e.id, irn: irn, ackNo: ack, ackDate: ackDate }); });
        });
        act("E-way bill", function () { ewbForm(card, d, doc); });
        if (!isInv && doc.purpose !== "ownuse" && !d.backOn) act("Goods back", function () {
          subForm(card, "Record goods coming back, or supplied from the job worker's place.", [
            fi("Back on", "date", todayIST()), fi("What came back", "text", "", { placeholder: "8 of 10 dupattas" }), checkbox("Everything on this challan is now back")],
          "Record", function (on, note, all) { return api("POST", "/api/return", { id: e.id, on: on, reason: note, allBack: all }); });
        });
        act("Cancel", function () {
          subForm(card, "Cancelling keeps the document in the register and its number used. If an IRN or e-way bill was generated, cancel it on its portal too. The portals allow that only for a short time; after that, a credit note is the usual way (check current rules).", [
            fi("Why", "text", "", { placeholder: "Wrong buyer GSTIN" })], "Cancel " + d.number, function (reason) { return api("POST", "/api/cancel", { id: e.id, reason: reason }); });
        });
      }
      card.appendChild(acts);
      list.appendChild(card);
    });
    var c = byId("reg-counts"); clear(c);
    [["Documents", reg.length, ""], ["Awaiting an IRN", counts.irn, counts.irn ? "red" : ""], ["E-way bills to extend or replace", counts.ewb, counts.ewb ? "red" : ""], ["Job-work limits near or passed", counts.back, counts.back ? "amber" : ""]]
      .forEach(function (x) { add(c, add(el("div", "c " + x[2]), el("div", "n", x[1]), el("div", "l", x[0]))); });
  }

  function ewbForm(card, d, doc) {
    var f = el("form", "sub");
    f.appendChild(el("p", "hint", doc.ewb.text + " Generate the bill on the e-way bill portal yourself; this tool sends nothing there. First work out the validity it will get, print the working sheet to copy from, then record the number the portal gives."));
    var km = input("text", "", { inputmode: "numeric", placeholder: "350" }), mode = selectOf(S.modes.map(function (m) { return [m, m]; }), "road");
    var odcI = input("checkbox"), veh = input("text", "", { placeholder: "KA01AB1234" });
    var odc = el("div", "field check"), odl = el("label"); add(odl, odcI, document.createTextNode(" Over-dimensional cargo, or a ship leg")); odc.appendChild(odl);
    add(f, add(el("div", "row3"), field("Distance, km", km), field("Mode", mode), field("Vehicle number", veh)), odc);
    var out = el("div"); f.appendChild(out);
    var no = input("text", "", { inputmode: "numeric", placeholder: "12 or 14 digits" }), at = input("datetime-local", nowIST());
    add(f, add(el("div", "row2"), field("E-way bill number, from the portal", no), field("Generated at, India time", at, "as the portal printed it")));
    var pv = el("button", "btn ghost small", "Work out the validity"); pv.type = "button";
    var sh = el("button", "btn ghost small", "Print the working sheet"); sh.type = "button";
    var rec = el("button", "btn primary small", "Record the e-way bill"); rec.type = "submit";
    var x = el("button", "btn ghost small", "Close"); x.type = "button"; x.addEventListener("click", function () { f.remove(); });
    add(f, add(el("div", "btnrow"), pv, sh, rec, x));
    function body() { return { doc: d.entry.id, number: no.value, generatedAt: at.value, distanceKm: parseInt(km.value, 10) || 0, mode: mode.value, odc: odcI.checked, vehicle: veh.value }; }
    pv.addEventListener("click", function () {
      var b = body(); b.generatedAt = "";
      api("POST", "/api/ewb/preview", b).then(function (s) {
        clear(out); out.appendChild(el("p", "verdict not-needed", "If generated now: " + s.days + " day(s) for " + s.distanceKm + " km, valid until " + ist(s.validUntil) + ". Extension window " + ist(s.opens) + " to " + ist(s.closes) + "."));
      }).catch(fail);
    });
    sh.addEventListener("click", function () { printSheet(d, doc, body()); });
    f.addEventListener("submit", function (ev) {
      ev.preventDefault();
      api("POST", "/api/ewb", body()).then(function () { flash("E-way bill recorded.", "ok"); load(); }).catch(fail);
    });
    card.appendChild(f); km.focus();
  }

  /* ---------- printing: the layout below is this tool's own ---------- */

  function cell(tag, text, cls) { return el(tag, cls, text); }
  function partyBlock(title, lines) { var d = el("div"); d.appendChild(el("strong", null, title)); lines.forEach(function (l) { if (l) d.appendChild(el("div", null, l)); }); return d; }

  function printDoc(d) {
    var p = byId("print"); clear(p);
    var e = d.entry, inv = e.invoice, ch = e.challan, doc = inv || ch;
    var w = el("div", "pdoc");
    w.appendChild(el("h1", null, inv ? inv.docType : "Delivery challan"));
    var top = el("div", "ptop");
    add(top, partyBlock(inv ? "Supplier" : "Consignor", [inv ? inv.sellerName : ch.fromName, inv ? inv.sellerAddr : ch.fromAddr, "GSTIN " + (inv ? inv.sellerGstin : ch.fromGstin)]),
      partyBlock(inv ? "Recipient" : "Consignee", inv ? [inv.buyer.name, inv.buyer.addr, inv.buyer.gstin ? "GSTIN " + inv.buyer.gstin : "Unregistered", "Place of supply: " + (stateNames[inv.placeState] || "") + " (" + inv.placeState + ")"]
        : [ch.to.name, ch.to.addr, ch.to.place + " " + ch.to.pin, (stateNames[ch.toState] || "") + " (" + ch.toState + ")", ch.to.gstin ? "GSTIN " + ch.to.gstin : ""]),
      partyBlock("Document", ["No. " + d.number, "Date " + d.date, inv && inv.supplyDate ? "Date of supply " + inv.supplyDate : "", ch ? ch.purposeName : inv.kindName, ch && ch.event ? ch.event : ""]));
    w.appendChild(top);
    if (d.status === "cancelled") w.appendChild(el("p", "pstamp", "CANCELLED: " + d.cancelled.reason));
    if (d.status === "awaiting-irn") w.appendChild(el("p", "pstamp", "NOT A VALID INVOICE YET: it must be reported on the IRP and carry its IRN."));
    if (d.irn) w.appendChild(el("p", null, "IRN " + d.irn + " · Ack " + d.ackNo + " of " + d.ackDate));
    var tb = el("table"), hr = el("tr");
    var intra = doc.intra;
    ["#", "Goods", "HSN", "Qty", "Rate Rs", "Taxable Rs", "GST %"].concat(intra ? ["CGST Rs", "SGST Rs"] : ["IGST Rs"]).concat(["Total Rs"]).forEach(function (h, i) { hr.appendChild(cell("th", h, i >= 3 && h !== "Goods" ? "n" : "")); });
    add(tb, add(el("thead"), hr));
    var body = el("tbody");
    doc.calc.forEach(function (l, i) {
      var tr = el("tr");
      [String(i + 1), l.desc + " (" + l.treatment + ")", l.hsn, qty(l.qty) + " " + l.unit, rs(l.price).slice(3), rs(l.taxable).slice(3), pct(l.rate)]
        .concat(intra ? [rs(l.cgst).slice(3), rs(l.sgst).slice(3)] : [rs(l.igst).slice(3)]).concat([rs(l.total).slice(3)])
        .forEach(function (v, j) { tr.appendChild(cell("td", v, j >= 3 ? "n" : "")); });
      body.appendChild(tr);
    });
    var t = doc.totals, tr = el("tr");
    [["Total", 5], [rs(t.taxable).slice(3), 1], ["", 1]].concat(intra ? [[rs(t.cgst).slice(3), 1], [rs(t.sgst).slice(3), 1]] : [[rs(t.igst).slice(3), 1]]).concat([[rs(t.total).slice(3), 1]])
      .forEach(function (x, j) { var c = cell("td", x[0], j ? "n" : ""); c.colSpan = x[1]; tr.appendChild(c); });
    body.appendChild(tr); tb.appendChild(body); w.appendChild(tb);
    w.appendChild(el("p", "pbig", "Total " + rs(t.total)));
    if (inv && inv.endorsement) w.appendChild(el("p", "pstamp", inv.endorsement));
    if (inv && inv.lutRef) w.appendChild(el("p", null, "LUT / bond: " + inv.lutRef));
    if (ch) w.appendChild(el("p", null, "Goods sent without sale: no tax is charged on this challan. Tax shown is at the applicable rate, for the e-way bill value." + (ch.returnBy ? " Return limit under CGST Act section 143: " + ch.returnBy + "." : "")));
    doc.calc.forEach(function (l, i) { w.appendChild(el("p", "pnote", "Line " + (i + 1) + ": " + l.basis)); });
    w.appendChild(el("p", "psign", "For " + (inv ? inv.sellerName : ch.fromName) + " · Signature of supplier or authorised representative"));
    w.appendChild(el("p", "pnote", "Layout: this tool's own, built from the particulars " + (inv ? "CGST Rule " + (inv.docType === "Bill of supply" ? "49" : inv.docType === "Tax invoice" ? "46" : "46A") : "CGST Rule 55") + " asks for. Check it against the current rule before relying on it. Made with the Open MSME handicraft GST tool."));
    p.appendChild(w);
    window.print();
  }

  function printSheet(d, doc, b) {
    var p = byId("print"); clear(p);
    var inv = d.entry.invoice, ch = d.entry.challan, w = el("div", "pdoc");
    w.appendChild(el("h1", null, "E-way bill working sheet, Part A and B"));
    w.appendChild(el("p", "pstamp", "This is this tool's own working sheet, for copying into the e-way bill portal by hand. It is not the portal's form or its upload layout."));
    var rows = [
      ["Supply type", "Outward"],
      ["Sub-supply type", ch ? ch.purposeName : (inv.kind.indexOf("export") === 0 ? "Export (sub-supply type 3)" : "Supply (sub-supply type 1)")],
      ["Document type", ch ? "Delivery challan (CHL)" : inv.docType === "Bill of supply" ? "Bill of supply (BIL)" : "Tax invoice (INV)"],
      ["Document number and date", d.number + " · " + d.date],
      ["From", (inv ? inv.sellerName + " · GSTIN " + inv.sellerGstin : ch.fromName + " · GSTIN " + ch.fromGstin)],
      ["To", inv ? (inv.buyer.name + " · " + (inv.buyer.gstin || "URP") + " · " + inv.buyer.addr + " · State " + inv.placeState + " (PIN: from the address)") : (ch.to.name + " · " + (ch.to.gstin || "URP") + " · " + ch.to.place + " " + ch.to.pin + " · State " + ch.toState)],
      ["Total taxable value", rs(doc.totals.taxable)], ["CGST / SGST / IGST", rs(doc.totals.cgst) + " / " + rs(doc.totals.sgst) + " / " + rs(doc.totals.igst)], ["Total value", rs(doc.totals.total)],
      ["Mode and distance", b.mode + ", " + (b.distanceKm || "?") + " km" + (b.odc ? ", over-dimensional or ship leg" : "")], ["Vehicle", b.vehicle || "(none yet: Part A only, goods may not move)"],
      ["Rule 138 verdict", doc.ewb.text]
    ];
    var tb = el("table"), body = el("tbody");
    rows.forEach(function (r) { body.appendChild(add(el("tr"), cell("th", r[0]), cell("td", r[1]))); });
    tb.appendChild(body); w.appendChild(tb);
    var it = el("table"), ih = el("tr");
    ["HSN", "Goods", "Qty", "Taxable Rs", "Rate %"].forEach(function (h) { ih.appendChild(cell("th", h)); });
    add(it, add(el("thead"), ih));
    var ib = el("tbody");
    doc.calc.forEach(function (l) { ib.appendChild(add(el("tr"), cell("td", l.hsn), cell("td", l.desc), cell("td", qty(l.qty) + " " + l.unit), cell("td", rs(l.taxable).slice(3), "n"), cell("td", pct(l.rate), "n"))); });
    it.appendChild(ib); w.appendChild(it);
    p.appendChild(w);
    window.print();
  }

  /* ---------- HSN & rates ---------- */

  function rowCard(r, opts) {
    var d = el("div", "rrow"), top = el("div", "top");
    add(top, el("span", "rate", r.exempt ? "Exempt" : pct(r.rate) + "%"), el("span", "codes", "HSN " + r.hsn.join(", ")),
      r.own ? el("span", "chip", "your row") : (opts.confirmed ? el("span", "chip green", "checked " + opts.confirmed.on) : el("span", "chip amber", "not yet checked")));
    if (opts.broader) top.appendChild(el("span", "chip amber", "row is narrower than the HSN typed"));
    d.appendChild(top);
    d.appendChild(el("div", "goods", r.goods));
    d.appendChild(el("div", "src", "Condition: " + r.condition));
    var src = el("div", "src", "Notification " + r.notification + (r.serial ? ", S.No. " + r.serial : "") + " · from " + r.from + (r.to ? " to " + r.to : "") + " · ");
    if (/^https:\/\//.test(r.source)) { var a = el("a", null, "source"); a.href = r.source; a.rel = "noopener noreferrer"; src.appendChild(a); } else src.appendChild(document.createTextNode(r.source));
    d.appendChild(src);
    if (r.sourceNote) d.appendChild(el("div", "src", r.sourceNote));
    if (opts.confirmed) d.appendChild(el("div", "src", "You checked it: " + opts.confirmed.note));
    if (opts.uses && opts.uses.length) d.appendChild(el("div", "src", "Used by " + opts.uses.length + " issued document(s): " + opts.uses.join(", ")));
    return d;
  }

  function drawRates() {
    var host = byId("r-table"); clear(host);
    var groups = [["Handicraft rates, Notification 13/2025", function (r) { return r.id.indexOf("h13-") === 0; }],
      ["Exemptions, Notification 10/2025 (handicraft-related entries only)", function (r) { return r.id.indexOf("x10-") === 0; }],
      ["Your own rows", function (r) { return r.own; }]];
    groups.forEach(function (g) {
      var rows = S.rows.filter(g[1]);
      host.appendChild(el("h3", "sub", g[0] + " (" + rows.length + ")"));
      if (!rows.length) host.appendChild(el("p", "empty", "None yet."));
      rows.forEach(function (r) {
        var c = rowCard(r, { confirmed: r.confirmed, uses: r.uses });
        if (!r.own && !r.confirmed) {
          var f = el("form"), note = input("text", "", { placeholder: "Checked against the Gazette text, 29 Dec 2026", "aria-label": "What you checked row " + r.id + " against" });
          var b = el("button", null, "Mark checked"); b.type = "submit";
          add(f, note, b);
          f.addEventListener("submit", function (e) { e.preventDefault(); api("POST", "/api/rows/confirm", { id: r.id, note: note.value }).then(function () { flash("Row " + r.id + " marked as checked.", "ok"); load(); }).catch(fail); });
          c.appendChild(f);
        }
        if (r.own && !r.to) {
          var f2 = el("form"), last = input("date", "", { "aria-label": "Last date row " + r.id + " applies" });
          var b2 = el("button", null, "End this row on that date"); b2.type = "submit";
          add(f2, last, b2);
          f2.addEventListener("submit", function (e) {
            e.preventDefault();
            api("POST", "/api/rows/end", { id: r.id, last: last.value }).then(function (res) {
              flash(res.uses.length ? "Row ended. " + res.uses.length + " issued document(s) were worked out under it: " + res.uses.join(", ") + ". They keep the rate they were issued at. If it was wrong, issue a credit or debit note for them." : "Row ended. No issued document used it.", res.uses.length ? "bad" : "ok");
              load();
            }).catch(fail);
          });
          c.appendChild(f2);
        }
        host.appendChild(c);
      });
    });
  }

  function lookup() {
    var hsn = byId("r-hsn").value, out = byId("r-found"); clear(out);
    if (!hsn.trim()) return;
    api("GET", "/api/lookup?hsn=" + encodeURIComponent(hsn) + "&day=" + encodeURIComponent(byId("r-day").value)).then(function (r) {
      clear(out);
      if (!r.fit.length) {
        out.appendChild(el("p", "verdict unknown", r.dated.length ? "On " + r.day + " no row applies to HSN " + r.hsn + ": the rows for it start " + r.dated[0].from + ". Type the rate that applied then, with its source."
          : "HSN " + r.hsn + " is not in this tool's data. This is not a finding that it is exempt or taxable: type the rate on the invoice line and say where you read it."));
        return;
      }
      out.appendChild(el("p", "hint", r.fit.length + " row(s) fit HSN " + r.hsn + " on " + r.day + (r.fit.length > 1 ? ". They differ: choose the one whose goods and condition describe yours." : ".")));
      r.fit.forEach(function (c) { out.appendChild(rowCard(c.row, { confirmed: c.confirmed && !c.row.own ? (S.rows.filter(function (x) { return x.id === c.row.id; })[0] || {}).confirmed : null, broader: c.broader })); });
    }).catch(fail);
  }
  byId("r-hsn").addEventListener("change", lookup);
  byId("r-day").addEventListener("change", lookup);

  byId("row-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("POST", "/api/rows", {
      hsn: byId("o-hsn").value, goods: byId("o-goods").value, rate: byId("o-rate").value, exempt: byId("o-exempt").checked,
      condition: byId("o-cond").value, notification: byId("o-notif").value, serial: byId("o-serial").value,
      from: byId("o-from").value, to: byId("o-to").value, source: byId("o-source").value
    }).then(function (r) { flash("Added your row " + r.id + ".", "ok"); byId("row-form").reset(); load(); }).catch(fail);
  });

  /* ---------- settings ---------- */

  var profileDrawn = false;
  function drawSettings() {
    if (!profileDrawn) { // do not overwrite what is being typed
      byId("p-name").value = S.profile.name; byId("p-gstin").value = S.profile.gstin; byId("p-addr").value = S.profile.addr;
      byId("p-max").value = S.profile.maxAato; byId("p-prev").value = S.profile.prevAato;
      profileDrawn = true;
    }
    var pc = byId("params-confirm"); clear(pc);
    if (S.paramsConfirmed) {
      pc.appendChild(el("p", "verdict not-needed", "Confirmed by you on " + S.paramsConfirmed.on + ": " + S.paramsConfirmed.note));
    } else {
      var f = el("form"), note = input("text", "", { placeholder: "Checked against CBIC rules and notifications, 29 Dec 2026" });
      var b = el("button", "btn primary small", "I have checked these figures"); b.type = "submit";
      add(f, el("p", "verdict unknown", "Not confirmed. Every document stays a draft until you check these figures and confirm them."), field("What you checked them against", note), b);
      f.addEventListener("submit", function (e) { e.preventDefault(); api("POST", "/api/params/confirm", { note: note.value }).then(function () { flash("Figures confirmed.", "ok"); load(); }).catch(fail); });
      pc.appendChild(f);
    }
    var list = byId("params-list"); clear(list);
    S.sources.forEach(function (s) {
      var row = el("div", "prm"), lab = el("label", null, s.label), i = input("text", S.paramsText[s.key], { inputmode: "decimal" });
      i.id = "prm-" + s.key; i.dataset.key = s.key; lab.htmlFor = i.id;
      var src = el("span", "src" + (s.unverified ? " unv" : ""), (s.own ? "This tool's own default, not a rule." : s.rule + (s.from ? ", from " + s.from : "")) + (s.unverified ? " Unverified: check current rules." : "") + " Default " + (S.defaults[s.key] !== undefined ? defaultText(s.key) : "") + ". ");
      if (s.url) { var a = el("a", null, "source"); a.href = s.url; a.rel = "noopener noreferrer"; src.appendChild(a); }
      lab.appendChild(src);
      add(row, lab, add(el("div", "inp"), i));
      list.appendChild(row);
    });
    var ll = byId("limits-list"); clear(ll);
    if (!S.stateLimits.length) ll.appendChild(el("p", "empty", "No State limits entered: the Rule 138(1) figure is used everywhere, and each verdict inside a State says so."));
    S.stateLimits.forEach(function (l, idx) {
      var r = el("div", "rrow"), b = el("button", "linkbtn", "Remove " + stateNames[l.state]); b.type = "button";
      b.addEventListener("click", function () { var next = S.stateLimits.slice(); next.splice(idx, 1); saveLimits(next); });
      add(r, el("div", "goods", stateNames[l.state] + ": above Rs " + l.limit), el("div", "src", l.source), b);
      ll.appendChild(r);
    });
  }
  function defaultText(key) {
    var v = S.defaults[key];
    return ["eInvoiceAbove", "lateReportFrom", "hsnSplitAbove", "b2cDetailsFrom", "ewbAbove"].indexOf(key) >= 0 ? rs(v) : String(v);
  }
  function saveLimits(list) { return api("PUT", "/api/state-limits", list).then(function () { flash("State limits saved.", "ok"); load(); }).catch(fail); }

  byId("prof-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "/api/profile", { name: byId("p-name").value, gstin: byId("p-gstin").value, addr: byId("p-addr").value, maxAato: byId("p-max").value, prevAato: byId("p-prev").value })
      .then(function (p) { byId("p-max").value = p.maxAato; byId("p-prev").value = p.prevAato; byId("p-gstin").value = p.gstin; flash("Saved.", "ok"); load(); }).catch(fail);
  });
  byId("params-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = {};
    Array.prototype.forEach.call(document.querySelectorAll("#params-list input"), function (i) { body[i.dataset.key] = i.value; });
    api("PUT", "/api/params", body).then(function () { flash("Figures saved. If any changed, confirm them again.", "ok"); load(); }).catch(fail);
  });
  byId("limit-form").addEventListener("submit", function (e) {
    e.preventDefault();
    saveLimits(S.stateLimits.concat([{ state: +byId("l-state").value, limit: byId("l-limit").value, source: byId("l-source").value }]));
  });

  /* ---------- start ---------- */

  load().then(function (s) {
    if (!s) return;
    var kind = byId("i-kind"); s.kinds.forEach(function (k) { var o = el("option", null, k.name); o.value = k.code; kind.appendChild(o); });
    var pur = byId("c-purpose"), b0 = el("option", null, "— choose —"); b0.value = ""; pur.appendChild(b0);
    s.purposes.forEach(function (k) { var o = el("option", null, k.name); o.value = k.code; pur.appendChild(o); });
    stateOptions(byId("i-bstate"), "— from the GSTIN, or choose —");
    stateOptions(byId("i-pos"), "— the buyer's State —");
    stateOptions(byId("c-tstate"), "— choose —");
    stateOptions(byId("l-state"), "— choose —");
    byId("r-day").value = todayIST();
  });
})();
