// Package cli implements the depradar command line.
package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/AleksZyro/DepRadar/internal/discovery"
	"github.com/AleksZyro/DepRadar/internal/manifest"
	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/AleksZyro/DepRadar/internal/registry"
	"github.com/AleksZyro/DepRadar/internal/report"
	"github.com/AleksZyro/DepRadar/internal/scanner"
)

const Version = "0.1.0"

type list []string

func (l *list) String() string { return strings.Join(*l, ", ") }
func (l *list) Set(arg string) error {
	*l = append(*l, arg)
	return nil
}

type options struct {
	dir, ecosystem, format, failOn, color string
	recursive, onlyOutdated               bool
	concurrency                           int
	timeout                               time.Duration
	allow, allowFiles, exclude            list
	skipDirs                              list
	endpoints                             registry.Endpoints
}

type registryFactory func(time.Duration, registry.Endpoints) registry.Sources

func Run(ctx context.Context, args []string, out, stderr io.Writer) int {
	return run(ctx, args, out, stderr, registry.Configured)
}

func run(ctx context.Context, args []string, out, stderr io.Writer, providers registryFactory) int {
	if len(args) == 0 {
		if err := usage(out); err != nil {
			return runtimeError(stderr, err)
		}
		return 0
	}
	switch args[0] {
	case "help", "--help", "-h":
		if len(args) > 1 {
			if len(args) == 2 && args[1] == "scan" {
				return run(ctx, []string{"scan", "--help"}, out, stderr, providers)
			}
			return usageError(stderr, "help accepts only the scan topic")
		}
		if err := usage(out); err != nil {
			return runtimeError(stderr, err)
		}
		return 0
	case "version", "--version":
		if len(args) != 1 {
			return usageError(stderr, "version does not accept arguments")
		}
		if _, err := fmt.Fprintln(out, "depradar "+Version); err != nil {
			return runtimeError(stderr, err)
		}
		return 0
	case "scan":
		return scan(ctx, args[1:], out, stderr, providers)
	default:
		return usageError(stderr, fmt.Sprintf("unknown command %q", args[0]))
	}
}

func usage(out io.Writer) error {
	_, err := fmt.Fprintln(out, "Usage: depradar <scan|version>\n\nRun depradar scan --help for scan options.")
	return err
}

func scan(ctx context.Context, args []string, out, stderr io.Writer, providers registryFactory) int {
	o, err := parse(args, out)
	if errors.Is(err, flag.ErrHelp) {
		if err != flag.ErrHelp {
			return runtimeError(stderr, err)
		}
		return 0
	}
	if err != nil {
		return usageError(stderr, err.Error())
	}
	if err := ctx.Err(); err != nil {
		return runtimeError(stderr, err)
	}
	allow, err := readApprovals(o.allow, o.allowFiles)
	if err != nil {
		return usageError(stderr, err.Error())
	}
	policy, err := scanner.NewPolicy(allow, o.exclude)
	if err != nil {
		return usageError(stderr, err.Error())
	}
	root, err := discovery.Open(o.dir)
	if err != nil {
		return runtimeError(stderr, err)
	}
	defer root.Close()

	inventory, err := manifest.Inventory(ctx, root, o.recursive, model.Ecosystem(o.ecosystem), o.skipDirs...)
	if err != nil {
		return runtimeError(stderr, err)
	}
	data, err := scanner.Scan(ctx, inventory, providers(o.timeout, o.endpoints), policy, o.concurrency)
	if err != nil {
		return runtimeError(stderr, err)
	}
	if err := report.Write(out, data, o.format, colorEnabled(out, o.color), o.onlyOutdated); err != nil {
		return runtimeError(stderr, err)
	}
	if o.failOn == "outdated" && data.Stats.Outdated > 0 {
		return 3
	}
	if o.failOn == "registry-unavailable" && data.Stats.Unavailable > 0 {
		return 4
	}
	return 0
}

func parse(args []string, out io.Writer) (options, error) {
	var o options
	flags := flag.NewFlagSet("scan", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&o.recursive, "recursive", false, "Scan nested project directories")
	flags.StringVar(&o.ecosystem, "ecosystem", "", "Limit to npm, python, go, or nuget")
	flags.StringVar(&o.format, "format", "table", "Output format: table, json, markdown, csv, or sarif")
	flags.BoolVar(&o.onlyOutdated, "only-outdated", false, "Show only known update rows")
	flags.StringVar(&o.failOn, "fail-on", "", "CI failure mode: outdated (exit 3) or registry-unavailable (exit 4)")
	flags.StringVar(&o.color, "color", "auto", "Table color: auto, always, or never")
	flags.IntVar(&o.concurrency, "concurrency", 8, "Maximum concurrent registry requests (1–64)")
	flags.DurationVar(&o.timeout, "timeout", 5*time.Second, "Timeout per HTTP attempt (up to 1m)")
	flags.Var(&o.allow, "allow-public", "Approve one ecosystem:package for public lookup (repeatable)")
	flags.Var(&o.allowFiles, "allow-public-file", "Read approved package names from a local file (repeatable)")
	flags.Var(&o.exclude, "exclude", "Deny an ecosystem:pattern in registry lookups (repeatable)")
	flags.Var(&o.skipDirs, "skip-dir", "Skip a scan-root-relative directory in recursive scans (repeatable)")
	var registryOverrides list
	flags.Var(&registryOverrides, "registry", "Set an ecosystem=base-url for approved package lookups (repeatable)")
	var helpErr error
	flags.Usage = func() {
		_, helpErr = fmt.Fprintln(out, "Usage: depradar scan [directory] [options]\n\nScans offline unless package names are explicitly approved.\nUse -- before a directory name that begins with a dash.")
		var defaults bytes.Buffer
		flags.SetOutput(&defaults)
		flags.PrintDefaults()
		if helpErr == nil {
			_, helpErr = fmt.Fprint(out, strings.TrimPrefix(strings.ReplaceAll("\n"+defaults.String(), "\n  -", "\n  --"), "\n"))
		}
		flags.SetOutput(io.Discard)
	}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		o.dir, args = args[0], args[1:]
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) && helpErr != nil {
			return o, fmt.Errorf("%w: write scan help: %w", flag.ErrHelp, helpErr)
		}
		return o, err
	}
	if flags.NArg() > 1 || (flags.NArg() == 1 && o.dir != "") {
		return o, errors.New("scan accepts one directory; place options before or after it")
	}
	if flags.NArg() == 1 {
		o.dir = flags.Arg(0)
	}
	if o.dir == "" {
		o.dir = "."
	}

	switch o.ecosystem {
	case "", "npm", "python", "go", "nuget":
	default:
		return o, fmt.Errorf("unknown ecosystem %q", o.ecosystem)
	}
	switch o.format {
	case "table", "json", "markdown", "csv", "sarif":
	default:
		return o, fmt.Errorf("unknown report format %q", o.format)
	}
	switch o.color {
	case "auto", "always", "never":
	default:
		return o, fmt.Errorf("unknown color mode %q", o.color)
	}
	switch o.failOn {
	case "", "outdated", "registry-unavailable":
	default:
		return o, fmt.Errorf("unknown fail-on mode %q", o.failOn)
	}
	for i, dir := range o.skipDirs {
		name, err := discovery.NormalizeSkipDir(dir)
		if err != nil {
			return o, err
		}
		o.skipDirs[i] = name
	}
	if o.concurrency < 1 || o.concurrency > 64 {
		return o, errors.New("--concurrency must be between 1 and 64")
	}
	if o.timeout <= 0 || o.timeout > time.Minute {
		return o, errors.New("--timeout must be greater than zero and at most 1m")
	}
	endpoints, err := registry.ParseEndpoints(registryOverrides)
	if err != nil {
		return o, err
	}
	o.endpoints = endpoints
	return o, nil
}

func colorEnabled(out io.Writer, mode string) bool {
	if os.Getenv("NO_COLOR") != "" || mode == "never" {
		return false
	}
	if mode == "always" {
		return true
	}
	file, ok := out.(*os.File)
	if !ok || os.Getenv("TERM") == "dumb" || (runtime.GOOS == "windows" && os.Getenv("WT_SESSION") == "") {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func usageError(stderr io.Writer, msg string) int {
	fmt.Fprintf(stderr, "depradar: %s\nRun depradar scan --help for usage.\n", msg)
	return 2
}

func runtimeError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "depradar: %s\n", err)
	if errors.Is(err, context.Canceled) {
		return 130
	}
	return 1
}
