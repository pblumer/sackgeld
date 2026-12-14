package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pblumer/sackgeld/internal/app"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/cash"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/platform/config"
	"github.com/pblumer/sackgeld/internal/platform/httpx"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	"github.com/pblumer/sackgeld/internal/requests"
	"github.com/pblumer/sackgeld/internal/savings"
	"github.com/pblumer/sackgeld/internal/spending"
	"github.com/pblumer/sackgeld/internal/testkit"
	"github.com/pblumer/sackgeld/internal/web"
)

// webEnv is a running HTTP server backed by a real test database.
type webEnv struct {
	*testkit.Env
	t   *testing.T
	ts  *httptest.Server
	svc web.Services
	cfg config.Config
}

func newWebEnv(t *testing.T) *webEnv {
	t.Helper()
	env := testkit.New(t)
	ts := httptest.NewUnstartedServer(nil)
	ts.Start()
	t.Cleanup(ts.Close)
	// Passkeys need a domain as relying party ID: the app is configured for
	// localhost while the test client connects to the listener's IP address.
	base, _ := url.Parse(strings.Replace(ts.URL, "127.0.0.1", "localhost", 1))
	cfg := config.Config{Env: "development", BaseURL: base, DataDir: t.TempDir(), MaxUploadBytes: 2 << 20,
		AttachmentQuota: 50 << 20, SchedulerInterval: time.Second}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := app.Services(cfg, env.Pool, env.Clock, log, nil)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := web.New(cfg, log, svc)
	if err != nil {
		t.Fatal(err)
	}
	ts.Config.Handler = srv.Handler()
	return &webEnv{Env: env, t: t, ts: ts, svc: svc, cfg: cfg}
}

// client is a browser-like HTTP client with cookies, a fixed Origin and a CSRF token.
type client struct {
	w    *webEnv
	c    *http.Client
	csrf string
}

func (w *webEnv) anon() *client {
	jar, _ := cookiejar.New(nil)
	return &client{w: w, c: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

var csrfRe = regexp.MustCompile(`<meta name="csrf-token" content="([^"]+)">`)

func (c *client) do(method, path string, body io.Reader, contentType string, hdr map[string]string) (*http.Response, string) {
	c.w.t.Helper()
	req, err := http.NewRequest(method, c.w.ts.URL+path, body)
	if err != nil {
		c.w.t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method != http.MethodGet {
		req.Header.Set("Origin", c.w.cfg.Origin())
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.c.Do(req)
	if err != nil {
		c.w.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if m := csrfRe.FindSubmatch(b); m != nil {
		c.csrf = string(m[1])
	}
	return resp, string(b)
}

func (c *client) get(path string) (*http.Response, string) { return c.do("GET", path, nil, "", nil) }

// post submits a form; the CSRF token is added unless the form already has the key.
func (c *client) post(path string, form url.Values) (*http.Response, string) {
	if form == nil {
		form = url.Values{}
	}
	if _, ok := form["csrf"]; !ok && c.csrf != "" {
		form.Set("csrf", c.csrf)
	}
	return c.do("POST", path, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", nil)
}

func (c *client) api(method, path string, body any, hdr map[string]string) (*http.Response, map[string]any) {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	h := map[string]string{"X-CSRF-Token": c.csrf}
	for k, v := range hdr {
		h[k] = v
	}
	resp, s := c.do(method, path, r, "application/json", h)
	var out map[string]any
	_ = json.Unmarshal([]byte(s), &out)
	return resp, out
}

// loginParent signs a parent in through the real recovery-code flow.
func (w *webEnv) loginParent(p authz.Principal) *client {
	w.t.Helper()
	codes, err := w.svc.Identity.RegenerateRecoveryCodes(context.Background(), p)
	if err != nil {
		w.t.Fatal(err)
	}
	c := w.anon()
	resp, _ := c.post("/recover", url.Values{"code": {codes[0]}})
	if resp.StatusCode != http.StatusSeeOther {
		w.t.Fatalf("recover login: status %d", resp.StatusCode)
	}
	c.get("/security") // load CSRF token
	if c.csrf == "" {
		w.t.Fatal("no csrf token after login")
	}
	return c
}

// loginChild connects a child device through the real device-invitation flow (device key).
func (w *webEnv) loginChild(parent authz.Principal, child ids.UUID) (*client, string) {
	w.t.Helper()
	token, _, err := w.svc.Identity.CreateDeviceInvitation(context.Background(), parent, child)
	if err != nil {
		w.t.Fatal(err)
	}
	c := w.anon()
	resp, _ := c.post("/join/device", url.Values{"token": {token}, "device_name": {"Tablet"}})
	if resp.StatusCode != http.StatusSeeOther {
		w.t.Fatalf("device join: status %d", resp.StatusCode)
	}
	c.get("/profile")
	if c.csrf == "" {
		w.t.Fatal("no csrf token after child login")
	}
	return c, token
}

func wantStatus(t *testing.T, resp *http.Response, want ...int) {
	t.Helper()
	for _, w := range want {
		if resp.StatusCode == w {
			return
		}
	}
	t.Fatalf("%s %s: status %d, want %v", resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want)
}

func TestWebSecurityHeadersAndAnonymous(t *testing.T) {
	w := newWebEnv(t)
	c := w.anon()
	resp, body := c.get("/welcome")
	wantStatus(t, resp, 200)
	if got := resp.Header.Get("Content-Security-Policy"); got != httpx.CSP {
		t.Fatalf("CSP = %q", got)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing nosniff")
	}
	if strings.Contains(body, "<script>") || strings.Contains(body, " style=\"") || strings.Contains(body, "onclick=") {
		t.Fatal("inline script or style found")
	}
	resp, _ = c.get("/parent")
	wantStatus(t, resp, http.StatusSeeOther)
	resp, j := c.api("GET", "/api/v1/me", nil, nil)
	wantStatus(t, resp, http.StatusUnauthorized)
	if j["error"] == nil {
		t.Fatal("expected error object")
	}
	resp, _ = c.get("/demo")
	wantStatus(t, resp, http.StatusNotFound) // demo mode is off
}

func TestWebCrossFamilyIsolation(t *testing.T) {
	w := newWebEnv(t)
	ctx := context.Background()
	famA := w.Family("A")
	childA := w.Child(&famA, "Ana")
	famB := w.Family("B")
	txA, err := w.svc.Spending.Credit(ctx, famA.Parent, ledger.Deposit, spending.Entry{Child: childA.UserID, Amount: testkit.CHF(30), Description: "Start", IdempotencyKey: testkit.Key()})
	if err != nil {
		t.Fatal(err)
	}
	goalA, err := w.svc.Savings.Create(ctx, famA.Parent, childA.UserID, savings.GoalInput{Name: "Velo", Target: testkit.CHF(100), Icon: "bike"})
	if err != nil {
		t.Fatal(err)
	}
	reqA, err := w.svc.Requests.Create(ctx, childA, requests.Input{Child: childA.UserID, Kind: requests.CashPayout, Amount: testkit.CHF(5), Description: "Kino"})
	if err != nil {
		t.Fatal(err)
	}
	pb := w.loginParent(famB.Parent)
	cid, tid, gid, rid := ids.String(childA.UserID), ids.String(txA.ID), ids.String(goalA), ids.String(reqA)
	for _, path := range []string{"/c/" + cid, "/c/" + cid + "/tx", "/c/" + cid + "/goals/" + gid, "/c/" + cid + "/insights",
		"/tx/" + tid, "/requests/" + rid, "/api/v1/children/" + cid + "/balances", "/api/v1/transactions/" + tid,
		"/api/v1/goals/" + gid, "/api/v1/requests/" + rid, "/export/transactions.csv?child=" + cid} {
		resp, body := pb.get(path)
		wantStatus(t, resp, http.StatusNotFound)
		if strings.Contains(body, "Ana") || strings.Contains(body, "Velo") {
			t.Fatalf("%s leaks foreign data", path)
		}
	}
	// Writes against foreign objects are rejected and change nothing.
	resp, _ := pb.post("/c/"+cid+"/credit", url.Values{"type": {"deposit"}, "amount": {"10"}, "idempotency_key": {"x1"}})
	wantStatus(t, resp, http.StatusNotFound)
	resp, _ = pb.post("/requests/"+rid+"/approve", nil)
	wantStatus(t, resp, http.StatusNotFound)
	resp, _ = pb.post("/tx/"+tid+"/reverse", url.Values{"reason": {"x"}})
	wantStatus(t, resp, http.StatusNotFound)
	resp, _ = pb.api("POST", "/api/v1/children/"+cid+"/credits", map[string]any{"amount": 1000, "type": "deposit", "description": "x"}, map[string]string{"Idempotency-Key": "k1"})
	wantStatus(t, resp, http.StatusNotFound)
	if b := w.Balances(famA, childA.UserID); b.Total() != testkit.CHF(30) {
		t.Fatalf("foreign write changed balance: %d", b.Total())
	}
	r, _ := w.svc.Requests.Get(ctx, famA.Parent, reqA)
	if r.Status != requests.Pending {
		t.Fatalf("foreign approve changed status: %s", r.Status)
	}
	// The other family's own data is unaffected and visible to them.
	resp, j := pb.api("GET", "/api/v1/children", nil, nil)
	wantStatus(t, resp, 200)
	if kids := j["children"].([]any); len(kids) != 0 {
		t.Fatalf("family B sees children: %v", kids)
	}
	w.Verify()
}

func TestWebSiblingAndChildPermissions(t *testing.T) {
	w := newWebEnv(t)
	ctx := context.Background()
	fam := w.Family("S")
	c1 := w.Child(&fam, "Mia")
	c2 := w.Child(&fam, "Leo")
	for _, c := range []authz.Principal{c1, c2} {
		if _, err := w.svc.Spending.Credit(ctx, fam.Parent, ledger.Deposit, spending.Entry{Child: c.UserID, Amount: testkit.CHF(20), Description: "Start", IdempotencyKey: testkit.Key()}); err != nil {
			t.Fatal(err)
		}
	}
	mia, _ := w.loginChild(fam.Parent, c1.UserID)
	leo := ids.String(c2.UserID)
	for _, path := range []string{"/c/" + leo, "/c/" + leo + "/tx", "/c/" + leo + "/goals", "/api/v1/children/" + leo + "/transactions", "/export/transactions.csv?child=" + leo} {
		resp, _ := mia.get(path)
		wantStatus(t, resp, http.StatusNotFound)
	}
	resp, _ := mia.post("/c/"+leo+"/cash/expense", url.Values{"amount": {"1"}, "idempotency_key": {"s1"}})
	wantStatus(t, resp, http.StatusNotFound)
	// A child cannot perform parent-only operations on their own accounts.
	self := ids.String(c1.UserID)
	resp, _ = mia.post("/c/"+self+"/credit", url.Values{"type": {"gift"}, "amount": {"50"}, "idempotency_key": {"s2"}})
	wantStatus(t, resp, http.StatusForbidden, http.StatusNotFound)
	resp, _ = mia.post("/c/"+self+"/cash/payout", url.Values{"amount": {"5"}, "idempotency_key": {"s3"}})
	wantStatus(t, resp, http.StatusForbidden, http.StatusNotFound)
	resp, _ = mia.post("/c/"+self+"/purchase", url.Values{"amount": {"5"}, "description": {"x"}, "idempotency_key": {"s4"}})
	wantStatus(t, resp, http.StatusForbidden, http.StatusNotFound)
	resp, _ = mia.post("/c/"+self+"/allowance/new", url.Values{"name": {"x"}, "amount": {"100"}, "recurrence": {"weekly"}, "weekday": {"1"}, "start": {"2026-03-02"}})
	wantStatus(t, resp, http.StatusForbidden, http.StatusNotFound)
	resp, _ = mia.get("/settings")
	wantStatus(t, resp, http.StatusForbidden)
	resp, _ = mia.get("/export/family.json")
	wantStatus(t, resp, http.StatusForbidden)
	id, err := w.svc.Requests.Create(ctx, c1, requests.Input{Child: c1.UserID, Kind: requests.CashPayout, Amount: testkit.CHF(5), Description: "Kino"})
	if err != nil {
		t.Fatal(err)
	}
	resp, _ = mia.post("/requests/"+ids.String(id)+"/approve", nil)
	wantStatus(t, resp, http.StatusForbidden, http.StatusNotFound)
	if b := w.Balances(fam, c1.UserID); b.Total() != testkit.CHF(20) || b.Cash != 0 {
		t.Fatalf("child changed balances via parent-only actions: %+v", b)
	}
	// The child's own allowed action works.
	resp, _ = mia.post("/c/"+self+"/cash/income", url.Values{"amount": {"2.50"}, "description": {"Grosi"}, "idempotency_key": {"s5"}})
	wantStatus(t, resp, http.StatusSeeOther)
	if b := w.Balances(fam, c1.UserID); b.Cash != testkit.CHF(2.5) {
		t.Fatalf("cash = %d", b.Cash)
	}
	w.Verify()
}

func TestWebCSRFAndOrigin(t *testing.T) {
	w := newWebEnv(t)
	fam := w.Family("C")
	child := w.Child(&fam, "Ida")
	pc := w.loginParent(fam.Parent)
	path := "/c/" + ids.String(child.UserID) + "/credit"
	form := url.Values{"type": {"deposit"}, "amount": {"10"}, "idempotency_key": {"c1"}, "csrf": {"invalid"}}
	resp, _ := pc.post(path, form)
	wantStatus(t, resp, http.StatusForbidden)
	form.Del("csrf")
	form.Set("csrf", "")
	resp, _ = pc.post(path, form)
	wantStatus(t, resp, http.StatusForbidden)
	// Cross-origin request with a valid token is rejected as well.
	form.Set("csrf", pc.csrf)
	resp, _ = pc.do("POST", path, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", map[string]string{"Origin": "https://evil.example"})
	wantStatus(t, resp, http.StatusForbidden)
	// API without CSRF header.
	resp, _ = pc.do("POST", "/api/v1/children/"+ids.String(child.UserID)+"/credits", strings.NewReader(`{"amount":100,"type":"deposit","description":"x"}`),
		"application/json", map[string]string{"Idempotency-Key": "c2"})
	wantStatus(t, resp, http.StatusForbidden)
	if b := w.Balances(fam, child.UserID); b.Total() != 0 {
		t.Fatalf("CSRF-rejected requests changed money: %d", b.Total())
	}
	form.Del("csrf")
	resp, _ = pc.post(path, form)
	wantStatus(t, resp, http.StatusSeeOther)
	if b := w.Balances(fam, child.UserID); b.Total() != testkit.CHF(10) {
		t.Fatalf("total = %d", b.Total())
	}
}

func TestWebIdempotentSubmissions(t *testing.T) {
	w := newWebEnv(t)
	fam := w.Family("I")
	child := w.Child(&fam, "Ben")
	pc := w.loginParent(fam.Parent)
	path := "/c/" + ids.String(child.UserID) + "/credit"
	form := url.Values{"type": {"deposit"}, "amount": {"12.50"}, "idempotency_key": {"same-key"}}
	for i := 0; i < 3; i++ {
		resp, _ := pc.post(path, form)
		wantStatus(t, resp, http.StatusSeeOther)
	}
	if b := w.Balances(fam, child.UserID); b.Total() != testkit.CHF(12.5) {
		t.Fatalf("form retry duplicated money: %d", b.Total())
	}
	// API retries with the same Idempotency-Key return the same transaction.
	var first string
	for i := 0; i < 2; i++ {
		resp, j := pc.api("POST", "/api/v1/children/"+ids.String(child.UserID)+"/credits",
			map[string]any{"amount": 500, "type": "gift", "description": "Gotte"}, map[string]string{"Idempotency-Key": "api-key-1"})
		wantStatus(t, resp, http.StatusCreated)
		id := j["transaction"].(map[string]any)["id"].(string)
		if first == "" {
			first = id
		} else if id != first {
			t.Fatalf("retry created a second transaction: %s vs %s", id, first)
		}
	}
	resp, _ := pc.api("POST", "/api/v1/children/"+ids.String(child.UserID)+"/credits", map[string]any{"amount": 500, "type": "gift", "description": "x"}, nil)
	wantStatus(t, resp, http.StatusBadRequest)
	if b := w.Balances(fam, child.UserID); b.Total() != testkit.CHF(17.5) {
		t.Fatalf("total = %d", b.Total())
	}
	w.Verify()
}

func TestWebDeviceRevocationAndInvitationReplay(t *testing.T) {
	w := newWebEnv(t)
	ctx := context.Background()
	fam := w.Family("D")
	child := w.Child(&fam, "Noa")
	kid, token := w.loginChild(fam.Parent, child.UserID)
	resp, _ := kid.get("/c/" + ids.String(child.UserID))
	wantStatus(t, resp, 200)

	// A used invitation cannot be replayed.
	again := w.anon()
	resp, _ = again.post("/join/device", url.Values{"token": {token}, "device_name": {"Other"}})
	wantStatus(t, resp, http.StatusBadRequest)
	// An expired invitation cannot be used.
	tok2, _, err := w.svc.Identity.CreateDeviceInvitation(ctx, fam.Parent, child.UserID)
	if err != nil {
		t.Fatal(err)
	}
	w.Clock.Advance(16 * time.Minute)
	resp, _ = again.post("/join/device", url.Values{"token": {tok2}, "device_name": {"Late"}})
	wantStatus(t, resp, http.StatusBadRequest)

	// The parent revokes the child's device; the device is signed out immediately,
	// and its device key cannot create a new session.
	devs, err := w.svc.Identity.Devices(ctx, w.Principal(fam.Parent.UserID))
	if err != nil {
		t.Fatal(err)
	}
	var dev ids.UUID
	for _, d := range devs {
		if d.UserID == child.UserID {
			dev = d.ID
		}
	}
	pc := w.loginParent(fam.Parent)
	resp, _ = pc.post("/security/devices/"+ids.String(dev)+"/revoke", nil)
	wantStatus(t, resp, http.StatusSeeOther)
	resp, _ = kid.get("/c/" + ids.String(child.UserID))
	wantStatus(t, resp, http.StatusSeeOther)
	if loc := resp.Header.Get("Location"); loc != "/login" {
		t.Fatalf("revoked device redirected to %q", loc)
	}
	resp, _ = kid.api("GET", "/api/v1/me", nil, nil)
	wantStatus(t, resp, http.StatusUnauthorized)
}

func TestWebRecoveryCodesAndRateLimit(t *testing.T) {
	w := newWebEnv(t)
	fam := w.Family("R")
	codes, err := w.svc.Identity.RegenerateRecoveryCodes(context.Background(), fam.Parent)
	if err != nil {
		t.Fatal(err)
	}
	c := w.anon()
	resp, _ := c.post("/recover", url.Values{"code": {codes[1]}})
	wantStatus(t, resp, http.StatusSeeOther)
	d := w.anon()
	resp, _ = d.post("/recover", url.Values{"code": {codes[1]}}) // single use
	wantStatus(t, resp, http.StatusUnprocessableEntity)
	for i := 0; i < 3; i++ {
		resp, _ = d.post("/recover", url.Values{"code": {"AAAA-BBBB-CCCC-DDDD"}})
	}
	wantStatus(t, resp, http.StatusUnprocessableEntity)
	resp, _ = d.post("/recover", url.Values{"code": {codes[2]}}) // 6th attempt from this IP within the window
	wantStatus(t, resp, http.StatusTooManyRequests)
}

func pngBytes(t *testing.T) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 20, 10))
	for x := 0; x < 20; x++ {
		img.Set(x, 5, color.RGBA{200, 0, 0, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (c *client) upload(path, name string, data []byte) *http.Response {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	_ = mw.WriteField("csrf", c.csrf)
	_ = mw.WriteField("back", "/")
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	resp, _ := c.do("POST", path, &b, mw.FormDataContentType(), nil)
	return resp
}

func TestWebAttachmentsValidationAndIsolation(t *testing.T) {
	w := newWebEnv(t)
	ctx := context.Background()
	fam := w.Family("U")
	child := w.Child(&fam, "Eli")
	if _, err := w.svc.Spending.Credit(ctx, fam.Parent, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: testkit.CHF(20), Description: "Start", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Cash.Payout(ctx, fam.Parent, cash.Entry{Child: child.UserID, Amount: testkit.CHF(10), Description: "Bar", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	tx, err := w.svc.Cash.Expense(ctx, child, cash.Entry{Child: child.UserID, Amount: testkit.CHF(3), Description: "Glace", IdempotencyKey: testkit.Key()})
	if err != nil {
		t.Fatal(err)
	}
	pc := w.loginParent(fam.Parent)
	target := "/attachments/transaction/" + ids.String(tx.ID)
	// Not an image: rejected, nothing stored.
	resp := pc.upload(target, "evil.png", []byte("<script>alert(1)</script>"))
	wantStatus(t, resp, http.StatusSeeOther)
	if a, _ := w.svc.Attachments.For(ctx, fam.Parent, "transaction", tx.ID); a != nil {
		t.Fatal("invalid file was stored")
	}
	resp = pc.upload(target, "receipt.png", pngBytes(t))
	wantStatus(t, resp, http.StatusSeeOther)
	a, err := w.svc.Attachments.For(ctx, fam.Parent, "transaction", tx.ID)
	if err != nil || a == nil {
		t.Fatalf("valid image not stored: %v", err)
	}
	resp, body := pc.get("/files/" + ids.String(a.ID))
	wantStatus(t, resp, 200)
	if resp.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(body, "\x89PNG") {
		t.Fatalf("unexpected file response %q", resp.Header.Get("Content-Type"))
	}
	other := w.Family("X")
	pb := w.loginParent(other.Parent)
	resp, _ = pb.get("/files/" + ids.String(a.ID))
	wantStatus(t, resp, http.StatusNotFound)
	resp = pb.upload(target, "receipt.png", pngBytes(t))
	wantStatus(t, resp, http.StatusNotFound)
}

func TestWebEndToEndMoneyFlow(t *testing.T) {
	// The mandatory reference scenario, driven entirely through HTTP forms.
	w := newWebEnv(t)
	fam := w.Family("E")
	child := w.Child(&fam, "Lou")
	pc := w.loginParent(fam.Parent)
	base := "/c/" + ids.String(child.UserID)
	steps := []struct {
		path string
		form url.Values
	}{
		{base + "/credit", url.Values{"type": {"deposit"}, "amount": {"100"}, "idempotency_key": {"e1"}}},
		{base + "/cash/payout", url.Values{"amount": {"20"}, "idempotency_key": {"e2"}}},
	}
	for _, s := range steps {
		resp, body := pc.post(s.path, s.form)
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("%s: %d %s", s.path, resp.StatusCode, body)
		}
	}
	kid, _ := w.loginChild(fam.Parent, child.UserID)
	resp, _ := kid.post(base+"/cash/expense", url.Values{"amount": {"5"}, "description": {"Glace"}, "idempotency_key": {"e3"}})
	wantStatus(t, resp, http.StatusSeeOther)
	resp, _ = kid.post(base+"/goals/new", url.Values{"name": {"Velo"}, "target": {"200"}, "icon": {"bike"}})
	wantStatus(t, resp, http.StatusSeeOther)
	goalPath := resp.Header.Get("Location")
	resp, _ = kid.post(goalPath+"/contribute", url.Values{"amount": {"30"}, "idempotency_key": {"e4"}})
	wantStatus(t, resp, http.StatusSeeOther)
	resp, _ = pc.post(base+"/purchase", url.Values{"amount": {"10"}, "description": {"Buch"}, "idempotency_key": {"e5"}})
	wantStatus(t, resp, http.StatusSeeOther)
	b := w.Balances(fam, child.UserID)
	if b.Pocket != testkit.CHF(40) || b.Cash != testkit.CHF(15) || b.Savings != testkit.CHF(30) || b.Total() != testkit.CHF(85) || b.Free() != testkit.CHF(55) {
		t.Fatalf("reference scenario via HTTP: %+v total=%d free=%d", b, b.Total(), b.Free())
	}
	// Overdrawing through the form is rejected with a clear error and no change.
	resp, body := kid.post(base+"/cash/expense", url.Values{"amount": {"99"}, "description": {"Zu viel"}, "idempotency_key": {"e6"}})
	wantStatus(t, resp, http.StatusUnprocessableEntity)
	if !strings.Contains(body, "reicht") {
		t.Fatal("expected insufficient funds message")
	}
	if w.Balances(fam, child.UserID) != b {
		t.Fatal("rejected expense changed balances")
	}
	// Every page of the child context renders for parent and child.
	for _, c := range []*client{pc, kid} {
		for _, p := range []string{base, base + "/tx", base + "/accounts/pocket", base + "/accounts/cash", base + "/goals", goalPath,
			base + "/insights", base + "/insights?period=all", base + "/calculator?target=100&saving=5", base + "/wishes", base + "/count?counted=15",
			base + "/allowance", "/requests", "/notifications", "/profile", "/security", "/export"} {
			resp, body := c.get(p)
			if resp.StatusCode != 200 || strings.Contains(body, "<no value>") {
				t.Fatalf("GET %s: %d", p, resp.StatusCode)
			}
		}
	}
	w.Verify()
}

func TestWebAPIContract(t *testing.T) {
	w := newWebEnv(t)
	ctx := context.Background()
	fam := w.Family("P")
	child := w.Child(&fam, "Ari")
	pc := w.loginParent(fam.Parent)
	// API clients obtain the CSRF token from /me and can use it.
	resp, me := pc.api("GET", "/api/v1/me", nil, nil)
	wantStatus(t, resp, 200)
	tok, _ := me["csrf_token"].(string)
	if tok == "" {
		t.Fatal("me has no csrf_token")
	}
	pc.csrf = tok
	cid := ids.String(child.UserID)
	resp, j := pc.api("POST", "/api/v1/children/"+cid+"/credits", map[string]any{"amount": 100, "type": "purchase", "description": "x"}, map[string]string{"Idempotency-Key": "t1"})
	wantStatus(t, resp, http.StatusUnprocessableEntity)
	if j["error"].(map[string]any)["code"] == "internal" {
		t.Fatal("invalid type mapped to internal error")
	}
	goal, err := w.svc.Savings.Create(ctx, fam.Parent, child.UserID, savings.GoalInput{Name: "Ball", Target: testkit.CHF(20), Icon: "ball"})
	if err != nil {
		t.Fatal(err)
	}
	resp, _ = pc.api("POST", "/api/v1/goals/"+ids.String(goal)+"/pause", nil, nil)
	wantStatus(t, resp, 200)
	resp, _ = pc.api("POST", "/api/v1/notifications/read", map[string]any{"id": "not-a-uuid"}, nil)
	wantStatus(t, resp, http.StatusBadRequest)
	resp, _ = pc.api("POST", "/api/v1/notifications/read", nil, nil)
	wantStatus(t, resp, 200)
}
