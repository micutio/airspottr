package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
)

const maxZipEntryBytes = 64 * 1024 * 1024

var (
	errUnexpectedStatus = errors.New("unexpected HTTP status")
	errMissingZipEntry  = errors.New("missing entry in zip archive")
	errZipEntryTooLarge = errors.New("zip entry exceeds size limit")
)

func fetchBytes(ctx context.Context, client *http.Client, targetURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("create request for %s: %w", targetURL, err)
	}
	req.Header.Set("User-Agent", "airspottr-updatedata")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", targetURL, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %w (%s)", targetURL, errUnexpectedStatus, resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response %s: %w", targetURL, err)
	}

	return body, nil
}

func extractZipEntries(zipData []byte, wanted []string) (map[string][]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}

	wantedSet := make(map[string]struct{}, len(wanted))
	for _, name := range wanted {
		wantedSet[name] = struct{}{}
	}

	extracted := make(map[string][]byte, len(wanted))
	for _, entry := range reader.File {
		baseName := filepath.Base(entry.Name)
		if _, ok := wantedSet[baseName]; !ok {
			continue
		}

		data, readErr := readLimitedZipEntry(entry)
		if readErr != nil {
			return nil, fmt.Errorf("read %s: %w", baseName, readErr)
		}
		extracted[baseName] = data
	}

	for _, name := range wanted {
		if _, ok := extracted[name]; !ok {
			return nil, fmt.Errorf("%w: %s", errMissingZipEntry, name)
		}
	}

	return extracted, nil
}

func readLimitedZipEntry(entry *zip.File) ([]byte, error) {
	entryReader, err := entry.Open()
	if err != nil {
		return nil, fmt.Errorf("open entry: %w", err)
	}
	defer func() {
		_ = entryReader.Close()
	}()

	limited := io.LimitReader(entryReader, maxZipEntryBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read entry: %w", err)
	}
	if len(data) > maxZipEntryBytes {
		return nil, fmt.Errorf("%w: %s", errZipEntryTooLarge, entry.Name)
	}

	return data, nil
}
