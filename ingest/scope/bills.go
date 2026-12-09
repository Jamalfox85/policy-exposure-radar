package scope

import (
	"archive/zip"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
)

// BillRule is the parsed scope/bills-rule.json file. A bill is in scope when
// its type is listed and either its policy area or any of its legislative
// subject terms is listed.
type BillRule struct {
	Version      string   `json:"version"`
	ADR          string   `json:"adr"`
	Congress     int      `json:"congress"`
	BillTypes    []string `json:"bill_types"`
	PolicyAreas  []string `json:"policy_areas"`
	SubjectTerms []string `json:"subject_terms"`
}

// LoadBillRule reads and validates a bill rule file.
func LoadBillRule(path string) (*BillRule, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read bill rule: %w", err)
	}
	var r BillRule
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("parse bill rule %s: %w", path, err)
	}
	var errs []error
	if r.Version == "" {
		errs = append(errs, errors.New("version is empty"))
	}
	if r.Congress <= 0 {
		errs = append(errs, errors.New("congress must be positive"))
	}
	if len(r.BillTypes) == 0 {
		errs = append(errs, errors.New("bill_types is empty"))
	}
	if len(r.PolicyAreas) == 0 && len(r.SubjectTerms) == 0 {
		errs = append(errs, errors.New("need at least one policy area or subject term"))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("invalid bill rule %s: %w", path, err)
	}
	return &r, nil
}

// Bill is the subset of a govinfo BILLSTATUS record the rule needs.
type Bill struct {
	Congress     int      `xml:"congress"`
	Type         string   `xml:"type"`
	Number       string   `xml:"number"`
	Title        string   `xml:"title"`
	PolicyArea   string   `xml:"policyArea>name"`
	Subjects     []string `xml:"subjects>legislativeSubjects>item>name"`
	TextVersions []struct {
		Type string `xml:"type"`
	} `xml:"textVersions>item"`
	Laws []struct {
		Type string `xml:"type"`
	} `xml:"laws>item"`
}

// ID is the bill's stable identifier, e.g. "119-hr-1215".
func (b Bill) ID() string {
	return fmt.Sprintf("%d-%s-%s", b.Congress, strings.ToLower(b.Type), b.Number)
}

// ParseBillStatus decodes one BILLSTATUS XML document.
func ParseBillStatus(r io.Reader) (Bill, error) {
	var doc struct {
		Bill Bill `xml:"bill"`
	}
	if err := xml.NewDecoder(r).Decode(&doc); err != nil {
		return Bill{}, fmt.Errorf("decode billstatus: %w", err)
	}
	b := doc.Bill
	b.Type = strings.ToLower(b.Type)
	if b.Type == "" || b.Number == "" || b.Congress == 0 {
		return Bill{}, fmt.Errorf("billstatus missing congress, type or number (got %q %q %d)", b.Type, b.Number, b.Congress)
	}
	return b, nil
}

// Match reports whether a bill is in scope. byPolicyArea is true when the
// policy area matched; subjects lists the matching subject terms, if any.
func (r *BillRule) Match(b Bill) (inScope, byPolicyArea bool, subjects []string) {
	if b.Congress != r.Congress || !slices.Contains(r.BillTypes, b.Type) {
		return false, false, nil
	}
	byPolicyArea = slices.Contains(r.PolicyAreas, b.PolicyArea)
	for _, s := range b.Subjects {
		if slices.Contains(r.SubjectTerms, s) {
			subjects = append(subjects, s)
		}
	}
	slices.Sort(subjects)
	return byPolicyArea || len(subjects) > 0, byPolicyArea, subjects
}

// SourceFile records which bulk file a snapshot was built from.
type SourceFile struct {
	URL        string `json:"url"`
	SHA256     string `json:"sha256"`
	Bytes      int64  `json:"bytes"`
	Downloaded string `json:"downloaded"` // UTC date the file was fetched
}

// ScopedBill is one in-scope bill in the snapshot.
type ScopedBill struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	PolicyArea      string   `json:"policy_area"`
	MatchedSubjects []string `json:"matched_subjects,omitempty"`
	TextVersions    int      `json:"text_versions"`
	Enacted         bool     `json:"enacted"`
}

// Counts summarises a snapshot. CongressTotal and CongressWithoutSubjects
// cover every bill in the Congress, not just those in scope.
type Counts struct {
	CongressTotal           int            `json:"congress_total"`
	CongressWithoutSubjects int            `json:"congress_without_subject_terms"`
	InScope                 int            `json:"in_scope"`
	ByType                  map[string]int `json:"in_scope_by_type"`
	MatchedByPolicyArea     int            `json:"matched_by_policy_area"`
	AddedBySubjectTerms     int            `json:"added_by_subject_terms_only"`
	TextVersions            int            `json:"text_versions"`
	Enacted                 int            `json:"enacted"`
}

// Snapshot is the generated scope/bills-<congress>.json file.
type Snapshot struct {
	RuleVersion  string       `json:"rule_version"`
	Congress     int          `json:"congress"`
	SnapshotDate string       `json:"snapshot_date"`
	Sources      []SourceFile `json:"sources"`
	Counts       Counts       `json:"counts"`
	Bills        []ScopedBill `json:"bills"`
}

// NewSnapshot returns an empty snapshot for a rule. date should be the date
// of the oldest source data, not the date the tool ran (see OldestDownload).
func NewSnapshot(r *BillRule, date string) *Snapshot {
	return &Snapshot{
		RuleVersion:  r.Version,
		Congress:     r.Congress,
		SnapshotDate: date,
		Counts:       Counts{ByType: map[string]int{}},
	}
}

// Add applies the rule to one bill and records it.
func (s *Snapshot) Add(r *BillRule, b Bill) {
	s.Counts.CongressTotal++
	if len(b.Subjects) == 0 {
		s.Counts.CongressWithoutSubjects++
	}
	in, byPA, subjects := r.Match(b)
	if !in {
		return
	}
	s.Counts.InScope++
	s.Counts.ByType[b.Type]++
	if byPA {
		s.Counts.MatchedByPolicyArea++
	} else {
		s.Counts.AddedBySubjectTerms++
	}
	s.Counts.TextVersions += len(b.TextVersions)
	enacted := len(b.Laws) > 0
	if enacted {
		s.Counts.Enacted++
	}
	s.Bills = append(s.Bills, ScopedBill{
		ID:              b.ID(),
		Title:           b.Title,
		PolicyArea:      b.PolicyArea,
		MatchedSubjects: subjects,
		TextVersions:    len(b.TextVersions),
		Enacted:         enacted,
	})
}

// AddZip applies the rule to every BILLSTATUS XML file in a bulk ZIP.
func (s *Snapshot) AddZip(r *BillRule, path string) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = zr.Close() }()
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		b, err := parseZipEntry(f)
		if err != nil {
			return fmt.Errorf("%s: %s: %w", path, f.Name, err)
		}
		s.Add(r, b)
	}
	return nil
}

func parseZipEntry(f *zip.File) (Bill, error) {
	rc, err := f.Open()
	if err != nil {
		return Bill{}, err
	}
	defer func() { _ = rc.Close() }()
	return ParseBillStatus(rc)
}

// Sort orders bills by the rule's bill-type order, then by number, so the
// generated file is stable and diffable between runs.
func (s *Snapshot) Sort(r *BillRule) {
	slices.SortFunc(s.Bills, func(a, b ScopedBill) int {
		at, an := splitID(a.ID)
		bt, bn := splitID(b.ID)
		if c := slices.Index(r.BillTypes, at) - slices.Index(r.BillTypes, bt); c != 0 {
			return c
		}
		return an - bn
	})
}

func splitID(id string) (billType string, number int) {
	parts := strings.Split(id, "-")
	if len(parts) != 3 {
		return id, 0
	}
	n, _ := strconv.Atoi(parts[2])
	return parts[1], n
}

// OldestDownload returns the earliest download date among the sources, which
// is the honest "as of" date for a snapshot built from cached files.
func OldestDownload(sources []SourceFile) string {
	oldest := ""
	for _, src := range sources {
		if oldest == "" || src.Downloaded < oldest {
			oldest = src.Downloaded
		}
	}
	return oldest
}
