package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/ExtremTechniker/einvoice-validator/internal/engine"
	"github.com/ExtremTechniker/einvoice-validator/internal/report"
	"github.com/ExtremTechniker/einvoice-validator/internal/testpdf"
	"github.com/ExtremTechniker/einvoice-validator/rules"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func validXML(t *testing.T) []byte { return fixture(t, "valid-en16931.xml") }

// invalidXML fails BR-CO-15 (grand total != tax basis + VAT).
func invalidXML(t *testing.T) []byte {
	return bytes.Replace(validXML(t), []byte("<ram:GrandTotalAmount>238.00"), []byte("<ram:GrandTotalAmount>239.00"), 1)
}

var (
	engOnce sync.Once
	eng     *engine.Engine
	engErr  error
)

// recorder wraps the real engine and remembers what it was given.
type recorder struct {
	got []byte
	err error
}

func (r *recorder) Validate(ctx context.Context, doc []byte, name string) (*report.Report, error) {
	r.got = doc
	if r.err != nil {
		return nil, r.err
	}
	return eng.Validate(ctx, doc, name)
}

func newValidator(t *testing.T) *recorder {
	t.Helper()
	engOnce.Do(func() { eng, engErr = engine.Load(rules.ZUGFeRD(), "scenarios.xml") })
	if engErr != nil {
		t.Fatal(engErr)
	}
	return &recorder{}
}

func newServer(t *testing.T, v Validator, ready bool) http.Handler {
	t.Helper()
	s := &Server{
		Validator: v,
		Ready:     func() bool { return ready },
		Backend:   "fake",
		MaxBody:   1 << 20,
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return s.Handler()
}

func do(t *testing.T, h http.Handler, method, target, contentType string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

type legacyJSON struct {
	Filename    string         `json:"filename"`
	CommandLine string         `json:"command_line"`
	ExitCode    *int           `json:"exit_code"`
	Output      string         `json:"output"`
	Result      map[string]any `json:"result"`
}

// The response shape of the legacy API (former xrechnung-validator service).
func TestLegacyAccepted(t *testing.T) {
	v := newValidator(t)
	invoiceXML := validXML(t)
	rec := do(t, newServer(t, v, true), "POST", "/validator", "application/xml", invoiceXML)

	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	got := decode[legacyJSON](t, rec)
	if got.ExitCode == nil || *got.ExitCode != 0 || got.Filename == "" || got.CommandLine != "fake" || !strings.HasPrefix(got.Output, "ACCEPTED") {
		t.Errorf("unexpected %+v", got)
	}
	if !bytes.Equal(v.got, invoiceXML) {
		t.Error("validator did not receive the posted XML")
	}
}

func TestLegacyRejected(t *testing.T) {
	v := newValidator(t)
	rec := do(t, newServer(t, v, true), "POST", "/validator", "application/xml", invalidXML(t))
	got := decode[legacyJSON](t, rec)
	if rec.Code != 200 || got.ExitCode == nil || *got.ExitCode != 1 || !strings.Contains(got.Output, "BR-CO-15") {
		t.Errorf("status %d, %+v", rec.Code, got)
	}
}

func TestLegacyPDF(t *testing.T) {
	invoiceXML := validXML(t)
	v := newValidator(t)
	pdf := testpdf.WithAttachments(t, map[string][]byte{"factur-x.xml": invoiceXML})

	rec := do(t, newServer(t, v, true), "POST", "/validator", "application/xml", pdf)
	got := decode[legacyJSON](t, rec)
	if *got.ExitCode != 0 || got.Filename != "factur-x.xml" {
		t.Errorf("unexpected %+v", got)
	}
	if !bytes.Equal(v.got, invoiceXML) {
		t.Error("validator did not receive the embedded XML")
	}
}

func TestLegacyGarbage(t *testing.T) {
	v := newValidator(t)
	rec := do(t, newServer(t, v, true), "POST", "/validator", "application/xml", []byte("hello"))
	got := decode[legacyJSON](t, rec)
	if rec.Code != 200 || *got.ExitCode != 2 || v.got != nil {
		t.Errorf("status %d, %+v", rec.Code, got)
	}
}

func TestNotReady(t *testing.T) {
	v := newValidator(t)
	h := newServer(t, v, false)
	if rec := do(t, h, "POST", "/validator", "application/xml", validXML(t)); rec.Code != 503 {
		t.Errorf("validator: status %d", rec.Code)
	}
	if rec := do(t, h, "GET", "/readyz", "", nil); rec.Code != 503 {
		t.Errorf("readyz: status %d", rec.Code)
	}
	if rec := do(t, h, "GET", "/healthz", "", nil); rec.Code != 200 {
		t.Errorf("healthz: status %d", rec.Code)
	}
}

func TestValidatorError(t *testing.T) {
	v := newValidator(t)
	v.err = errors.New("boom")
	rec := do(t, newServer(t, v, true), "POST", "/api/v1/validate", "application/xml", validXML(t))
	if rec.Code != 503 {
		t.Errorf("status %d", rec.Code)
	}
}

func TestTooLarge(t *testing.T) {
	v := newValidator(t)
	big := append([]byte("<x>"), bytes.Repeat([]byte("a"), 2<<20)...)
	if rec := do(t, newServer(t, v, true), "POST", "/validator", "application/xml", big); rec.Code != 413 {
		t.Errorf("status %d", rec.Code)
	}
}

func TestValidateFormats(t *testing.T) {
	v := newValidator(t)
	h := newServer(t, v, true)
	body := invalidXML(t)

	rec := do(t, h, "POST", "/api/v1/validate", "application/xml", body)
	res := decode[map[string]any](t, rec)
	if rec.Code != 200 || res["accepted"] != false || res["errors"].(float64) < 1 || res["scenario"] == "" {
		t.Errorf("json: %d %v", rec.Code, res)
	}
	src, _ := res["source"].(map[string]any)
	if src["profile"] != "EN 16931" || src["syntax"] != "CII" {
		t.Errorf("source: %v", src)
	}

	rec = do(t, h, "POST", "/api/v1/validate?format=xml", "application/xml", body)
	if rec.Header().Get("Content-Type") != "application/xml; charset=utf-8" || !strings.Contains(rec.Body.String(), "<rep:reject") {
		t.Errorf("xml: %s", rec.Body)
	}

	rec = do(t, h, "POST", "/api/v1/validate?format=html", "application/xml", body)
	if !strings.Contains(rec.Body.String(), ">REJECTED</span>") || rec.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("html: %s", rec.Body)
	}

	rec = do(t, h, "POST", "/api/v1/validate?format=text", "application/xml", body)
	if !strings.HasPrefix(rec.Body.String(), "REJECTED") {
		t.Errorf("text: %s", rec.Body)
	}

	rec = do(t, h, "POST", "/api/v1/validate?format=text&report=clerk", "application/xml", body)
	if !strings.HasPrefix(rec.Body.String(), "Prüfergebnis: ABGELEHNT") || strings.Contains(rec.Body.String(), "/rsm:") {
		t.Errorf("clerk text: %s", rec.Body)
	}

	rec = do(t, h, "POST", "/api/v1/validate?format=html&report=clerk", "application/xml", body)
	if !strings.Contains(rec.Body.String(), "<h1>Abgelehnt</h1>") {
		t.Errorf("clerk html: %s", rec.Body)
	}

	rec = do(t, h, "POST", "/api/v1/validate?report=short&max_messages=1", "application/xml", body)
	short := decode[map[string]any](t, rec)
	if msgs := short["messages"].([]any); len(msgs) > 1 || short["report"] != "short" || msgs[0].(map[string]any)["location"] != nil {
		t.Errorf("short: %v", short)
	}

	rec = do(t, h, "POST", "/api/v1/validate?format=junit", "application/xml", body)
	if !strings.Contains(rec.Body.String(), `failures="1"`) {
		t.Errorf("junit: %s", rec.Body)
	}

	rec = do(t, h, "POST", "/api/v1/validate?format=html&report=kosit", "application/xml", body)
	if !strings.Contains(rec.Body.String(), "<h1>Prüfbericht</h1>") || !strings.Contains(rec.Body.String(), "Es wird empfohlen das Dokument zurückzuweisen") {
		t.Errorf("kosit html: %.300s", rec.Body)
	}

	rec = do(t, h, "POST", "/api/v1/validate?report=nope", "application/xml", body)
	if rec.Code != 400 {
		t.Errorf("bad option: status %d", rec.Code)
	}

	rec = do(t, h, "POST", "/api/v1/validate", "application/xml", []byte("nope"))
	if rec.Code != 422 {
		t.Errorf("garbage: status %d", rec.Code)
	}
}

func TestValidateMultipart(t *testing.T) {
	v := newValidator(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("other", "x")
	fw, _ := mw.CreateFormFile("file", "rechnung.xml")
	_, _ = fw.Write(validXML(t))
	_ = mw.Close()

	rec := do(t, newServer(t, v, true), "POST", "/api/v1/validate", mw.FormDataContentType(), buf.Bytes())
	if rec.Code != 200 || decode[map[string]any](t, rec)["accepted"] != true {
		t.Errorf("status %d: %s", rec.Code, rec.Body)
	}
}

func TestIndex(t *testing.T) {
	rec := do(t, newServer(t, newValidator(t), true), "GET", "/", "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<form") {
		t.Errorf("status %d", rec.Code)
	}
}
