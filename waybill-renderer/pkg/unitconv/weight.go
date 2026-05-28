package unitconv

import (
	"math"
	"strconv"
	"strings"
)

type WeightUnit string

const (
	UnitKilogram WeightUnit = "kg"
	UnitPound    WeightUnit = "lb"
)

type CountryWeightRule struct {
	CountryCode  string
	CountryName  string
	TargetUnit   WeightUnit
	DisplayLabel string
}

var countryWeightRules = map[string]CountryWeightRule{
	"us":       {"us", "美国", UnitPound, "LB"},
	"usa":      {"usa", "美国", UnitPound, "LB"},
	"ca":       {"ca", "加拿大", UnitPound, "LB"},
	"canada":   {"canada", "加拿大", UnitPound, "LB"},
	"gb":       {"gb", "英国", UnitPound, "LB"},
	"uk":       {"uk", "英国", UnitPound, "LB"},
	"america":  {"america", "美国", UnitPound, "LB"},
	"united states": {"united states", "美国", UnitPound, "LB"},
}

const kgToPoundRate = 2.20462262185

type WeightConversionResult struct {
	OriginalWeight  float64
	OriginalUnit    WeightUnit
	ConvertedWeight float64
	TargetUnit      WeightUnit
	DisplayLabel    string
	DisplayWeight   string
	Converted       bool
}

func KilogramToPound(kg float64) float64 {
	return kg * kgToPoundRate
}

func PoundToKilogram(lb float64) float64 {
	return lb / kgToPoundRate
}

func RoundWeight(weight float64, decimals int) float64 {
	shift := math.Pow(10, float64(decimals))
	return math.Round(weight*shift) / shift
}

func FormatWeight(weight float64) string {
	rounded := RoundWeight(weight, 2)
	if rounded == float64(int64(rounded)) {
		return strconv.FormatInt(int64(rounded), 10)
	}
	return strconv.FormatFloat(rounded, 'f', 2, 64)
}

func GetCountryRule(country string) (CountryWeightRule, bool) {
	if country == "" {
		return CountryWeightRule{}, false
	}

	normalized := strings.ToLower(strings.TrimSpace(country))

	if rule, ok := countryWeightRules[normalized]; ok {
		return rule, true
	}

	for code, rule := range countryWeightRules {
		if strings.Contains(normalized, code) || strings.Contains(code, normalized) {
			return rule, true
		}
	}

	return CountryWeightRule{}, false
}

func ConvertWeightForCountry(weight float64, fromUnit WeightUnit, country string) WeightConversionResult {
	result := WeightConversionResult{
		OriginalWeight: weight,
		OriginalUnit:   fromUnit,
		Converted:      false,
	}

	rule, found := GetCountryRule(country)
	if !found {
		result.TargetUnit = fromUnit
		result.ConvertedWeight = weight
		if fromUnit == UnitPound {
			result.DisplayLabel = "LB"
		} else {
			result.DisplayLabel = "kg"
		}
		result.DisplayWeight = FormatWeight(weight)
		return result
	}

	result.TargetUnit = rule.TargetUnit
	result.DisplayLabel = rule.DisplayLabel

	if fromUnit == rule.TargetUnit {
		result.ConvertedWeight = weight
		result.DisplayWeight = FormatWeight(weight)
		return result
	}

	var converted float64
	if fromUnit == UnitKilogram && rule.TargetUnit == UnitPound {
		converted = KilogramToPound(weight)
	} else if fromUnit == UnitPound && rule.TargetUnit == UnitKilogram {
		converted = PoundToKilogram(weight)
	} else {
		converted = weight
	}

	result.ConvertedWeight = RoundWeight(converted, 2)
	result.DisplayWeight = FormatWeight(result.ConvertedWeight)
	result.Converted = true

	return result
}
