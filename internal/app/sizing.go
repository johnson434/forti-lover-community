package app

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/johnson434/forti-lover-community/internal/sizing"
)

type sizingPage struct {
	Basic, Advanced []sizingField
	AdvancedOpen    bool
	Detail          *sizing.Model
	Category        string
	Group           sizing.Group
	Models          []sizing.Model
	Inputs          map[string]string
	Error           string
	Source          string
}

func sizingRoutes(mux *http.ServeMux) {
	group := sizing.Catalog()["FortiGate"]
	handle := func(api bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			query, err := url.ParseQuery(r.URL.RawQuery)
			category := query.Get("category")
			if category == "" {
				category = "FortiGate"
			}
			data := sizingPage{Category: category, Group: group, Source: sizing.Source}
			data.Inputs = make(map[string]string)
			for key := range query {
				data.Inputs[key] = strings.TrimSpace(query.Get(key))
			}
			if err != nil || len(query["category"]) > 1 || category != "FortiGate" {
				data.Error = "유효한 제품군과 검색 조건을 입력하세요."
			} else {
				data.Models, err = group.Search(query)
				if err != nil {
					data.Error = err.Error()
				}
			}
			if api {
				w.Header().Set("Content-Type", "application/json")
				if data.Error != "" {
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]string{"error": data.Error})
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"category": category, "source": data.Source, "fields": group.Fields, "models": data.Models,
				})
				return
			}
			for _, field := range group.Fields {
				input := sizingInput(field, data.Inputs[field.Key])
				switch field.Key {
				case "firewall_1518", "firewall_64", "threat_protection_throughput_ent_mix", "concurrent_sessions", "new_sessions_sec":
					data.Basic = append(data.Basic, input)
				default:
					data.Advanced = append(data.Advanced, input)
					data.AdvancedOpen = data.AdvancedOpen || strings.TrimSpace(input.Value) != ""
				}
			}
			render(w, r, page{Title: "장비 사이징", View: "sizing", Sizing: data})
		}
	}
	mux.HandleFunc("GET /tools/sizing", handle(false))
	mux.HandleFunc("GET /api/v1/sizing", handle(true))
	mux.HandleFunc("GET /tools/sizing/model", func(w http.ResponseWriter, r *http.Request) {
		for _, model := range group.Models {
			if model.Name == r.URL.Query().Get("name") {
				render(w, r, page{Title: model.Name, View: "sizing", Sizing: sizingPage{Group: group, Detail: &model, Source: sizing.Source}})
				return
			}
		}
		http.NotFound(w, r)
	})
}

type sizingField struct {
	sizing.Field
	Value, Example, Hint, Step string
}

func sizingInput(field sizing.Field, value string) sizingField {
	input := sizingField{Field: field, Value: value}
	switch {
	case field.Type == "bool":
		input.Hint = "예 또는 아니요를 선택하세요. 전체는 전원 조건을 적용하지 않습니다."
	case field.Type == "text":
		input.Example = map[string]string{"interfaces": "10GE", "power": "Dual", "form_factor": "1 RU", "variants": "DC"}[field.Key]
		input.Hint = "예시처럼 찾으려는 표기 일부를 입력하세요. 대소문자는 구분하지 않습니다."
	case field.Type == "max":
		input.Step, input.Example = "any", "3.5"
		input.Hint = "허용할 최대 지연을 µs로 입력하세요. 소수 가능. 예: 3.5 → 3.5 µs 이하."
	case strings.Contains(field.Label, "Gbps"):
		input.Step, input.Example = "any", "0.5"
		input.Hint = "필요한 최소 처리량을 Gbps로 입력하세요. 소수 가능. 예: 500 Mbps → 0.5."
	case field.Key == "storage":
		input.Step, input.Example = "any", "480"
		input.Hint = "필요한 최소 디스크 용량을 GB로 입력하세요. 소수 가능. 예: 1.92 TB → 1920."
	default:
		input.Step, input.Example = "1", "100"
		if field.Key == "concurrent_sessions" {
			input.Example = "100000"
		}
		input.Hint = "필요한 최소 개수를 정수로 입력하세요. 쉼표와 단위는 생략합니다."
	}
	return input
}

func formatSizingValue(value any) any {
	number, ok := value.(float64)
	if !ok {
		return value
	}
	whole, fraction, decimal := strings.Cut(strconv.FormatFloat(number, 'f', -1, 64), ".")
	var formatted strings.Builder
	for i, digit := range whole {
		if i > 0 && digit != '-' && whole[i-1] != '-' && (len(whole)-i)%3 == 0 {
			formatted.WriteByte(',')
		}
		formatted.WriteRune(digit)
	}
	if decimal {
		formatted.WriteByte('.')
		formatted.WriteString(fraction)
	}
	return formatted.String()
}
