package muse

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"muse-multi-web/internal/db"
)

var (
	museTargetURL, _ = url.Parse(MuseBaseURL)
	frameAncestorsRe = regexp.MustCompile(`(?i)frame-ancestors[^;]*(;|$)`)
)

// ProxyHandler provides an isolated reverse proxy mounted at /proxy/{accountId}/...
// Each account uses its own encrypted SQLite cookie jar; upstream cookies never reach the user's browser.
type ProxyHandler struct {
	store  *db.Store
	syncer *Syncer
}

// NewProxyHandler constructs an account-isolated Muse reverse proxy handler.
func NewProxyHandler(store *db.Store, syncer *Syncer) *ProxyHandler {
	return &ProxyHandler{
		store:  store,
		syncer: syncer,
	}
}

// ServeHTTP handles /proxy/{accountId}/{subpath...} requests for authenticated users.
func (p *ProxyHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/proxy/")
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		http.Error(w, "Account ID missing", http.StatusBadRequest)
		return
	}
	accountID := strings.TrimSpace(parts[0])
	subPath := "/"
	if len(parts) == 2 && parts[1] != "" {
		// Prevent open-redirect or path-authority trickery like /proxy/id//evil.com
		cleaned := strings.TrimLeft(parts[1], "/")
		subPath = "/" + cleaned
	}

	ctx := r.Context()
	rec, err := p.store.GetAccount(ctx, accountID)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if rec == nil {
		http.Error(w, "Account not found", http.StatusNotFound)
		return
	}

	cookies, err := p.syncer.LoadAccountCookies(rec)
	if err != nil {
		http.Error(w, "Failed to load account session", http.StatusInternalServerError)
		return
	}

	proxyPrefix := "/proxy/" + accountID
	proxy := &httputil.ReverseProxy{
		FlushInterval: -1, // Enable SSE / streaming responses immediately
		Director: func(req *http.Request) {
			req.URL.Scheme = museTargetURL.Scheme
			req.URL.Host = museTargetURL.Host
			req.URL.Path = subPath
			req.URL.RawPath = ""
			req.URL.RawQuery = r.URL.RawQuery
			req.Host = museTargetURL.Host

			// Strip caller's app session cookie so it never leaks upstream to muse.ai.
			req.Header.Del("Cookie")
			if cookieHeader := BuildCookieHeader(cookies); cookieHeader != "" {
				req.Header.Set("Cookie", cookieHeader)
			}
			req.Header.Set("Origin", MuseBaseURL)
			req.Header.Set("Referer", MuseBaseURL+subPath)
			if req.Header.Get("User-Agent") == "" {
				req.Header.Set("User-Agent", defaultBrowserUA)
			}
			// Request uncompressed body for HTML so link/base rewriting works cleanly if needed.
			if strings.Contains(req.Header.Get("Accept"), "text/html") {
				req.Header.Set("Accept-Encoding", "identity")
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			// Capture upstream Set-Cookie updates into this account's encrypted SQLite jar,
			// then remove Set-Cookie before returning to browser to preserve isolation.
			if upstreamCookies := resp.Cookies(); len(upstreamCookies) > 0 {
				merged := MergeSetCookies(cookies, upstreamCookies)
				if saveErr := p.syncer.SaveAccountCookies(rec, merged); saveErr == nil {
					rec.UpdatedAt = time.Now().UnixMilli()
					_ = p.store.UpsertAccount(context.Background(), rec)
				}
			}
			resp.Header.Del("Set-Cookie")

			// Allow rendering inside same-origin workspace iframe only.
			resp.Header.Del("X-Frame-Options")
			if csp := resp.Header.Get("Content-Security-Policy"); csp != "" {
				rewritten := frameAncestorsRe.ReplaceAllString(csp, "frame-ancestors 'self';")
				resp.Header.Set("Content-Security-Policy", rewritten)
			}

			// Rewrite Location redirects to stay within /proxy/{accountId}/.
			if loc := resp.Header.Get("Location"); loc != "" {
				resp.Header.Set("Location", rewriteRedirectLocation(loc, proxyPrefix))
			}

			// Detect Cloudflare/anti-bot challenge and return a helpful Obsidian diagnostic view.
			if resp.StatusCode == http.StatusForbidden && strings.TrimSpace(resp.Header.Get("cf-mitigated")) != "" {
				return writeDiagnosticResponse(resp, accountID, rec.Label, "Proteksi Cloudflare aktif pada jalur proxy server.", resp.StatusCode)
			}

			ct := strings.ToLower(resp.Header.Get("Content-Type"))
			if strings.Contains(ct, "text/html") && resp.Body != nil {
				bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
				_ = resp.Body.Close()
				if readErr != nil {
					return readErr
				}
				bodyStr := string(bodyBytes)
				if resp.StatusCode == http.StatusForbidden && strings.Contains(bodyStr, "Just a moment") {
					resp.Body = io.NopCloser(strings.NewReader(diagnosticHTML(accountID, rec.Label, "Halaman tantangan Cloudflare terdeteksi pada proxy server.", resp.StatusCode)))
					resp.Header.Set("Content-Length", strconv.Itoa(len(diagnosticHTML(accountID, rec.Label, "Halaman tantangan Cloudflare terdeteksi pada proxy server.", resp.StatusCode))))
					return nil
				}
				rewrittenHTML := rewriteHTMLBaseAndPaths(bodyStr, proxyPrefix)
				outBytes := []byte(rewrittenHTML)
				resp.Body = io.NopCloser(bytes.NewReader(outBytes))
				resp.ContentLength = int64(len(outBytes))
				resp.Header.Set("Content-Length", strconv.Itoa(len(outBytes)))
				resp.Header.Del("Content-Encoding")
			}
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, proxyErr error) {
			rw.Header().Set("Content-Type", "text/html; charset=utf-8")
			rw.WriteHeader(http.StatusBadGateway)
			_, _ = rw.Write([]byte(diagnosticHTML(accountID, rec.Label, "Proxy gagal menghubungi muse.ai ("+proxyErr.Error()+").", http.StatusBadGateway)))
		},
	}

	proxy.ServeHTTP(w, r)
}

func rewriteRedirectLocation(loc, proxyPrefix string) string {
	trimmed := strings.TrimSpace(loc)
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		return proxyPrefix + trimmed
	}
	u, err := url.Parse(trimmed)
	if err == nil && IsAllowedMuseURL(u) {
		return proxyPrefix + u.RequestURI()
	}
	return MuseBaseURL
}

func rewriteHTMLBaseAndPaths(htmlText, proxyPrefix string) string {
	// Rewrite root-relative Next.js asset & API references so scripts and fetch calls stay inside the account proxy.
	replacer := strings.NewReplacer(
		`href="/_next/`, `href="`+proxyPrefix+`/_next/`,
		`src="/_next/`, `src="`+proxyPrefix+`/_next/`,
		`"/api/`, `"`+proxyPrefix+`/api/`,
	)
	out := replacer.Replace(htmlText)
	baseTag := `<base href="` + proxyPrefix + `/">`
	if strings.Contains(out, "<head>") {
		out = strings.Replace(out, "<head>", "<head>"+baseTag, 1)
	}
	return out
}

func writeDiagnosticResponse(resp *http.Response, accountID, label, reason string, code int) error {
	_ = resp.Body.Close()
	body := diagnosticHTML(accountID, label, reason, code)
	resp.StatusCode = http.StatusOK
	resp.Header.Set("Content-Type", "text/html; charset=utf-8")
	resp.Header.Del("Content-Encoding")
	resp.Body = io.NopCloser(strings.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
	return nil
}

func diagnosticHTML(accountID, label, reason string, code int) string {
	safeLabel := html.EscapeString(label)
	safeReason := html.EscapeString(reason)
	safeID := html.EscapeString(accountID)
	return fmt.Sprintf(`<!doctype html>
<html lang="id">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>Workspace Diagnostik — %s</title>
  <style>
    body { margin:0; font-family: system-ui, -apple-system, sans-serif; background:#060A07; color:#F7F7F5; display:flex; align-items:center; justify-content:center; min-height:100vh; padding:24px; }
    .card { max-width:520px; width:100%%; background:#141816; border:1px solid #27312B; border-radius:20px; padding:28px; box-shadow:0 8px 16px -2px rgba(0,0,0,0.45); }
    .pill { display:inline-block; font-size:12px; font-weight:700; padding:4px 12px; border-radius:9999px; background:#2A161A; color:#F4768B; border:1px solid #592631; margin-bottom:12px; }
    h1 { font-size:20px; margin:0 0 8px; }
    p { font-size:14px; line-height:1.55; color:#B7C0B9; margin:0 0 18px; }
    .actions { display:flex; flex-wrap:wrap; gap:10px; }
    a.btn { display:inline-flex; align-items:center; justify-content:center; padding:10px 16px; border-radius:12px; font-weight:700; font-size:14px; text-decoration:none; }
    .primary { background:#7BF1A8; color:#06110A; }
    .secondary { background:#1D2420; color:#F7F7F5; border:1px solid #2F3A34; }
  </style>
</head>
<body>
  <div class="card">
    <div class="pill">Proxy Fallback (HTTP %d) · %s</div>
    <h1>Sesi Proxy %s Membutuhkan Verifikasi</h1>
    <p>%s Untuk tetap memakai kuota akun ini dengan lancar, gunakan tombol <strong>Buka Direct muse.ai</strong> di bar atas atau perbarui cookie dari browser kamu.</p>
    <div class="actions">
      <a class="btn primary" href="https://muse.ai" target="_blank" rel="noopener noreferrer">Buka Direct muse.ai</a>
      <a class="btn secondary" href="/proxy/%s/">Coba Muat Ulang Proxy</a>
    </div>
  </div>
</body>
</html>`, safeLabel, code, safeID, safeLabel, safeReason, safeID)
}
