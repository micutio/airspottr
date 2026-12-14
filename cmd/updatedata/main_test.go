package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunEndToEnd(t *testing.T) {
	t.Parallel()

	zipPayload := mustBuildTestZip(t, map[string]string{
		zipTypesEntry: `{
			"B738": ["BOEING 737-800", "L2J", "M"],
			"A320": ["AIRBUS A320", "L2J", "M"]
		}`,
		zipOperatorsEntry: `{
			"BAW": ["BRITISH AIRWAYS", "UNITED KINGDOM", "SPEEDBIRD"],
			"DLH": ["LUFTHANSA", "GERMANY", "LUFTHANSA"]
		}`,
	})

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/indexedDB.zip":
			_, _ = writer.Write(zipPayload)
		case "/MilICAOOperatorLookUp.csv":
			_, _ = writer.Write([]byte("RegisteredOwner,ICAOOperatorCode\r\nBritish Army,AAC\r\n"))
		case "/ICAOHexRange.csv":
			_, _ = writer.Write([]byte("004000,0043FF,Zimbabwe, \r\n"))
		case "/RegPrefixList.csv":
			_, _ = writer.Write([]byte("Country,Registration prefix,\r\nAustralia,VH-,\r\n"))
		default:
			http.NotFound(writer, req)
		}
	}))
	defer server.Close()

	outDir := t.TempDir()
	cfg := config{
		outDir:           outDir,
		timeout:          5 * time.Second,
		mictronicsZipURL: server.URL + "/indexedDB.zip",
		rikgaleBaseURL:   server.URL,
		minRows: thresholds{
			icaoList:    2,
			airlines:    2,
			milOperator: 1,
			hexRange:    1,
			regPrefix:   1,
		},
	}

	var summary bytes.Buffer
	if err := run(context.Background(), cfg, &summary); err != nil {
		t.Fatalf("run() error = %v", err)
	}

	for _, name := range []string{icaoListFile, airlinesFile, milOperatorFile, hexRangeFile, regPrefixFile} {
		data, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if bytes.Contains(data, []byte("\r\n")) {
			t.Errorf("%s contains CRLF line endings", name)
		}
	}

	regContent, err := os.ReadFile(filepath.Join(outDir, regPrefixFile))
	if err != nil {
		t.Fatalf("read %s: %v", regPrefixFile, err)
	}
	if !strings.HasPrefix(string(regContent), "country,Registration prefix,comment\n") {
		t.Fatalf("unexpected %s header: %q", regPrefixFile, string(regContent))
	}
}

func TestRunRejectsTruncatedUpstreamWithoutModifyingExistingFiles(t *testing.T) {
	t.Parallel()

	zipPayload := mustBuildTestZip(t, map[string]string{
		zipTypesEntry:     `{"B738": ["BOEING 737-800", "L2J", "M"]}`,
		zipOperatorsEntry: `{"BAW": ["BRITISH AIRWAYS", "UNITED KINGDOM", "SPEEDBIRD"]}`,
	})

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/indexedDB.zip":
			_, _ = writer.Write(zipPayload)
		default:
			http.NotFound(writer, req)
		}
	}))
	defer server.Close()

	outDir := t.TempDir()
	sentinel := []byte("original-content\n")
	existingPath := filepath.Join(outDir, icaoListFile)
	if err := os.WriteFile(existingPath, sentinel, filePerm); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}

	cfg := config{
		outDir:           outDir,
		timeout:          5 * time.Second,
		mictronicsZipURL: server.URL + "/indexedDB.zip",
		rikgaleBaseURL:   server.URL,
		minRows:          defaultThresholds(),
	}

	var summary bytes.Buffer
	err := run(context.Background(), cfg, &summary)
	if !errors.Is(err, errTooFewRows) {
		t.Fatalf("run() error = %v, want %v", err, errTooFewRows)
	}

	after, readErr := os.ReadFile(existingPath)
	if readErr != nil {
		t.Fatalf("read sentinel after failed run: %v", readErr)
	}
	if !bytes.Equal(after, sentinel) {
		t.Fatalf("existing file modified on failure: got %q, want %q", after, sentinel)
	}
}

func mustBuildTestZip(t *testing.T, files map[string]string) []byte {
	t.Helper()

	var buf bytes.Buffer
	zipWriter := zip.NewWriter(&buf)
	for name, content := range files {
		entryWriter, err := zipWriter.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, writeErr := entryWriter.Write([]byte(content)); writeErr != nil {
			t.Fatalf("write zip entry %s: %v", name, writeErr)
		}
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}

	return buf.Bytes()
}
