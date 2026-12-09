package scope

import (
	"slices"
	"strings"
	"testing"
)

const billXML = `<?xml version="1.0" encoding="utf-8"?>
<billStatus>
  <bill>
    <number>1215</number>
    <type>HR</type>
    <congress>119</congress>
    <title>Semiconductor Supply Chain Security and Diversification Act of 2025</title>
    <policyArea><name>International Affairs</name></policyArea>
    <subjects>
      <legislativeSubjects>
        <item><name>China</name></item>
        <item><name>Computers and information technology</name></item>
      </legislativeSubjects>
      <policyArea><name>International Affairs</name></policyArea>
    </subjects>
    <textVersions>
      <item><type>Introduced in House</type></item>
    </textVersions>
  </bill>
</billStatus>`

func testRule() *BillRule {
	return &BillRule{
		Version:      "test",
		Congress:     119,
		BillTypes:    []string{"hr", "s"},
		PolicyAreas:  []string{"Science, Technology, Communications"},
		SubjectTerms: []string{"Computers and information technology", "Right of privacy"},
	}
}

func TestParseBillStatus(t *testing.T) {
	b, err := ParseBillStatus(strings.NewReader(billXML))
	if err != nil {
		t.Fatal(err)
	}
	if b.ID() != "119-hr-1215" {
		t.Errorf("ID = %q, want 119-hr-1215", b.ID())
	}
	if b.PolicyArea != "International Affairs" {
		t.Errorf("PolicyArea = %q", b.PolicyArea)
	}
	if want := []string{"China", "Computers and information technology"}; !slices.Equal(b.Subjects, want) {
		t.Errorf("Subjects = %v, want %v", b.Subjects, want)
	}
	if len(b.TextVersions) != 1 || len(b.Laws) != 0 {
		t.Errorf("TextVersions = %d, Laws = %d", len(b.TextVersions), len(b.Laws))
	}
}

func TestParseBillStatusRejectsIncompleteRecords(t *testing.T) {
	if _, err := ParseBillStatus(strings.NewReader(`<billStatus><bill><title>x</title></bill></billStatus>`)); err == nil {
		t.Error("expected an error for a record with no congress, type or number")
	}
	if _, err := ParseBillStatus(strings.NewReader(`not xml`)); err == nil {
		t.Error("expected an error for malformed XML")
	}
}

func TestMatch(t *testing.T) {
	r := testRule()
	tests := []struct {
		name         string
		bill         Bill
		in, byPA     bool
		wantSubjects []string
	}{
		{"policy area", Bill{Congress: 119, Type: "hr", PolicyArea: "Science, Technology, Communications"}, true, true, nil},
		{"subject term only", Bill{Congress: 119, Type: "s", PolicyArea: "Health", Subjects: []string{"Right of privacy", "Medicare"}}, true, false, []string{"Right of privacy"}},
		{"both", Bill{Congress: 119, Type: "hr", PolicyArea: "Science, Technology, Communications", Subjects: []string{"Right of privacy"}}, true, true, []string{"Right of privacy"}},
		{"no subjects yet", Bill{Congress: 119, Type: "hr", PolicyArea: "International Affairs"}, false, false, nil},
		{"unrelated", Bill{Congress: 119, Type: "hr", PolicyArea: "Health", Subjects: []string{"Medicare"}}, false, false, nil},
		{"type not in rule", Bill{Congress: 119, Type: "hres", PolicyArea: "Science, Technology, Communications"}, false, false, nil},
		{"other congress", Bill{Congress: 118, Type: "hr", PolicyArea: "Science, Technology, Communications"}, false, false, nil},
		{"policy area is case sensitive", Bill{Congress: 119, Type: "hr", PolicyArea: "science, technology, communications"}, false, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in, byPA, subjects := r.Match(tt.bill)
			if in != tt.in || byPA != tt.byPA || !slices.Equal(subjects, tt.wantSubjects) {
				t.Errorf("Match = (%v, %v, %v), want (%v, %v, %v)", in, byPA, subjects, tt.in, tt.byPA, tt.wantSubjects)
			}
		})
	}
}

func TestSnapshotCountsAndOrder(t *testing.T) {
	r := testRule()
	s := NewSnapshot(r, "2026-12-08")
	for _, b := range []Bill{
		{Congress: 119, Type: "s", Number: "5", PolicyArea: "Science, Technology, Communications"},
		{Congress: 119, Type: "hr", Number: "10", PolicyArea: "Health", Subjects: []string{"Right of privacy"}, Laws: make([]struct {
			Type string `xml:"type"`
		}, 1)},
		{Congress: 119, Type: "hr", Number: "9", PolicyArea: "Science, Technology, Communications"},
		{Congress: 119, Type: "hr", Number: "11", PolicyArea: "Health"},
	} {
		s.Add(r, b)
	}
	s.Sort(r)

	c := s.Counts
	if c.CongressTotal != 4 || c.InScope != 3 || c.MatchedByPolicyArea != 2 || c.AddedBySubjectTerms != 1 || c.Enacted != 1 {
		t.Errorf("unexpected counts %+v", c)
	}
	if c.CongressWithoutSubjects != 3 {
		t.Errorf("CongressWithoutSubjects = %d, want 3", c.CongressWithoutSubjects)
	}
	var ids []string
	for _, b := range s.Bills {
		ids = append(ids, b.ID)
	}
	// hr before s (rule order), and numeric not lexical: 9 before 10.
	if want := []string{"119-hr-9", "119-hr-10", "119-s-5"}; !slices.Equal(ids, want) {
		t.Errorf("order = %v, want %v", ids, want)
	}
}

func TestOldestDownload(t *testing.T) {
	got := OldestDownload([]SourceFile{{Downloaded: "2026-12-08"}, {Downloaded: "2026-12-01"}, {Downloaded: "2026-12-05"}})
	if got != "2026-12-01" {
		t.Errorf("OldestDownload = %q, want 2026-12-01", got)
	}
	if OldestDownload(nil) != "" {
		t.Error("OldestDownload(nil) should be empty")
	}
}
