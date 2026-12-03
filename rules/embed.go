// Package rules embeds the validation configurations shipped with the binary.
package rules

import (
	"embed"
	"io/fs"
)

// Dir is the ZUGFeRD 2.5.2 / Factur-X 1.09.2 configuration (FeRD rules).
const Dir = "zugferd-2.5.2"

// XRechnungDir is the KoSIT configuration for XRechnung 3.0.2 and EN 16931.
const XRechnungDir = "xrechnung-3.0.2"

//go:embed all:zugferd-2.5.2 all:xrechnung-3.0.2
var embedded embed.FS

func sub(dir string) fs.FS {
	s, err := fs.Sub(embedded, dir)
	if err != nil {
		panic(err)
	}
	return s
}

// ZUGFeRD returns the built-in ZUGFeRD / Factur-X configuration (scenarios.xml at its root).
func ZUGFeRD() fs.FS { return sub(Dir) }

// XRechnung returns the built-in KoSIT XRechnung configuration (scenarios.xml at its root).
func XRechnung() fs.FS { return sub(XRechnungDir) }

// Config is a configuration directory with its scenario file.
type Config struct {
	Name      string
	FS        fs.FS
	Scenarios string
}

// Builtin lists the built-in configurations in precedence order: when a
// document matches scenarios of several configurations, the first wins.
func Builtin() []Config {
	return []Config{
		{Name: Dir, FS: ZUGFeRD(), Scenarios: "scenarios.xml"},
		{Name: XRechnungDir, FS: XRechnung(), Scenarios: "scenarios.xml"},
	}
}
