package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

const (
	icaoListFile = "ICAOList.csv"
	airlinesFile = "Airlines.csv"

	zipTypesEntry     = "types.json"
	zipOperatorsEntry = "operators.json"

	icaoCodeLen       = 3
	descCodeLen       = 3
	telephonyFieldIdx = 2
)

type airlineRow struct {
	company   string
	country   string
	telephony string
	code      string
}

func buildICAOListCSV(typesJSON []byte, minRows int) (generatedFile, error) {
	var raw map[string][]string
	if err := json.Unmarshal(typesJSON, &raw); err != nil {
		return generatedFile{}, fmt.Errorf("unmarshal types.json: %w", err)
	}

	designators := make([]string, 0, len(raw))
	for code := range raw {
		designators = append(designators, code)
	}
	slices.Sort(designators)

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write([]string{
		"Aircraft TypeDesignator",
		"Class",
		"Number+Engine Type",
		"MANUFACTURER, Model",
	}); err != nil {
		return generatedFile{}, fmt.Errorf("write header: %w", err)
	}

	rowCount := 0
	for _, code := range designators {
		fields := raw[code]
		trimmedCode := strings.TrimSpace(code)
		if trimmedCode == "" || len(fields) == 0 {
			continue
		}

		makeModel := strings.TrimSpace(fields[0])
		if makeModel == "" {
			continue
		}

		descCode := ""
		if len(fields) > 1 {
			descCode = strings.TrimSpace(fields[1])
		}
		className, engineSpec := decodeDoc8643Desc(descCode)

		if err := writer.Write([]string{trimmedCode, className, engineSpec, makeModel}); err != nil {
			return generatedFile{}, fmt.Errorf("write row %s: %w", trimmedCode, err)
		}
		rowCount++
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return generatedFile{}, fmt.Errorf("flush csv: %w", err)
	}

	if rowCount < minRows {
		return generatedFile{}, fmt.Errorf("%w: got %d, want at least %d", errTooFewRows, rowCount, minRows)
	}

	return generatedFile{
		name:     icaoListFile,
		content:  buf.Bytes(),
		rowCount: rowCount,
	}, nil
}

func decodeDoc8643Desc(desc string) (string, string) {
	if len(desc) < descCodeLen {
		return "", ""
	}

	className := ""
	switch desc[0] {
	case 'L':
		className = "LandPlane"
	case 'S':
		className = "SeaPlane"
	case 'A':
		className = "Amphibian"
	case 'H':
		className = "Helicopter"
	case 'G':
		className = "Gyrocopter"
	case 'T':
		className = "Tiltrotor"
	}

	engineType := ""
	switch desc[2] {
	case 'P':
		engineType = "Piston"
	case 'T':
		engineType = "Turboprop/Turboshaft"
	case 'J':
		engineType = "Jet"
	case 'E':
		engineType = "Electric"
	case 'R':
		engineType = "Rocket"
	case '-':
		engineType = "None"
	}

	engineSpec := ""
	if desc[1] != 0 && engineType != "" {
		engineSpec = string(desc[1]) + "/" + engineType
	}

	return className, engineSpec
}

func buildAirlinesCSV(operatorsJSON []byte, minRows int) (generatedFile, error) {
	var raw map[string][]string
	if err := json.Unmarshal(operatorsJSON, &raw); err != nil {
		return generatedFile{}, fmt.Errorf("unmarshal operators.json: %w", err)
	}

	rows := make([]airlineRow, 0, len(raw))
	for code, fields := range raw {
		trimmedCode := strings.ToUpper(strings.TrimSpace(code))
		if len(trimmedCode) != icaoCodeLen || len(fields) == 0 {
			continue
		}

		company := strings.TrimSpace(fields[0])
		if company == "" {
			continue
		}

		country := ""
		if len(fields) > 1 {
			country = strings.TrimSpace(fields[1])
		}

		telephony := ""
		if len(fields) > telephonyFieldIdx {
			telephony = strings.TrimSpace(fields[telephonyFieldIdx])
		}

		rows = append(rows, airlineRow{
			company:   company,
			country:   country,
			telephony: telephony,
			code:      trimmedCode,
		})
	}

	slices.SortFunc(rows, func(left, right airlineRow) int {
		if cmp := strings.Compare(left.company, right.company); cmp != 0 {
			return cmp
		}
		return strings.Compare(left.code, right.code)
	})

	if len(rows) < minRows {
		return generatedFile{}, fmt.Errorf("%w: got %d, want at least %d", errTooFewRows, len(rows), minRows)
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write([]string{"Company", "country", "Telephony", "3Ltr"}); err != nil {
		return generatedFile{}, fmt.Errorf("write header: %w", err)
	}

	for _, row := range rows {
		if err := writer.Write([]string{row.company, row.country, row.telephony, row.code}); err != nil {
			return generatedFile{}, fmt.Errorf("write row %s: %w", row.code, err)
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return generatedFile{}, fmt.Errorf("flush csv: %w", err)
	}

	return generatedFile{
		name:     airlinesFile,
		content:  buf.Bytes(),
		rowCount: len(rows),
	}, nil
}
