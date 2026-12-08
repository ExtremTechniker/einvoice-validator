//go:build js && wasm

// Command wasm runs the validator in the browser (GOOS=js GOARCH=wasm). It
// registers einvoiceValidate(bytes Uint8Array, name string, opts object) →
// Promise<{verdict, advice, json, html, text, xml, invoice, invoice_xml,
// expert}> on the global object. Only with opts.invoice or opts.expert set
// (viewer, installed app): invoice is the content for the viewer (JSON of
// invoice.Data, empty if unreadable), invoice_xml the XML embedded in a
// PDF. With the option expert=true, expert is the JSON of invoice.Expert:
// source XML, origin of every field and the errors placed in the XML.
// Nothing leaves the browser: rules and engine are compiled in.
package main

import (
	"context"
	"encoding/json"
	"strconv"
	"syscall/js"
	"time"

	"github.com/ExtremTechniker/einvoice-validator/internal/engine"
	"github.com/ExtremTechniker/einvoice-validator/internal/invoice"
	"github.com/ExtremTechniker/einvoice-validator/internal/report"
	"github.com/ExtremTechniker/einvoice-validator/internal/server"
	"github.com/ExtremTechniker/einvoice-validator/rules"
)

var version = "dev"

func main() {
	var sources []engine.Source
	for _, c := range rules.Builtin() {
		sources = append(sources, engine.Source{FS: c.FS, Scenarios: c.Scenarios})
	}
	eng, err := engine.LoadAll(sources...)
	global := js.Global()
	if err != nil {
		global.Call("dispatchEvent", global.Get("CustomEvent").New("einvoice-error", map[string]any{"detail": err.Error()}))
		select {}
	}
	global.Set("einvoiceVersion", version)
	global.Set("einvoiceValidate", js.FuncOf(func(_ js.Value, args []js.Value) any {
		data := make([]byte, args[0].Get("length").Int())
		js.CopyBytesToGo(data, args[0])
		name := args[1].String()
		get := func(string) string { return "" }
		if len(args) > 2 && args[2].Type() == js.TypeObject {
			o := args[2]
			get = func(k string) string {
				v := o.Get(k)
				if v.IsUndefined() || v.IsNull() {
					return ""
				}
				return v.String()
			}
		}
		// The executor runs synchronously inside the Promise constructor,
		// so it can be released as soon as the promise exists.
		executor := js.FuncOf(func(_ js.Value, pa []js.Value) any {
			resolve, reject := pa[0], pa[1]
			go func() {
				out, err := validate(eng, data, name, get)
				if err != nil {
					reject.Invoke(err.Error())
					return
				}
				resolve.Invoke(js.ValueOf(out))
			}()
			return nil
		})
		defer executor.Release()
		return global.Get("Promise").New(executor)
	}))
	global.Call("dispatchEvent", global.Get("Event").New("einvoice-ready"))
	select {}
}

func validate(eng *engine.Engine, data []byte, name string, get func(string) string) (map[string]any, error) {
	opts, err := report.ParseOptions(get)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	doc, src, err := invoice.Prepare(context.Background(), data)
	if err != nil {
		return map[string]any{"error": err.Error()}, nil
	}
	if src.Attachment != "" {
		name = src.Attachment
	}
	rep, err := eng.Validate(context.Background(), doc, name)
	if err != nil {
		return nil, err
	}
	rep.Profile = src.Profile
	view := rep.View(opts)
	j, _ := json.Marshal(server.Result{Source: src, Report: view, DurationMS: time.Since(start).Milliseconds()})
	title, advice := rep.ClerkVerdict()
	out := map[string]any{
		"verdict": title,
		"advice":  advice,
		"json":    string(j),
		"html":    string(view.HTML()),
		"text":    view.Text(),
		"xml":     string(rep.XML()),
		"invoice": "",
	}
	// Reading the invoice parses the document a second time: only for the
	// pages that show it.
	expert, _ := strconv.ParseBool(get("expert"))
	if get("invoice") == "" && !expert {
		return out, nil
	}
	var inv *invoice.Data
	if expert {
		// all messages with their locations, whatever the report variant
		d, ex, err := invoice.ReadExpert(doc, rep.Messages)
		if err == nil {
			inv = d
			b, _ := json.Marshal(ex)
			out["expert"] = string(b)
		}
	} else if d, err := invoice.Read(doc); err == nil {
		inv = d
	}
	if inv != nil {
		inv.Profile = src.Profile
		b, _ := json.Marshal(inv)
		out["invoice"] = string(b)
	}
	if src.Type == "pdf" {
		out["invoice_xml"] = string(doc)
	}
	return out, nil
}
