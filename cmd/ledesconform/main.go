package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/dnoe/ledeslint/conformance"
)

var (
	version = "0.1.10"
	commit  = "dev"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("ledesconform", flag.ContinueOnError)
	fs.SetOutput(stderr)

	baseURL := fs.String("base-url", envOr("LEDESHOOK_BASE_URL", "https://api.ledeshook.dev"), "Target ledeshook API base URL")
	webURL := fs.String("web-url", envOr("LEDESHOOK_WEB_URL", ""), "Target web docs base URL (defaults to https://ledeshook.dev for api.ledeshook.dev, else --base-url)")
	apiKey := fs.String("api-key", envOr("LEDESHOOK_API_KEY", ""), "Optional ledeshook API key ($LEDESHOOK_API_KEY)")
	profileStr := fs.String("profile", "", "Comma-separated profiles: public,negative,parse,generate,convert,all (default: all if --api-key set, else public)")
	filter := fs.String("filter", "", "Case-insensitive substring filter on test case names")
	requireAuth := fs.Bool("require-auth", false, "Fail if API key is missing for authenticated profiles")
	offline := fs.Bool("offline", false, "Run offline embedded fixture conformance against pkg/frame, pkg/utbms, and pkg/redact")
	format := fs.String("format", "text", "Output format: text or json")
	timeout := fs.Duration("timeout", 90*time.Second, "Overall suite timeout")
	showVer := fs.Bool("version", false, "Print version and exit")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVer {
		fmt.Fprintf(stdout, "ledesconform %s (%s)\n", version, commit)
		return 0
	}

	var profiles []string
	if strings.TrimSpace(*profileStr) != "" {
		profiles = strings.Split(*profileStr, ",")
	}

	cfg := conformance.Config{
		BaseURL:     *baseURL,
		WebURL:      *webURL,
		APIKey:      *apiKey,
		Profiles:    profiles,
		Filter:      *filter,
		RequireAuth: *requireAuth,
		HTTPClient:  &http.Client{Timeout: 30 * time.Second},
		UserAgent:   fmt.Sprintf("ledesconform/%s", version),
	}

	var rep *conformance.SuiteReport
	var err error
	if *offline {
		rep, err = conformance.RunOffline(cfg)
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), *timeout)
		defer cancel()
		rep, err = conformance.Run(ctx, cfg)
	}
	if err != nil {
		fmt.Fprintf(stderr, "ledesconform error: %v\n", err)
		return 2
	}

	switch strings.ToLower(strings.TrimSpace(*format)) {
	case "json":
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if encErr := enc.Encode(rep); encErr != nil {
			fmt.Fprintf(stderr, "ledesconform encode error: %v\n", encErr)
			return 1
		}
	case "text", "":
		_, _ = io.WriteString(stdout, conformance.FormatText(rep))
	default:
		fmt.Fprintf(stderr, "unsupported --format %q (use text or json)\n", *format)
		return 2
	}

	if rep.Failed > 0 {
		return 1
	}
	return 0
}
