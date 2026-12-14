package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

const (
	milOperatorFile = "MilICAOOperatorLookUp.csv"
	hexRangeFile    = "ICAOHexRange.csv"
	regPrefixFile   = "RegPrefixList.csv"

	milHeaderCols       = 2
	hexRangeMinCols     = 3
	regPrefixHeaderCols = 3
	regCommentColIdx    = 2
	hexBase             = 16
	hexBitSize          = 64
)

var (
	errInvalidHeader   = errors.New("unexpected CSV header column count")
	errInvalidHexRange = errors.New("invalid hex range row")
)

func normalizeRegPrefixHeader(headers []string) []string {
	normalized := slices.Clone(headers)
	if len(normalized) == regPrefixHeaderCols {
		if strings.EqualFold(normalized[0], "country") {
			normalized[0] = "country"
		}
		if strings.TrimSpace(normalized[regCommentColIdx]) == "" {
			normalized[regCommentColIdx] = "comment"
		}
	}
	return normalized
}

func normalizeHeaderCSV(
	fileName string,
	raw []byte,
	expectedCols int,
	minRows int,
	transformHeader func([]string) []string,
) (generatedFile, error) {
	normalized := normalizeLF(raw)
	reader := csv.NewReader(bytes.NewReader(normalized))

	headers, err := reader.Read()
	if err != nil {
		return generatedFile{}, fmt.Errorf("read header: %w", err)
	}
	if len(headers) != expectedCols {
		return generatedFile{}, fmt.Errorf("%w: got %d, want %d", errInvalidHeader, len(headers), expectedCols)
	}

	if transformHeader != nil {
		headers = transformHeader(headers)
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if writeErr := writer.Write(headers); writeErr != nil {
		return generatedFile{}, fmt.Errorf("write header: %w", writeErr)
	}

	rowCount := 0
	for {
		record, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return generatedFile{}, fmt.Errorf("read row %d: %w", rowCount+1, readErr)
		}
		if writeErr := writer.Write(record); writeErr != nil {
			return generatedFile{}, fmt.Errorf("write row %d: %w", rowCount+1, writeErr)
		}
		rowCount++
	}

	writer.Flush()
	if flushErr := writer.Error(); flushErr != nil {
		return generatedFile{}, fmt.Errorf("flush csv: %w", flushErr)
	}

	if rowCount < minRows {
		return generatedFile{}, fmt.Errorf("%w: got %d, want at least %d", errTooFewRows, rowCount, minRows)
	}

	return generatedFile{
		name:     fileName,
		content:  buf.Bytes(),
		rowCount: rowCount,
	}, nil
}

func validateHexRangeCSV(raw []byte, minRows int) (generatedFile, error) {
	normalized := normalizeLF(raw)
	reader := csv.NewReader(bytes.NewReader(normalized))

	rowCount := 0
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return generatedFile{}, fmt.Errorf("read row %d: %w", rowCount+1, err)
		}
		if len(record) < hexRangeMinCols {
			return generatedFile{}, fmt.Errorf("%w at row %d: got %d cols", errInvalidHexRange, rowCount+1, len(record))
		}

		lower, lowerErr := strconv.ParseInt(strings.TrimSpace(record[0]), hexBase, hexBitSize)
		if lowerErr != nil {
			return generatedFile{}, fmt.Errorf("%w at row %d lower bound: %w", errInvalidHexRange, rowCount+1, lowerErr)
		}
		upper, upperErr := strconv.ParseInt(strings.TrimSpace(record[1]), hexBase, hexBitSize)
		if upperErr != nil {
			return generatedFile{}, fmt.Errorf("%w at row %d upper bound: %w", errInvalidHexRange, rowCount+1, upperErr)
		}
		if lower > upper {
			return generatedFile{}, fmt.Errorf("%w at row %d: lower > upper", errInvalidHexRange, rowCount+1)
		}
		rowCount++
	}

	if rowCount < minRows {
		return generatedFile{}, fmt.Errorf("%w: got %d, want at least %d", errTooFewRows, rowCount, minRows)
	}

	return generatedFile{
		name:     hexRangeFile,
		content:  normalized,
		rowCount: rowCount,
	}, nil
}

func normalizeLF(data []byte) []byte {
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
}
