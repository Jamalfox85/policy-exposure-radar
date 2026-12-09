// Package scope loads the v1 scope files (the company universe and the bill
// rule) and checks or rebuilds them against their public sources.
// The scope itself is defined in docs/adr/0002-v1-scope.md.
package scope

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
)

// SICRange is an inclusive range of SEC Standard Industrial Classification codes.
type SICRange struct {
	From  int    `json:"from"`
	To    int    `json:"to"`
	Label string `json:"label"`
}

// CompanyRule is the rule a company must pass to be in the universe.
type CompanyRule struct {
	Description  string     `json:"description"`
	RequiredForm string     `json:"required_form"`
	MinTenKs     int        `json:"min_10k_filings"`
	SICAllowlist []SICRange `json:"sic_allowlist"`
}

// Basis says why a company is in the universe.
const (
	BasisSIC       = "sic"       // its SIC code is in the allow-list
	BasisException = "exception" // named exception: SIC code is stale or misleading
)

// Company is one entry in the universe. CIK is the stable key; tickers change.
type Company struct {
	CIK    string `json:"cik"`
	Ticker string `json:"ticker"`
	Name   string `json:"name"`
	SIC    int    `json:"sic"`
	Group  string `json:"group"`
	Basis  string `json:"basis"`
	Reason string `json:"reason"`
}

// Excluded records a company considered and left out, with the reason.
type Excluded struct {
	CIK    string `json:"cik"`
	Ticker string `json:"ticker"`
	Reason string `json:"reason"`
}

// Universe is the parsed scope/companies.json file.
type Universe struct {
	Version      string      `json:"version"`
	SnapshotDate string      `json:"snapshot_date"`
	ADR          string      `json:"adr"`
	Rule         CompanyRule `json:"rule"`
	Companies    []Company   `json:"companies"`
	Excluded     []Excluded  `json:"excluded"`
}

var cikPattern = regexp.MustCompile(`^\d{10}$`)

// LoadUniverse reads and statically validates a universe file.
func LoadUniverse(path string) (*Universe, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read universe: %w", err)
	}
	var u Universe
	if err := json.Unmarshal(raw, &u); err != nil {
		return nil, fmt.Errorf("parse universe %s: %w", path, err)
	}
	if err := u.Validate(); err != nil {
		return nil, fmt.Errorf("invalid universe %s: %w", path, err)
	}
	return &u, nil
}

// AllowsSIC reports whether sic is inside the rule's allow-list.
func (u *Universe) AllowsSIC(sic int) bool {
	for _, r := range u.Rule.SICAllowlist {
		if sic >= r.From && sic <= r.To {
			return true
		}
	}
	return false
}

// Validate checks the file for internal consistency without any network calls.
func (u *Universe) Validate() error {
	var errs []error
	if u.Version == "" {
		errs = append(errs, errors.New("version is empty"))
	}
	if u.Rule.MinTenKs < 1 {
		errs = append(errs, errors.New("rule.min_10k_filings must be at least 1"))
	}
	seenCIK := map[string]bool{}
	seenTicker := map[string]bool{}
	for _, c := range u.Companies {
		id := c.Ticker
		if !cikPattern.MatchString(c.CIK) {
			errs = append(errs, fmt.Errorf("%s: cik %q is not 10 digits", id, c.CIK))
		}
		if seenCIK[c.CIK] {
			errs = append(errs, fmt.Errorf("%s: duplicate cik %s", id, c.CIK))
		}
		if seenTicker[c.Ticker] {
			errs = append(errs, fmt.Errorf("duplicate ticker %s", c.Ticker))
		}
		seenCIK[c.CIK], seenTicker[c.Ticker] = true, true
		if c.Name == "" || c.Group == "" || c.Reason == "" {
			errs = append(errs, fmt.Errorf("%s: name, group and reason are required", id))
		}
		switch c.Basis {
		case BasisSIC:
			if !u.AllowsSIC(c.SIC) {
				errs = append(errs, fmt.Errorf("%s: basis is sic but SIC %d is not in the allow-list", id, c.SIC))
			}
		case BasisException:
			if u.AllowsSIC(c.SIC) {
				errs = append(errs, fmt.Errorf("%s: listed as an exception but SIC %d is in the allow-list", id, c.SIC))
			}
		default:
			errs = append(errs, fmt.Errorf("%s: basis %q must be %q or %q", id, c.Basis, BasisSIC, BasisException))
		}
	}
	for _, x := range u.Excluded {
		if seenCIK[x.CIK] {
			errs = append(errs, fmt.Errorf("%s: both included and excluded", x.Ticker))
		}
	}
	return errors.Join(errs...)
}

// Submission is the subset of EDGAR's submissions JSON
// (data.sec.gov/submissions/CIK##########.json) the universe check needs.
type Submission struct {
	Name    string   `json:"name"`
	SIC     string   `json:"sic"`
	Tickers []string `json:"tickers"`
	Filings struct {
		Recent struct {
			Form []string `json:"form"`
		} `json:"recent"`
	} `json:"filings"`
}

// CheckCompany compares a universe entry with its live EDGAR submission and
// returns every difference. Only the inline "recent" filings are counted, so a
// company with a long history can show fewer 10-Ks than it has filed; that's
// fine for a minimum-count check.
func (u *Universe) CheckCompany(c Company, s Submission) []string {
	var problems []string
	if s.Name != c.Name {
		problems = append(problems, fmt.Sprintf("name: recorded %q, EDGAR %q", c.Name, s.Name))
	}
	sic, err := strconv.Atoi(s.SIC)
	switch {
	case err != nil:
		problems = append(problems, fmt.Sprintf("sic: EDGAR value %q is not a number", s.SIC))
	case sic != c.SIC:
		problems = append(problems, fmt.Sprintf("sic: recorded %d, EDGAR %d", c.SIC, sic))
	}
	if !contains(s.Tickers, c.Ticker) {
		problems = append(problems, fmt.Sprintf("ticker: %s not in EDGAR tickers %v", c.Ticker, s.Tickers))
	}
	form := u.Rule.RequiredForm
	n := 0
	for _, f := range s.Filings.Recent.Form {
		if f == form {
			n++
		}
	}
	if n < u.Rule.MinTenKs {
		problems = append(problems, fmt.Sprintf("filings: %d %s in recent filings, need %d", n, form, u.Rule.MinTenKs))
	}
	return problems
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
