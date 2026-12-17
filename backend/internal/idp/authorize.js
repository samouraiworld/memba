// Signing page of memba's Adena OIDC micro-IdP (internal/idp). One Adena
// sign-data signature of the server's payload; no third-party code.
(function () {
  "use strict";

  var status = document.getElementById("status");
  var signin = document.getElementById("signin");
  var cancelButton = document.getElementById("cancel");
  function say(text) { status.textContent = text; }

  // Never act inside a frame: a framing page could overlay this one.
  if (window.top !== window) {
    signin.hidden = true;
    say("This page cannot run inside another page.");
    return;
  }

  var PURPOSE = "samourai-oidc-login";
  var UPDATE = "This sign-in needs Adena 1.24.0 or later. Update Adena, then try again.";
  var query = document.getElementById("idp").dataset.query || "";
  var request = null; // {id, address, chainId} once start has answered
  var finished = false;
  var timer = 0;
  var listening = false;

  function post(path, body) {
    return fetch(path, {
      method: "POST",
      credentials: "same-origin",
      cache: "no-store",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body)
    }).then(function (response) {
      return response.json().catch(function () { return null; }).then(function (data) {
        if (!response.ok || !data || typeof data !== "object") {
          throw new Error((data && data.error) || "server_error");
        }
        return data;
      });
    });
  }

  function leave(url) {
    finished = true;
    window.location.replace(url);
  }

  // abort ends the attempt: before start there is nothing to cancel, after it
  // the server marks it aborted and Keycloak gets access_denied.
  function abort(message) {
    if (finished) { return; }
    say(message);
    clearTimeout(timer);
    var current = request;
    request = null;
    cancelButton.hidden = true;
    if (!current) {
      signin.disabled = false;
      return;
    }
    finished = true;
    post("/v1/authorize/cancel", { request_id: current.id })
      .then(function (data) { leave(data.redirect_uri); })
      .catch(function () { say(message + " You can close this page."); });
  }

  function listen(adena) {
    if (listening || typeof adena.On !== "function") { return; }
    listening = true;
    adena.On("changedAccount", function () { if (request) { abort("The Adena account changed. Sign-in cancelled."); } });
    adena.On("changedNetwork", function () { if (request) { abort("The Adena network changed. Sign-in cancelled."); } });
  }

  function failure(error) {
    var code = error && error.message;
    if (code === "invalid_proof") { return abort("The signature could not be verified. " + UPDATE); }
    if (code === "unsupported_chain") { return abort("Switch Adena to the network this site uses, then try again."); }
    if (code === "expired_request") { return abort("The sign-in request timed out."); }
    if (code === "rate_limited") { return abort("Too many attempts. Wait a minute, then try again."); }
    return abort("The sign-in failed.");
  }

  function run() {
    var adena = window.adena;
    signin.disabled = true;
    if (!adena || typeof adena.SignArbitrary !== "function" || typeof adena.GetAccount !== "function") {
      signin.disabled = false;
      say("Adena was not found. " + UPDATE);
      return;
    }
    say("Connecting to Adena...");
    Promise.resolve(adena.AddEstablish("Samourai Wallet Login")).then(function (established) {
      if (!established || (established.status !== "success" && established.type !== "ALREADY_CONNECTED")) {
        throw new Error("not_connected");
      }
      return adena.GetAccount();
    }).then(function (account) {
      var data = account && account.status === "success" ? account.data : null;
      if (!data || typeof data.address !== "string" || typeof data.chainId !== "string") {
        throw new Error("no_account");
      }
      listen(adena);
      return post("/v1/authorize/start", { query: query, address: data.address, chain_id: data.chainId })
        .then(function (started) {
          request = { id: started.request_id, address: data.address, chainId: data.chainId };
          cancelButton.hidden = false;
          timer = setTimeout(function () { abort("The sign-in request timed out."); }, started.expires_in * 1000);
          say("Check the message in Adena, then approve it.");
          return adena.SignArbitrary({ signer: data.address, data: started.payload, purpose: PURPOSE })
            .then(function (signed) { return { started: started, signed: signed }; });
        });
    }).then(function (step) {
      if (!request || request.id !== step.started.request_id) { return; } // cancelled meanwhile
      var signed = step.signed;
      if (!signed || signed.status !== "success" || !signed.data) {
        var type = signed && signed.type ? String(signed.type) : "";
        return abort(type === "INVALID_FORMAT" ? UPDATE : "The signature was refused. Sign-in cancelled.");
      }
      say("Checking the signature...");
      return post("/v1/authorize/complete", { request_id: request.id, proof: signed.data }).then(function (done) {
        clearTimeout(timer);
        leave(done.redirect_uri);
      });
    }).catch(function (error) {
      var code = error && error.message;
      if (!request && (code === "not_connected" || code === "no_account")) {
        signin.disabled = false;
        say(code === "no_account" ? "Unlock Adena and choose an account, then try again." : "Adena did not connect. Try again.");
        return;
      }
      failure(error);
    });
  }

  signin.addEventListener("click", run);
  cancelButton.addEventListener("click", function () { abort("Sign-in cancelled."); });
}());
