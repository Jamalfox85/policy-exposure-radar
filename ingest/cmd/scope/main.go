// Command scope rebuilds and checks the v1 scope files (docs/adr/0002-v1-scope.md).
//
//	scope bills      download govinfo BILLSTATUS bulk files and write the in-scope bill snapshot
//	scope companies  check every company in the universe against live EDGAR data
//
// Run it through Task (task scope:bills, task scope:companies) so .env is loaded.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Jamalfox85/policy-exposure-radar/ingest/scope"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: scope <bills|companies> [flags]")
		os.Exit(2)
	}
	ctx := context.Background()
	var err error
	switch os.Args[1] {
	case "bills":
		err = runBills(ctx, log, os.Args[2:])
	case "companies":
		err = runCompanies(ctx, log, os.Args[2:])
	default:
		err = fmt.Errorf("unknown subcommand %q", os.Args[1])
	}
	if err != nil {
		log.Error("scope failed", "err", err)
		os.Exit(1)
	}
}

// ---------- bills ----------

const govinfoBulk = "https://www.govinfo.gov/bulkdata/BILLSTATUS/%d/%s/BILLSTATUS-%d-%s.zip"

func runBills(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("bills", flag.ExitOnError)
	rulePath := fs.String("rule", "scope/bills-rule.json", "bill rule file")
	outDir := fs.String("out-dir", "scope", "where to write bills-<congress>.json")
	cacheDir := fs.String("cache", ".cache/scope", "where to keep downloaded bulk ZIPs")
	refresh := fs.Bool("refresh", false, "download bulk files even if cached")
	_ = fs.Parse(args)

	rule, err := scope.LoadBillRule(*rulePath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*cacheDir, 0o755); err != nil {
		return err
	}

	client := &http.Client{Timeout: 10 * time.Minute}
	snap := scope.NewSnapshot(rule, "")
	for _, t := range rule.BillTypes {
		url := fmt.Sprintf(govinfoBulk, rule.Congress, t, rule.Congress, t)
		path := filepath.Join(*cacheDir, filepath.Base(url))
		if *refresh || !exists(path) {
			log.Info("downloading", "url", url)
			if err := download(ctx, client, url, path, nil); err != nil {
				return err
			}
		}
		src, err := describe(url, path)
		if err != nil {
			return err
		}
		snap.Sources = append(snap.Sources, src)
		if err := snap.AddZip(rule, path); err != nil {
			return err
		}
	}
	snap.Sort(rule)
	// Cached files can be days old, so date the snapshot by its data, not by today.
	snap.SnapshotDate = scope.OldestDownload(snap.Sources)

	out := filepath.Join(*outDir, fmt.Sprintf("bills-%d.json", rule.Congress))
	if err := writeJSON(out, snap); err != nil {
		return err
	}
	c := snap.Counts
	log.Info("wrote bill snapshot", "path", out, "in_scope", c.InScope,
		"by_policy_area", c.MatchedByPolicyArea, "by_subject_terms_only", c.AddedBySubjectTerms,
		"congress_total", c.CongressTotal, "without_subject_terms", c.CongressWithoutSubjects,
		"text_versions", c.TextVersions, "enacted", c.Enacted)
	return nil
}

// ---------- companies ----------

const edgarSubmissions = "https://data.sec.gov/submissions/CIK%s.json"

// edgarInterval keeps requests well under EDGAR's 10 requests/second limit.
const edgarInterval = 150 * time.Millisecond

func runCompanies(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("companies", flag.ExitOnError)
	path := fs.String("universe", "scope/companies.json", "company universe file")
	_ = fs.Parse(args)

	ua := os.Getenv("SEC_USER_AGENT")
	if ua == "" {
		return errors.New("SEC_USER_AGENT is not set (EDGAR requires a declared User-Agent with a contact email)")
	}
	u, err := scope.LoadUniverse(*path)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 30 * time.Second}
	tick := time.NewTicker(edgarInterval)
	defer tick.Stop()

	failed := 0
	for _, c := range u.Companies {
		<-tick.C
		var s scope.Submission
		if err := getJSON(ctx, client, fmt.Sprintf(edgarSubmissions, c.CIK), ua, &s); err != nil {
			return fmt.Errorf("%s: %w", c.Ticker, err)
		}
		problems := u.CheckCompany(c, s)
		if len(problems) > 0 {
			failed++
			for _, p := range problems {
				log.Warn("company drift", "ticker", c.Ticker, "cik", c.CIK, "problem", p)
			}
		}
	}
	log.Info("checked universe", "version", u.Version, "companies", len(u.Companies), "with_drift", failed)
	if failed > 0 {
		return fmt.Errorf("%d companies no longer match the universe file; update it or the ADR", failed)
	}
	return nil
}

// ---------- HTTP helpers ----------

// do sends a GET with up to three attempts, backing off on 429, 5xx and
// network errors. The caller must close the body of a non-nil response.
func do(ctx context.Context, client *http.Client, url string, header http.Header) (*http.Response, error) {
	var lastErr error
	for attempt := range 3 {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(1<<attempt) * time.Second):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		for k, v := range header {
			req.Header[k] = v
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode == http.StatusOK {
			return resp, nil
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		lastErr = fmt.Errorf("GET %s: %s", url, resp.Status)
		if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
			return nil, lastErr
		}
	}
	return nil, lastErr
}

func getJSON(ctx context.Context, client *http.Client, url, ua string, v any) error {
	resp, err := do(ctx, client, url, http.Header{"User-Agent": {ua}})
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("decode %s: %w", url, err)
	}
	return nil
}

// download writes url to path via a temp file, so an interrupted download
// never leaves a partial ZIP that a later run would trust.
func download(ctx context.Context, client *http.Client, url, path string, header http.Header) error {
	resp, err := do(ctx, client, url, header)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		return fmt.Errorf("download %s: %w", url, err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func describe(url, path string) (scope.SourceFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return scope.SourceFile{}, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return scope.SourceFile{}, err
	}
	info, err := f.Stat()
	if err != nil {
		return scope.SourceFile{}, err
	}
	return scope.SourceFile{
		URL:        url,
		SHA256:     hex.EncodeToString(h.Sum(nil)),
		Bytes:      n,
		Downloaded: info.ModTime().UTC().Format(time.DateOnly),
	}, nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
