package scope

import "testing"

func testUniverse() *Universe {
	return &Universe{
		Version: "test",
		Rule: CompanyRule{
			RequiredForm: "10-K",
			MinTenKs:     2,
			SICAllowlist: []SICRange{{From: 3674, To: 3674}, {From: 7370, To: 7374}},
		},
		Companies: []Company{
			{CIK: "0001045810", Ticker: "NVDA", Name: "NVIDIA CORP", SIC: 3674, Group: "semiconductors", Basis: BasisSIC, Reason: "r"},
			{CIK: "0001018724", Ticker: "AMZN", Name: "AMAZON COM INC", SIC: 5961, Group: "internet_platforms", Basis: BasisException, Reason: "r"},
		},
	}
}

func TestUniverseValidate(t *testing.T) {
	if err := testUniverse().Validate(); err != nil {
		t.Fatalf("valid universe rejected: %v", err)
	}

	cases := map[string]func(u *Universe){
		"short cik":                    func(u *Universe) { u.Companies[0].CIK = "1045810" },
		"duplicate cik":                func(u *Universe) { u.Companies[1].CIK = u.Companies[0].CIK },
		"duplicate ticker":             func(u *Universe) { u.Companies[1].Ticker = "NVDA" },
		"sic basis outside allow-list": func(u *Universe) { u.Companies[0].SIC = 3711 },
		"needless exception":           func(u *Universe) { u.Companies[1].SIC = 7372 },
		"unknown basis":                func(u *Universe) { u.Companies[0].Basis = "vibes" },
		"missing reason":               func(u *Universe) { u.Companies[0].Reason = "" },
		"included and excluded": func(u *Universe) {
			u.Excluded = []Excluded{{CIK: "0001045810", Ticker: "NVDA", Reason: "r"}}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			u := testUniverse()
			mutate(u)
			if err := u.Validate(); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}

func submission(name, sic string, tickers []string, forms ...string) Submission {
	var s Submission
	s.Name, s.SIC, s.Tickers = name, sic, tickers
	s.Filings.Recent.Form = forms
	return s
}

func TestCheckCompany(t *testing.T) {
	u := testUniverse()
	nvda := u.Companies[0]

	ok := submission("NVIDIA CORP", "3674", []string{"NVDA"}, "10-Q", "10-K", "8-K", "10-K")
	if p := u.CheckCompany(nvda, ok); len(p) != 0 {
		t.Errorf("matching submission reported problems: %v", p)
	}

	// Ticker change (FB -> META style), SIC reclassification, and too few
	// 10-Ks (a 10-K/A doesn't count) must all be reported.
	drift := submission("NVIDIA CORP", "3672", []string{"NVDQ"}, "10-K", "10-K/A")
	p := u.CheckCompany(nvda, drift)
	if len(p) != 3 {
		t.Errorf("want 3 problems (sic, ticker, filings), got %d: %v", len(p), p)
	}

	if p := u.CheckCompany(nvda, submission("NVIDIA CORP", "", []string{"NVDA"}, "10-K", "10-K")); len(p) != 1 {
		t.Errorf("non-numeric SIC should be one problem, got %v", p)
	}
}
