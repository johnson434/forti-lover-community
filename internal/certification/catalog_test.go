package certification

import "testing"

func TestCatalogSearch(t *testing.T) {
	catalog, err := Parse([]byte(`[
		{"certificationNumber":"R-R-example-1","baseModel":"FG-100F","productName":"FortiGate 100F","derivativeModels":["FG-101F","FG-100F"]},
		{"certificationNumber":"R-R-example-2","baseModel":"FG-101F","derivativeModels":[]}
	]`))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		query string
		want  []MatchKind
	}{
		{" fg-101f ", []MatchKind{DerivativeModel, BaseModel}},
		{"FG-100F", []MatchKind{BaseModel}},
		{"FortiGate 100F", []MatchKind{ProductName}},
		{" fg ", []MatchKind{BaseModel, BaseModel}},
		{"101", []MatchKind{DerivativeModel, BaseModel}},
		{"fortigate", []MatchKind{ProductName}},
		{"unlisted", nil},
		{" ", nil},
	} {
		t.Run(tc.query, func(t *testing.T) {
			matches := catalog.Search(tc.query)
			if len(matches) != len(tc.want) {
				t.Fatalf("got %d matches, want %d", len(matches), len(tc.want))
			}
			for i, want := range tc.want {
				if matches[i].Kind != want || matches[i].Record.CertificationNumber == "" {
					t.Errorf("match %d = %+v, want kind %q with certification number", i, matches[i], want)
				}
			}
		})
	}
}

func TestSnapshotDerivativeModel(t *testing.T) {
	catalog, err := LoadSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	for query, number := range map[string]string{
		"FG-3000G-TAA":  "R-R-Ftn-FG-3001G",
		"FAC-800F-LENC": "R-R-Ftn-FAC-800F",
	} {
		var found bool
		for _, match := range catalog.Search(query) {
			found = found || match.Kind == DerivativeModel && match.Record.CertificationNumber == number
		}
		if !found {
			t.Errorf("%q: missing derivative match for %s", query, number)
		}
	}
}
