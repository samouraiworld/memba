package idp

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"html/template"
	"log/slog"
	"net/http"
)

// authorizeJS is the signing page's only script: same origin (CSP
// script-src 'self'), pinned by its hash in the page (integrity), no
// third-party code and no import of the Notes module.
//
//go:embed authorize.js
var authorizeJS []byte

// pageData fills the signing page.
type pageData struct {
	// Query is the /authorize query, posted back to start.
	Query string
	// Origin is the issuer origin, which Adena shows and signs.
	Origin string
	// MembaSession: the signature also opens a memba session.
	MembaSession bool
	// Integrity is the script's sha256 integrity value.
	Integrity string
}

type pageAssets struct {
	script    []byte
	integrity string
	signing   *template.Template
	failure   []byte
}

var signingTemplate = template.Must(template.New("authorize").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Sign in with Adena</title>
</head>
<body>
<main id="idp" data-query="{{.Query}}">
<h1>Sign in with Adena</h1>
<p>You are signing in through <strong>{{.Origin}}</strong>. Adena shows this origin and the message before you sign; check both.</p>
{{if .MembaSession}}<p>One signature signs you in to your Samourai account and to Memba.</p>{{else}}<p>One signature signs you in to your Samourai account.</p>{{end}}
<p>This needs Adena 1.24.0 or later.</p>
<p id="status" role="status" aria-live="polite"></p>
<p><button id="signin" type="button">Sign in with Adena</button> <button id="cancel" type="button" hidden>Cancel</button></p>
</main>
<script src="/static/authorize.js" integrity="{{.Integrity}}"></script>
</body>
</html>
`))

func newPageAssets() pageAssets {
	sum := sha256.Sum256(authorizeJS)
	return pageAssets{
		script:    authorizeJS,
		integrity: "sha256-" + base64.StdEncoding.EncodeToString(sum[:]),
		signing:   signingTemplate,
		failure: []byte(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Sign-in request refused</title></head>
<body><main><h1>Sign-in request refused</h1><p>This sign-in request is not valid. Go back to the site you came from and start again.</p></main></body></html>
`),
	}
}

func (p pageAssets) signingPage(w http.ResponseWriter, d pageData) {
	d.Integrity = p.integrity
	var buf bytes.Buffer
	if err := p.signing.Execute(&buf, d); err != nil {
		slog.Error("idp: render page", "error", err)
		p.errorPage(w, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(buf.Bytes())
}

func (p pageAssets) errorPage(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(p.failure)
}
