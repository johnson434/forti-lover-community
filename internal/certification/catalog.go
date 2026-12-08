// Package certification searches records exported by the National Radio Research Agency.
package certification

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed fortinet-certifications.json
var snapshot []byte

type Record struct {
	SourceFile           string   `json:"sourceFile"`
	SourceRow            int      `json:"sourceRow"`
	Applicant            string   `json:"applicant"`
	ProductName          string   `json:"productName"`
	BaseModel            string   `json:"baseModel"`
	ManufacturingCountry string   `json:"manufacturingCountry"`
	CertificationDate    string   `json:"certificationDate"`
	CertificationStatus  string   `json:"certificationStatus"`
	CertificationNumber  string   `json:"certificationNumber"`
	Manufacturer         string   `json:"manufacturer"`
	DerivativeModels     []string `json:"derivativeModels"`
}

type MatchKind string

const (
	BaseModel       MatchKind = "baseModel"
	DerivativeModel MatchKind = "derivativeModel"
	ProductName     MatchKind = "productName"
)

type Match struct {
	Record             Record    `json:"record"`
	Kind               MatchKind `json:"matchKind"`
	MatchedDerivatives []string  `json:"matchedDerivatives,omitempty"`
}

type Catalog []Record

// LoadSnapshot loads the bundled export. Parse can load a refreshed export.
func LoadSnapshot() (Catalog, error) {
	return Parse(snapshot)
}

func Parse(data []byte) (Catalog, error) {
	var catalog Catalog
	err := json.Unmarshal(data, &catalog)
	return catalog, err
}

// Search returns all records with a product or model name containing the query.
// It ignores letter case and surrounding whitespace.
func (catalog Catalog) Search(query string) []Match {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}

	var matches []Match
	for _, record := range catalog {
		if kind := record.match(query); kind != "" {
			match := Match{Record: record, Kind: kind}
			for _, model := range record.DerivativeModels {
				if strings.Contains(strings.ToLower(model), strings.ToLower(query)) {
					match.MatchedDerivatives = append(match.MatchedDerivatives, model)
				}
			}
			matches = append(matches, match)
		}
	}
	return matches
}

func (record Record) match(query string) MatchKind {
	if kind := record.matchNames(query, strings.EqualFold); kind != "" {
		return kind
	}
	lowerQuery := strings.ToLower(query)
	return record.matchNames(lowerQuery, func(query, name string) bool {
		return strings.Contains(strings.ToLower(name), query)
	})
}

func (record Record) matchNames(query string, matches func(string, string) bool) MatchKind {
	if matches(query, strings.TrimSpace(record.BaseModel)) {
		return BaseModel
	}
	for _, model := range record.DerivativeModels {
		if matches(query, strings.TrimSpace(model)) {
			return DerivativeModel
		}
	}
	if matches(query, strings.TrimSpace(record.ProductName)) {
		return ProductName
	}
	return ""
}

// Category infers a product group from the base model prefix.
func (record Record) Category() string {
	prefix, _, _ := strings.Cut(strings.ToUpper(strings.TrimSpace(record.BaseModel)), "-")
	switch prefix {
	case "FG", "FGR", "FWF", "FORTIWIFI 40F", "FORTIWIFI 61F":
		return "방화벽"
	case "FS", "FSR":
		return "스위치"
	case "FAP":
		return "무선 AP"
	case "FAZ", "FMG":
		return "관리·분석"
	default:
		return "기타"
	}
}
