package main

import "testing"

func TestGoName(t *testing.T) {
	cases := map[string]string{
		"cad_num":           "CadNum",
		"land_record_type":  "LandRecordType",
		"DOC_DATE":          "DocDate",
		"krsurveyorattdate": "Krsurveyorattdate",
		"_leading":          "Leading",
		"9count":            "Field9count",
	}
	for input, want := range cases {
		if got := goName(input); got != want {
			t.Errorf("goName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestGoType(t *testing.T) {
	cases := map[string]string{
		"str":       "string",
		"float":     "float64",
		"datetime":  "Date",
		"str|float": "FlexFloat",
	}
	for input, want := range cases {
		got, err := goType(input)
		if err != nil || got != want {
			t.Errorf("goType(%q) = (%q, %v), want (%q, nil)", input, got, err, want)
		}
	}
	if _, err := goType("bogus"); err == nil {
		t.Error("expected an error for an unsupported type")
	}
}

func TestJSONTag(t *testing.T) {
	if got := jsonTag(field{Name: "cad_num", Type: "str"}); got != `json:"cad_num,omitempty"` {
		t.Errorf("jsonTag(str) = %q", got)
	}
	if got := jsonTag(field{Name: "reg_date", Type: "datetime"}); got != `json:"reg_date,omitzero"` {
		t.Errorf("jsonTag(datetime) = %q", got)
	}
}
