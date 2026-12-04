// Command einvoice-validator validates electronic invoices (ZUGFeRD / Factur-X,
// XRechnung, EN 16931; UBL and CII; PDF with embedded XML or plain XML)
// against KoSIT scenario configurations, like the KoSIT validator, in pure Go.
//
//	einvoice-validator [serve]                 run the HTTP service (default)
//	einvoice-validator check [-f fmt] FILE|DIR...  validate files, exit 1 if one is not accepted
//	einvoice-validator extract FILE            print the invoice XML embedded in a PDF
//	einvoice-validator healthcheck             exit 0 if the local service is ready
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ExtremTechniker/einvoice-validator/internal/engine"
	"github.com/ExtremTechniker/einvoice-validator/internal/invoice"
	"github.com/ExtremTechniker/einvoice-validator/internal/report"
	"github.com/ExtremTechniker/einvoice-validator/internal/server"
	"github.com/ExtremTechniker/einvoice-validator/internal/xslt"
	"github.com/ExtremTechniker/einvoice-validator/rules"
)

// version is set at build time (-ldflags "-X main.version=…").
var version = "dev"

const usage = `einvoice-validator [serve]                 run the HTTP service (default)
einvoice-validator version                print the version
einvoice-validator check [flags] FILE|DIR...  validate PDF/XML files (a directory: its .xml
                                          and .pdf files); exit code 0 = all accepted,
                                          1 = at least one rejected, 2 = unreadable input
    -f text|json|jsonl|xml|html|junit     output format (default text); jsonl = one line per
                                          file, junit = one test case per file (for CI)
    -report full|short|clerk|kosit        full (default); short = verdict + errors;
                                          clerk = German, by invoice field, without XPath;
                                          kosit = with -f html: the report stylesheet's HTML
    -min-level information|warning|error  only messages of at least this level
    -no-location                          leave out XPath locations and line numbers
    -max-messages N                       at most N messages per file
    -report-xsl FILE                      KoSIT report stylesheet to use instead of the
                                          configuration's (decides accept/reject like KoSIT)
einvoice-validator extract FILE            print the invoice XML embedded in a ZUGFeRD PDF
einvoice-validator healthcheck             exit 0 if the service on $LISTEN is ready (for
                                          container health checks: the image has no shell)

Environment:
  LISTEN            listen address (serve)                 (:8080)
  RULES_DIR         KoSIT configuration directories (separated by ':', first
                    has precedence) instead of the built-in ZUGFeRD 2.5.2 /
                    Factur-X 1.09.2 and XRechnung 3.0.2 / EN 16931 rules
  RULES_SCENARIOS   scenario file inside the rules         (scenarios.xml)
  REPORT_XSL        KoSIT report stylesheet replacing the configuration's
  MAX_BODY_MB       max. upload size in MiB (serve)        (20)
  LOG_FORMAT        json or text                           (json)

Rules: ZUGFeRD 2.5.2 / Factur-X 1.09.2 by FeRD (AWV e.V.); XRechnung 3.0.2 by KoSIT with
EN 16931 rules by CEN/TC 434, UBL 2.1 (OASIS) and CII D16B (UN/CEFACT) schemas. This application
is based on the ZUGFeRD standard and EN 16931; reproduced with the permission of CEN and DIN as
copyright holders, who accept no liability for this application. Licenses: NOTICE.`

func main() {
	cmd := "serve"
	args := os.Args[1:]
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	var err error
	code := 0
	switch cmd {
	case "serve":
		err = serve()
	case "check":
		code, err = check(args)
	case "extract":
		if len(args) != 1 {
			err = errors.New("usage: einvoice-validator extract FILE.pdf")
			break
		}
		err = extract(args[0])
	case "healthcheck":
		err = healthcheck()
	case "version", "--version":
		fmt.Println(version)
	case "-h", "--help", "help":
		fmt.Println(usage)
	default:
		err = fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
	os.Exit(code)
}

func loadEngine(reportXSL string) (*engine.Engine, string, error) {
	var sources []engine.Source
	var names []string
	if dirs := os.Getenv("RULES_DIR"); dirs != "" {
		for _, dir := range filepath.SplitList(dirs) {
			sources = append(sources, engine.Source{FS: os.DirFS(dir), Scenarios: env("RULES_SCENARIOS", "scenarios.xml")})
			names = append(names, dir)
		}
	} else {
		for _, c := range rules.Builtin() {
			sources = append(sources, engine.Source{FS: c.FS, Scenarios: c.Scenarios})
			names = append(names, c.Name)
		}
	}
	source := strings.Join(names, ", ")
	e, err := engine.LoadAll(sources...)
	if err != nil {
		return nil, "", fmt.Errorf("load rules (%s): %w", source, err)
	}
	if reportXSL == "" {
		reportXSL = os.Getenv("REPORT_XSL")
	}
	if reportXSL != "" {
		// imports of the stylesheet resolve relative to its directory
		s, err := xslt.Load(os.DirFS(filepath.Dir(reportXSL)), filepath.Base(reportXSL))
		if err != nil {
			return nil, "", fmt.Errorf("report stylesheet: %w", err)
		}
		e.SetReportStylesheet(s, reportXSL)
		source += ", report " + reportXSL
	}
	return e, source, nil
}

func serve() error {
	logger := newLogger()

	maxBody, err := envInt("MAX_BODY_MB", 20)
	if err != nil {
		return err
	}
	start := time.Now()
	eng, source, err := loadEngine("")
	if err != nil {
		return err
	}
	logger.Info("rules loaded", "version", version, "config", eng.Name, "source", source, "scenarios", len(eng.Scenarios()), "duration", time.Since(start).Round(time.Millisecond))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := &server.Server{
		Validator: eng,
		Backend:   engine.EngineName + " (" + eng.Name + ")",
		MaxBody:   int64(maxBody) << 20,
		Logger:    logger,
	}
	httpSrv := &http.Server{
		Addr:              env("LISTEN", ":8080"),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}

	errc := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", httpSrv.Addr)
		errc <- httpSrv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return httpSrv.Shutdown(shutdownCtx)
}

func check(args []string) (int, error) {
	fl := flag.NewFlagSet("check", flag.ContinueOnError)
	format := fl.String("f", "text", "output format: text, json, jsonl, xml, html or junit")
	var opts report.Options
	fl.StringVar(&opts.Variant, "report", "full", "report variant: full, short, clerk (German, by invoice field) or kosit (HTML of the report stylesheet)")
	fl.StringVar(&opts.MinLevel, "min-level", "", "only messages of at least this level: information, warning, error")
	fl.BoolVar(&opts.NoLocation, "no-location", false, "leave out XPath locations and line numbers")
	fl.IntVar(&opts.MaxMessages, "max-messages", 0, "show at most N messages per file (0 = all)")
	reportXSL := fl.String("report-xsl", "", "use this KoSIT report stylesheet instead of the configuration's (default $REPORT_XSL)")
	if err := fl.Parse(args); err != nil {
		return 0, err
	}
	if fl.NArg() == 0 {
		return 0, errors.New("usage: einvoice-validator check [flags] FILE|DIR...")
	}
	if err := opts.Validate(); err != nil {
		return 0, err
	}
	switch *format {
	case "text", "json", "jsonl", "xml", "html", "junit":
	default:
		return 0, fmt.Errorf("unknown format %q", *format)
	}
	files, err := expandArgs(fl.Args())
	if err != nil {
		return 0, err
	}
	eng, _, err := loadEngine(*reportXSL)
	if err != nil {
		return 0, err
	}
	code := 0
	var lines []report.Line
	for _, file := range files {
		start := time.Now()
		// An unreadable file is reported like an unusable document (exit
		// code 2) and does not stop the other files or the JUnit report.
		var doc []byte
		var src invoice.Source
		data, err := os.ReadFile(file)
		if err == nil {
			doc, src, err = invoice.Prepare(context.Background(), data)
		}
		if err != nil {
			code = max(code, 2)
			switch *format {
			case "jsonl", "junit":
				l := report.Line{File: file, Verdict: "ERROR", Error: err.Error()}
				lines = append(lines, l)
				if *format == "jsonl" {
					printJSON(l)
				}
			default:
				fmt.Fprintf(os.Stderr, "%s: %v\n", file, err)
			}
			continue
		}
		rep, err := eng.Validate(context.Background(), doc, filepath.Base(file))
		if err != nil {
			return 0, err
		}
		rep.Profile = src.Profile
		if !rep.Accepted {
			code = max(code, 1)
		}
		view := rep.View(opts)
		switch *format {
		case "json":
			printJSON(server.Result{Source: src, Report: view, DurationMS: time.Since(start).Milliseconds()})
		case "jsonl":
			printJSON(view.Line(file, time.Since(start)))
		case "junit":
			lines = append(lines, view.Line(file, time.Since(start)))
		case "xml":
			os.Stdout.Write(rep.XML())
		case "html":
			os.Stdout.Write(view.HTML())
		default:
			if view.Variant == report.VariantClerk {
				fmt.Printf("== %s\n%s\n", file, view.Text())
			} else {
				fmt.Printf("%s: %s", file, view.Text())
			}
		}
	}
	if *format == "junit" {
		os.Stdout.Write(report.JUnit(lines))
	}
	return code, nil
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func extract(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	doc, src, err := invoice.Prepare(context.Background(), data)
	if err != nil {
		return err
	}
	info, _ := json.Marshal(src)
	fmt.Fprintln(os.Stderr, string(info))
	_, err = os.Stdout.Write(doc)
	return err
}

// expandArgs replaces each directory argument with the .xml and .pdf files
// directly inside it, sorted by name. Containers have no shell to expand globs,
// so "check /data" is how a mounted folder is validated.
func expandArgs(args []string) ([]string, error) {
	var files []string
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil || !info.IsDir() {
			files = append(files, arg) // errors are reported when reading
			continue
		}
		entries, err := os.ReadDir(arg)
		if err != nil {
			return nil, err
		}
		n := len(files)
		for _, e := range entries {
			switch strings.ToLower(filepath.Ext(e.Name())) {
			case ".xml", ".pdf":
				if e.Type().IsRegular() {
					files = append(files, filepath.Join(arg, e.Name()))
				}
			}
		}
		if len(files) == n {
			return nil, fmt.Errorf("%s: no .xml or .pdf files", arg)
		}
	}
	return files, nil
}

// healthcheck asks the service on $LISTEN for /readyz. The image is distroless
// (no shell, curl or wget), so container health checks run the binary itself.
func healthcheck() error {
	addr := env("LISTEN", ":8080")
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("LISTEN %q: %w", addr, err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/readyz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("readyz: %s", resp.Status)
	}
	return nil
}

func newLogger() *slog.Logger {
	var h slog.Handler
	if os.Getenv("LOG_FORMAT") == "text" {
		h = slog.NewTextHandler(os.Stderr, nil)
	} else {
		h = slog.NewJSONHandler(os.Stderr, nil)
	}
	return slog.New(h)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return n, nil
}
