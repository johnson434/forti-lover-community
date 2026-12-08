package sizing

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
)

const Source = "https://www.fortinet.com/content/dam/fortinet/assets/data-sheets/Fortinet_Product_Matrix.pdf"

//go:embed matrix.json
var matrix []byte

type Field struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"`
}

type Model struct {
	Name   string         `json:"name"`
	Values map[string]any `json:"values"`
}

type Group struct {
	Fields []Field `json:"fields"`
	Models []Model `json:"models"`
}

func Catalog() map[string]Group {
	var groups map[string]Group
	if err := json.Unmarshal(matrix, &groups); err != nil {
		panic(err)
	}
	return groups
}

func (group Group) Search(query url.Values) ([]Model, error) {
	fields := make(map[string]Field, len(group.Fields))
	for _, field := range group.Fields {
		fields[field.Key] = field
	}
	models := append([]Model{}, group.Models...)
	for key, values := range query {
		if key == "category" {
			continue
		}
		field, ok := fields[key]
		if !ok || len(values) != 1 {
			return nil, fmt.Errorf("잘못된 검색 조건: %s", key)
		}
		value := strings.ToLower(strings.TrimSpace(values[0]))
		if value == "" {
			continue
		}
		var threshold float64
		switch field.Type {
		case "min", "max":
			var err error
			threshold, err = strconv.ParseFloat(value, 64)
			if err != nil || math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 {
				return nil, fmt.Errorf("%s: 0 이상의 숫자를 입력하세요", field.Label)
			}
		case "bool":
			if value != "yes" && value != "no" {
				return nil, fmt.Errorf("%s: yes 또는 no를 입력하세요", field.Label)
			}
		}
		filtered := models[:0]
		for _, model := range models {
			if field.matches(model.Values[key], value, threshold) {
				filtered = append(filtered, model)
			}
		}
		models = filtered
	}
	return models, nil
}

func (field Field) matches(raw any, value string, threshold float64) bool {
	switch field.Type {
	case "min", "max":
		number, ok := raw.(float64)
		return ok && ((field.Type == "min" && number >= threshold) ||
			(field.Type == "max" && number <= threshold))
	case "bool":
		return raw == value
	default:
		name, ok := raw.(string)
		return ok && strings.Contains(strings.ToLower(name), value)
	}
}
