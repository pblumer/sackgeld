// Sackgeld client script. Progressive enhancement only: every financial form also
// works without JavaScript. Passkeys (WebAuthn) and push need JavaScript.
(function () {
  "use strict";
  document.documentElement.classList.add("js");

  var csrfMeta = document.querySelector('meta[name="csrf-token"]');
  var csrf = csrfMeta ? csrfMeta.content : "";

  // --- helpers ---------------------------------------------------------------
  function b64urlToBuf(s) {
    s = s.replace(/-/g, "+").replace(/_/g, "/");
    while (s.length % 4) s += "=";
    var bin = atob(s), buf = new Uint8Array(bin.length);
    for (var i = 0; i < bin.length; i++) buf[i] = bin.charCodeAt(i);
    return buf.buffer;
  }
  function bufToB64url(buf) {
    var bytes = new Uint8Array(buf), s = "";
    for (var i = 0; i < bytes.length; i++) s += String.fromCharCode(bytes[i]);
    return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  }
  function postJSON(url, body) {
    var headers = { "Content-Type": "application/json", "Accept": "application/json" };
    if (csrf) headers["X-CSRF-Token"] = csrf;
    return fetch(url, { method: "POST", credentials: "same-origin", headers: headers, body: JSON.stringify(body || {}) })
      .then(function (r) {
        return r.json().catch(function () { return {}; }).then(function (j) {
          if (!r.ok) { var e = new Error((j.error && j.error.message) || r.statusText); e.code = j.error && j.error.code; throw e; }
          return j;
        });
      });
  }
  function showError(scope, msg) {
    var el = (scope && scope.querySelector("[data-webauthn-error]")) || document.querySelector("[data-webauthn-error]");
    if (el) { el.textContent = msg; el.hidden = false; el.focus && el.setAttribute("tabindex", "-1"); }
  }
  function webauthnMessage(err) {
    var body = document.body.dataset;
    if (err && (err.name === "NotAllowedError" || err.name === "AbortError")) return body.msgCancelled || err.message;
    if (err && err.name === "TypeError") return body.msgNetwork || err.message;
    return (err && err.message) || "Error";
  }
  function supportsWebAuthn() { return !!(window.PublicKeyCredential && navigator.credentials); }

  function creationOptions(o) {
    var pk = o.publicKey;
    pk.challenge = b64urlToBuf(pk.challenge);
    pk.user.id = b64urlToBuf(pk.user.id);
    (pk.excludeCredentials || []).forEach(function (c) { c.id = b64urlToBuf(c.id); });
    return o;
  }
  function requestOptions(o) {
    var pk = o.publicKey;
    pk.challenge = b64urlToBuf(pk.challenge);
    (pk.allowCredentials || []).forEach(function (c) { c.id = b64urlToBuf(c.id); });
    return o;
  }
  function attestationJSON(cred) {
    return {
      id: cred.id, rawId: bufToB64url(cred.rawId), type: cred.type,
      response: {
        clientDataJSON: bufToB64url(cred.response.clientDataJSON),
        attestationObject: bufToB64url(cred.response.attestationObject),
        transports: cred.response.getTransports ? cred.response.getTransports() : []
      },
      clientExtensionResults: cred.getClientExtensionResults ? cred.getClientExtensionResults() : {}
    };
  }
  function assertionJSON(cred) {
    return {
      id: cred.id, rawId: bufToB64url(cred.rawId), type: cred.type,
      response: {
        clientDataJSON: bufToB64url(cred.response.clientDataJSON),
        authenticatorData: bufToB64url(cred.response.authenticatorData),
        signature: bufToB64url(cred.response.signature),
        userHandle: cred.response.userHandle ? bufToB64url(cred.response.userHandle) : null
      },
      clientExtensionResults: cred.getClientExtensionResults ? cred.getClientExtensionResults() : {}
    };
  }

  function showCodes(codes, next) {
    var box = document.getElementById("recovery-codes");
    if (!box || !codes || !codes.length) { window.location.assign(next || "/"); return; }
    var list = box.querySelector("[data-codes]");
    list.textContent = "";
    codes.forEach(function (c) { var li = document.createElement("li"); var code = document.createElement("code"); code.textContent = c; li.appendChild(code); list.appendChild(li); });
    box.querySelector("[data-continue]").setAttribute("href", next || "/");
    document.querySelectorAll("main > section.card").forEach(function (s) { if (s !== box) s.hidden = true; });
    box.hidden = false;
    box.focus();
  }

  function register(form, purpose, extra, btn) {
    if (!supportsWebAuthn()) { showError(form, document.body.dataset.msgUnsupported || "Passkeys are not supported."); return; }
    if (btn) btn.setAttribute("aria-busy", "true");
    var body = { purpose: purpose };
    Object.keys(extra || {}).forEach(function (k) { body[k] = extra[k]; });
    postJSON("/api/v1/auth/register/begin", body)
      .then(function (opts) { return navigator.credentials.create(creationOptions(opts)); })
      .then(function (cred) { return postJSON("/api/v1/auth/register/finish?purpose=" + encodeURIComponent(purpose), attestationJSON(cred)); })
      .then(function (res) {
        if (res.recovery_codes && res.recovery_codes.length) showCodes(res.recovery_codes, res.redirect);
        else window.location.assign(res.redirect || "/");
      })
      .catch(function (err) { showError(form, webauthnMessage(err)); })
      .finally(function () { if (btn) btn.removeAttribute("aria-busy"); });
  }

  document.querySelectorAll("form[data-webauthn-register]").forEach(function (form) {
    form.addEventListener("submit", function (ev) {
      ev.preventDefault();
      if (!form.reportValidity()) return;
      var fd = new FormData(form), extra = { invitation: form.dataset.invitation || "" };
      fd.forEach(function (v, k) { extra[k] = String(v); });
      register(form, form.dataset.purpose, extra, form.querySelector("button"));
    });
  });

  document.querySelectorAll("[data-webauthn-add]").forEach(function (btn) {
    btn.addEventListener("click", function () { register(btn.parentElement, "add", { device_name: navigator.platform || "" }, btn); });
  });

  document.querySelectorAll("[data-webauthn-login]").forEach(function (btn) {
    if (!supportsWebAuthn()) { var u = document.querySelector("[data-webauthn-unsupported]"); if (u) u.hidden = false; btn.disabled = true; return; }
    btn.addEventListener("click", function () {
      btn.setAttribute("aria-busy", "true");
      postJSON("/api/v1/auth/login/begin", {})
        .then(function (opts) { return navigator.credentials.get(requestOptions(opts)); })
        .then(function (cred) { return postJSON("/api/v1/auth/login/finish", assertionJSON(cred)); })
        .then(function (res) { window.location.assign(res.redirect || "/"); })
        .catch(function (err) { showError(btn.parentElement, webauthnMessage(err)); })
        .finally(function () { btn.removeAttribute("aria-busy"); });
    });
  });

  // --- forms ----------------------------------------------------------------
  // Confirmation dialogs.
  document.addEventListener("click", function (ev) {
    var el = ev.target.closest("[data-confirm]");
    if (el && !window.confirm(el.getAttribute("data-confirm"))) { ev.preventDefault(); ev.stopImmediatePropagation(); }
  }, true);
  // Prevent accidental double submission. The server is idempotent regardless.
  document.addEventListener("submit", function (ev) {
    var form = ev.target;
    if (ev.defaultPrevented) return;
    var btn = form.querySelector("button[data-once]");
    if (btn) {
      if (btn.getAttribute("aria-busy") === "true") { ev.preventDefault(); return; }
      setTimeout(function () { btn.setAttribute("aria-busy", "true"); }, 0);
      setTimeout(function () { btn.removeAttribute("aria-busy"); }, 8000);
    }
  });
  document.querySelectorAll("select[data-autosubmit]").forEach(function (s) {
    s.addEventListener("change", function () { s.form.submit(); });
  });
  // Show fields only relevant for a selected option (allowance schedule).
  function applyShowWhen() {
    document.querySelectorAll("[data-show-when]").forEach(function (el) {
      var spec = el.getAttribute("data-show-when").split("="), name = spec[0], values = spec[1].split(",");
      var checked = document.querySelector('input[name="' + name + '"]:checked');
      el.hidden = !!checked && values.indexOf(checked.value) < 0;
    });
  }
  document.addEventListener("change", applyShowWhen);
  applyShowWhen();

  // Copy helpers.
  function copy(text, btn) {
    if (!navigator.clipboard) return;
    navigator.clipboard.writeText(text).then(function () {
      var old = btn.textContent; btn.textContent = document.body.dataset.msgCopied || "✓";
      setTimeout(function () { btn.textContent = old; }, 1500);
    });
  }
  document.querySelectorAll("[data-copy]").forEach(function (btn) {
    btn.addEventListener("click", function () { var t = document.querySelector(btn.getAttribute("data-copy")); if (t) copy(t.value, btn); });
  });
  document.querySelectorAll("[data-copy-codes]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var codes = Array.prototype.map.call(btn.closest("section").querySelectorAll(".codes code"), function (c) { return c.textContent; });
      copy(codes.join("\n"), btn);
    });
  });

  // HTMX: send the CSRF token on every request.
  document.body.addEventListener("htmx:configRequest", function (ev) { if (csrf) ev.detail.headers["X-CSRF-Token"] = csrf; });

  // --- offline indicator --------------------------------------------------------
  var banner = document.getElementById("offline-banner");
  function updateOnline() {
    if (!banner) return;
    banner.hidden = navigator.onLine;
    document.querySelectorAll("form[method='post'] button").forEach(function (b) { if (!navigator.onLine) b.setAttribute("disabled", ""); else b.removeAttribute("disabled"); });
  }
  window.addEventListener("online", updateOnline);
  window.addEventListener("offline", updateOnline);
  updateOnline();

  // --- PWA ------------------------------------------------------------------------
  if ("serviceWorker" in navigator) {
    navigator.serviceWorker.register("/sw.js", { scope: "/" }).catch(function () {});
  }
  var deferredPrompt = null;
  window.addEventListener("beforeinstallprompt", function (ev) {
    ev.preventDefault(); deferredPrompt = ev;
    document.querySelectorAll("[data-install]").forEach(function (b) { b.hidden = false; });
  });
  document.querySelectorAll("[data-install]").forEach(function (b) {
    b.addEventListener("click", function () { if (deferredPrompt) { deferredPrompt.prompt(); deferredPrompt = null; b.hidden = true; } });
  });

  // --- push ----------------------------------------------------------------------
  var pushStatus = document.querySelector("[data-push-status]");
  if (pushStatus) {
    var en = document.querySelector("[data-push-enable]"), dis = document.querySelector("[data-push-disable]");
    var supported = "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;
    if (!supported) { document.querySelector("[data-push-unsupported]").hidden = false; }
    else {
      navigator.serviceWorker.ready.then(function (reg) {
        return reg.pushManager.getSubscription().then(function (sub) { en.hidden = !!sub; dis.hidden = !sub; });
      });
      en.addEventListener("click", function () {
        en.setAttribute("aria-busy", "true");
        Notification.requestPermission().then(function (perm) {
          if (perm !== "granted") throw new Error("denied");
          return fetch("/api/v1/push/key", { credentials: "same-origin" }).then(function (r) { return r.json(); });
        }).then(function (k) {
          return navigator.serviceWorker.ready.then(function (reg) {
            return reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: b64urlToBuf(k.public_key) });
          });
        }).then(function (sub) {
          var j = sub.toJSON();
          return postJSON("/api/v1/push/subscriptions", { endpoint: j.endpoint, keys: j.keys, expirationTime: j.expirationTime || null });
        }).then(function () { window.location.reload(); })
          .catch(function () { en.removeAttribute("aria-busy"); });
      });
      dis.addEventListener("click", function () {
        navigator.serviceWorker.ready.then(function (reg) { return reg.pushManager.getSubscription(); })
          .then(function (sub) {
            if (!sub) return;
            var ep = sub.endpoint;
            return sub.unsubscribe().then(function () {
              return fetch("/api/v1/push/subscriptions", { method: "DELETE", credentials: "same-origin",
                headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify({ endpoint: ep }) });
            });
          }).then(function () { window.location.reload(); });
      });
    }
  }
})();
