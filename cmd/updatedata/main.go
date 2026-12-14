package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultOutDir           = "data"
	defaultTimeout          = 60 * time.Second
	defaultMictronicsZipURL = "https://raw.githubusercontent.com/Mictronics/aircraft-database/main/indexedDB.zip"
	defaultRikgaleBaseURL   = "https://raw.githubusercontent.com/rikgale/ICAOList/main"

	minICAOListRows    = 1000
	minAirlinesRows    = 3000
	minMilOperatorRows = 50
	minHexRangeRows    = 100
	minRegPrefixRows   = 150

	exitFailure = 1
	exitUsage   = 2

	dirPerm  = 0o750
	filePerm = 0o600
)

var errTooFewRows = errors.New("row count below minimum threshold")

type thresholds struct {
	icaoList    int
	airlines    int
	milOperator int
	hexRange    int
	regPrefix   int
}

type config struct {
	outDir           string
	timeout          time.Duration
	mictronicsZipURL string
	rikgaleBaseURL   string
	minRows          thresholds
}

type generatedFile struct {
	name     string
	content  []byte
	rowCount int
}

func defaultThresholds() thresholds {
	return thresholds{
		icaoList:    minICAOListRows,
		airlines:    minAirlinesRows,
		milOperator: minMilOperatorRows,
		hexRange:    minHexRangeRows,
		regPrefix:   minRegPrefixRows,
	}
}

func parseFlags(args []string) (config, error) {
	flagSet := flag.NewFlagSet("updatedata", flag.ContinueOnError)

	outDir := flagSet.String("out", defaultOutDir, "output directory for CSV datasets")
	timeout := flagSet.Duration("timeout", defaultTimeout, "HTTP request timeout")
	mictronicsURL := flagSet.String(
		"mictronics-url",
		defaultMictronicsZipURL,
		"URL for Mictronics indexedDB.zip",
	)
	rikgaleURL := flagSet.String(
		"rikgale-url",
		defaultRikgaleBaseURL,
		"base URL for rikgale/ICAOList raw CSV files",
	)

	if err := flagSet.Parse(args); err != nil {
		return config{}, fmt.Errorf("parse flags: %w", err)
	}

	return config{
		outDir:           *outDir,
		timeout:          *timeout,
		mictronicsZipURL: *mictronicsURL,
		rikgaleBaseURL:   strings.TrimRight(*rikgaleURL, "/"),
		minRows:          defaultThresholds(),
	}, nil
}

func main() {
	cfg, err := parseFlags(os.Args[1:])
	if err != nil {
		os.Exit(exitUsage)
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.timeout)
	runErr := run(ctx, cfg, os.Stdout)
	cancel()

	if runErr != nil {
		_, _ = fmt.Fprintf(os.Stderr, "updatedata: %v\n", runErr)
		os.Exit(exitFailure)
	}
}

func run(ctx context.Context, cfg config, out io.Writer) error {
	client := &http.Client{Timeout: cfg.timeout}

	zipBytes, err := fetchBytes(ctx, client, cfg.mictronicsZipURL)
	if err != nil {
		return fmt.Errorf("fetch mictronics archive: %w", err)
	}

	entries, err := extractZipEntries(zipBytes, []string{zipTypesEntry, zipOperatorsEntry})
	if err != nil {
		return fmt.Errorf("extract mictronics archive: %w", err)
	}

	icaoList, err := buildICAOListCSV(entries[zipTypesEntry], cfg.minRows.icaoList)
	if err != nil {
		return fmt.Errorf("build %s: %w", icaoListFile, err)
	}

	airlines, err := buildAirlinesCSV(entries[zipOperatorsEntry], cfg.minRows.airlines)
	if err != nil {
		return fmt.Errorf("build %s: %w", airlinesFile, err)
	}

	milRaw, err := fetchBytes(ctx, client, cfg.rikgaleBaseURL+"/"+milOperatorFile)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", milOperatorFile, err)
	}
	milOps, err := normalizeHeaderCSV(milOperatorFile, milRaw, milHeaderCols, cfg.minRows.milOperator, nil)
	if err != nil {
		return fmt.Errorf("validate %s: %w", milOperatorFile, err)
	}

	hexRaw, err := fetchBytes(ctx, client, cfg.rikgaleBaseURL+"/"+hexRangeFile)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", hexRangeFile, err)
	}
	hexRanges, err := validateHexRangeCSV(hexRaw, cfg.minRows.hexRange)
	if err != nil {
		return fmt.Errorf("validate %s: %w", hexRangeFile, err)
	}

	regRaw, err := fetchBytes(ctx, client, cfg.rikgaleBaseURL+"/"+regPrefixFile)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", regPrefixFile, err)
	}
	regPrefixes, err := normalizeHeaderCSV(
		regPrefixFile,
		regRaw,
		regPrefixHeaderCols,
		cfg.minRows.regPrefix,
		normalizeRegPrefixHeader,
	)
	if err != nil {
		return fmt.Errorf("validate %s: %w", regPrefixFile, err)
	}

	files := []generatedFile{icaoList, airlines, milOps, hexRanges, regPrefixes}
	if writeErr := writeFilesAtomically(cfg.outDir, files); writeErr != nil {
		return fmt.Errorf("write output files: %w", writeErr)
	}

	for _, file := range files {
		if _, printErr := fmt.Fprintf(out, "updated %s (%d rows)\n", file.name, file.rowCount); printErr != nil {
			return fmt.Errorf("write summary: %w", printErr)
		}
	}

	return nil
}

func writeFilesAtomically(outDir string, files []generatedFile) error {
	if err := os.MkdirAll(outDir, dirPerm); err != nil {
		return fmt.Errorf("create output directory %s: %w", outDir, err)
	}

	stageDir, err := os.MkdirTemp(outDir, ".updatedata-*")
	if err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(stageDir)
	}()

	for _, file := range files {
		stagedPath := filepath.Join(stageDir, file.name)
		if writeErr := os.WriteFile(stagedPath, file.content, filePerm); writeErr != nil {
			return fmt.Errorf("stage %s: %w", file.name, writeErr)
		}
	}

	for _, file := range files {
		stagedPath := filepath.Join(stageDir, file.name)
		finalPath := filepath.Join(outDir, file.name)
		if renameErr := os.Rename(stagedPath, finalPath); renameErr != nil {
			return fmt.Errorf("replace %s: %w", finalPath, renameErr)
		}
	}

	return nil
}
