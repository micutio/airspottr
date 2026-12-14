package main

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func TestDecodeDoc8643Desc(t *testing.T) {
	t.Parallel()

	tests := []struct {
		desc       string
		wantClass  string
		wantEngine string
	}{
		{desc: "L2J", wantClass: "LandPlane", wantEngine: "2/Jet"},
		{desc: "H1T", wantClass: "Helicopter", wantEngine: "1/Turboprop/Turboshaft"},
		{desc: "A2P", wantClass: "Amphibian", wantEngine: "2/Piston"},
		{desc: "G1P", wantClass: "Gyrocopter", wantEngine: "1/Piston"},
		{desc: "S1E", wantClass: "SeaPlane", wantEngine: "1/Electric"},
		{desc: "T2T", wantClass: "Tiltrotor", wantEngine: "2/Turboprop/Turboshaft"},
		{desc: "L0-", wantClass: "LandPlane", wantEngine: "0/None"},
		{desc: "L2", wantClass: "", wantEngine: ""},
		{desc: "", wantClass: "", wantEngine: ""},
	}

	for _, testCase := range tests {
		gotClass, gotEngine := decodeDoc8643Desc(testCase.desc)
		if gotClass != testCase.wantClass || gotEngine != testCase.wantEngine {
			t.Errorf(
				"decodeDoc8643Desc(%q) = (%q, %q), want (%q, %q)",
				testCase.desc,
				gotClass,
				gotEngine,
				testCase.wantClass,
				testCase.wantEngine,
			)
		}
	}
}

func TestBuildICAOListCSV(t *testing.T) {
	t.Parallel()

	typesJSON := []byte(`{
		"B738": ["BOEING 737-800", "L2J", "M"],
		"A109": ["AGUSTAWESTLAND AW-109", "H2T", "L"],
		"EMPTY": ["", "L1P", "L"]
	}`)

	file, err := buildICAOListCSV(typesJSON, 2)
	if err != nil {
		t.Fatalf("buildICAOListCSV() error = %v", err)
	}
	if file.rowCount != 2 {
		t.Fatalf("rowCount = %d, want 2", file.rowCount)
	}
	if strings.Contains(string(file.content), "\r\n") {
		t.Fatal("expected LF-only output")
	}

	records, err := csv.NewReader(bytes.NewReader(file.content)).ReadAll()
	if err != nil {
		t.Fatalf("parse output CSV: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("len(records) = %d, want 3 (header + 2 rows)", len(records))
	}
	if len(records[0]) != 4 {
		t.Fatalf("header len = %d, want 4", len(records[0]))
	}
	// Deterministic sort: A109 before B738.
	if records[1][0] != "A109" || records[1][1] != "Helicopter" || records[1][2] != "2/Turboprop/Turboshaft" {
		t.Fatalf("unexpected first row: %#v", records[1])
	}
	if records[2][0] != "B738" ||
		records[2][1] != "LandPlane" ||
		records[2][2] != "2/Jet" ||
		records[2][3] != "BOEING 737-800" {
		t.Fatalf("unexpected second row: %#v", records[2])
	}
}

func TestBuildAirlinesCSV(t *testing.T) {
	t.Parallel()

	operatorsJSON := []byte(`{
		"dlh": ["LUFTHANSA", "GERMANY", "LUFTHANSA"],
		"BAW": ["BRITISH AIRWAYS", "UNITED KINGDOM", "SPEEDBIRD"],
		"AB": ["TOO SHORT", "NOWHERE", "SHORT"],
		"ABCD": ["TOO LONG", "NOWHERE", "LONG"],
		"XYZ": ["", "NOWHERE", "EMPTY"]
	}`)

	file, err := buildAirlinesCSV(operatorsJSON, 2)
	if err != nil {
		t.Fatalf("buildAirlinesCSV() error = %v", err)
	}
	if file.rowCount != 2 {
		t.Fatalf("rowCount = %d, want 2", file.rowCount)
	}

	records, err := csv.NewReader(bytes.NewReader(file.content)).ReadAll()
	if err != nil {
		t.Fatalf("parse output CSV: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("len(records) = %d, want 3", len(records))
	}
	if records[1][0] != "BRITISH AIRWAYS" || records[1][3] != "BAW" {
		t.Fatalf("unexpected first row: %#v", records[1])
	}
	if records[2][0] != "LUFTHANSA" || records[2][3] != "DLH" {
		t.Fatalf("unexpected second row: %#v", records[2])
	}
}
