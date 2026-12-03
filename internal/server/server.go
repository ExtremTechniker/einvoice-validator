// Package server exposes the validator over HTTP.
package server

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/ExtremTechniker/einvoice-validator/internal/invoice"
	"github.com/ExtremTechniker/einvoice-validator/internal/report"
)

//go:embed index.html
var indexHTML []byte

// Validator validates invoice XML. *engine.Engine implements it.
type Validator interface {
	Validate(ctx context.Context, doc []byte, name string) (*report.Report, error)
}

// Server serves the HTTP API.
type Server struct {
	Validator Validator
	Ready     func() bool
	// Backend is shown as command_line in the legacy response.
	Backend string
	MaxBody int64
	Logger  *slog.Logger
}

// Result is the JSON answer of /api/v1/validate.
type Result struct {
	Source invoice.Source `json:"source"`
	*report.Report
	DurationMS int64 `json:"duration_ms"`
}

// legacyResponse is the response of the former PHP xrechnung-validator
// service, kept for existing clients; exit_code 0 means accepted.
type legacyResponse struct {
	Filename    string  `json:"filename"`
	CommandLine string  `json:"command_line"`
	ExitCode    int     `json:"exit_code"`
	Output      string  `json:"output"`
	Result      *Result `json:"result,omitempty"`
}

const (
	exitAccepted = 0
	exitRejected = 1
	exitInvalid  = 2 // document could not be read at all
)

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("POST /validator", s.legacy)
	mux.HandleFunc("POST /api/v1/validate", s.validate)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok\n") })
	mux.HandleFunc("GET /readyz", s.readyz)
	return mux
}

func (s *Server) index(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(indexHTML)
}

func (s *Server) readyz(w http.ResponseWriter, _ *http.Request) {
	if s.Ready != nil && !s.Ready() {
		http.Error(w, "validator not ready", http.StatusServiceUnavailable)
		return
	}
	_, _ = io.WriteString(w, "ok\n")
}

// run reads the upload, extracts the XML and validates it. The returned
// status is non-zero only for failures that are not about the document.
func (s *Server) run(w http.ResponseWriter, r *http.Request) (res *Result, name string, docErr error, status int, err error) {
	start := time.Now()
	data, name, err := s.readUpload(w, r)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, name, nil, http.StatusRequestEntityTooLarge, fmt.Errorf("document larger than %d bytes", s.MaxBody)
		}
		return nil, name, nil, http.StatusBadRequest, err
	}

	doc, src, err := invoice.Prepare(r.Context(), data)
	if err != nil {
		s.Logger.Info("document rejected before validation", "name", name, "size", len(data), "err", err)
		return nil, name, err, 0, nil
	}
	if src.Attachment != "" {
		name = src.Attachment
	}

	if s.Ready != nil && !s.Ready() {
		return nil, name, nil, http.StatusServiceUnavailable, errors.New("validator not ready")
	}
	rep, err := s.Validator.Validate(r.Context(), doc, name)
	if err != nil {
		s.Logger.Error("validation failed", "name", name, "err", err)
		return nil, name, nil, http.StatusServiceUnavailable, err
	}

	res = &Result{Source: src, Report: rep, DurationMS: time.Since(start).Milliseconds()}
	s.Logger.Info("validated",
		"name", name, "source", src.Type, "profile", src.Profile, "scenario", rep.Scenario,
		"accepted", rep.Accepted, "errors", rep.Errors, "warnings", rep.Warnings, "processing_error", rep.ProcessingError,
		"duration_ms", res.DurationMS)
	return res, name, nil, 0, nil
}

func (s *Server) legacy(w http.ResponseWriter, r *http.Request) {
	res, name, docErr, status, err := s.run(w, r)
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	if name == "" {
		name = "upload.xml"
	}
	out := legacyResponse{Filename: name, CommandLine: s.Backend}
	switch {
	case docErr != nil:
		out.ExitCode = exitInvalid
		out.Output = docErr.Error()
	case res.Accepted:
		out.ExitCode = exitAccepted
		out.Output = res.Summary()
		out.Result = res
	default:
		out.ExitCode = exitRejected
		out.Output = res.Summary()
		out.Result = res
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) validate(w http.ResponseWriter, r *http.Request) {
	res, _, docErr, status, err := s.run(w, r)
	if err != nil {
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	if docErr != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": docErr.Error()})
		return
	}

	opts, err := report.ParseOptions(r.URL.Query().Get)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	res.Profile = res.Source.Profile
	view := *res
	view.Report = res.View(opts)

	switch format(r) {
	case "xml":
		// VARL is the KoSIT format: always the complete report.
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		_, _ = w.Write(res.XML())
	case "html":
		// The report contains text from the uploaded invoice: no scripts, ever.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(view.HTML())
	case "text":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, view.Text())
	case "jsonl":
		writeJSON(w, http.StatusOK, view.Line(res.Name, time.Duration(res.DurationMS)*time.Millisecond))
	case "junit":
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		_, _ = w.Write(report.JUnit([]report.Line{view.Line(res.Name, time.Duration(res.DurationMS)*time.Millisecond)}))
	default:
		writeJSON(w, http.StatusOK, view)
	}
}

func format(r *http.Request) string {
	if f := r.URL.Query().Get("format"); f != "" {
		return f
	}
	accept := r.Header.Get("Accept")
	switch {
	case strings.Contains(accept, "application/json"):
		return "json"
	case strings.Contains(accept, "text/html"):
		return "html"
	case strings.Contains(accept, "application/xml"), strings.Contains(accept, "text/xml"):
		return "xml"
	case strings.Contains(accept, "text/plain"):
		return "text"
	}
	return "json"
}

// readUpload accepts the document as raw body or as multipart field "file".
func (s *Server) readUpload(w http.ResponseWriter, r *http.Request) ([]byte, string, error) {
	r.Body = http.MaxBytesReader(w, r.Body, s.MaxBody)

	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "multipart/form-data" {
		data, err := io.ReadAll(r.Body)
		return data, r.URL.Query().Get("filename"), err
	}

	mr, err := r.MultipartReader()
	if err != nil {
		return nil, "", err
	}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			return nil, "", errors.New(`multipart upload without a "file" field`)
		}
		if err != nil {
			return nil, "", err
		}
		if part.FormName() != "file" {
			continue
		}
		data, err := io.ReadAll(part)
		return data, part.FileName(), err
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
