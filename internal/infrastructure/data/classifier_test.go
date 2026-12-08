package data

import (
	"bytes"
	"io"
	"testing"

	ref "github.com/micutio/airspottr/internal/domain/reference"
)

func TestClassifierCountryLookups(t *testing.T) {
	t.Parallel()

	classifier, err := NewClassifier(io.Discard)
	if err != nil {
		t.Fatalf("NewClassifier() error = %v", err)
	}

	// "VH-FGB" contains "F" and "G" inside the tail number, which previously matched France ("F-") or UK ("G-")
	// when using strings.Contains over a randomized map. It must deterministically match Australia ("VH-").
	country, ok := classifier.CountryByRegistration("VH-FGB")
	if !ok || country != "Australia" {
		t.Fatalf("CountryByRegistration(VH-FGB) = (%q, %v), want (Australia, true)", country, ok)
	}

	// Exact hex range lower bound (e.g. 004000 is the lower bound for Zimbabwe in ICAOHexRange.csv).
	hexCountry, hexOk := classifier.CountryByHex("004000")
	if !hexOk || hexCountry != "Zimbabwe" {
		t.Fatalf("CountryByHex(004000) = (%q, %v), want (Zimbabwe, true)", hexCountry, hexOk)
	}
}

func TestClassifierAircraftAndOperatorLookups(t *testing.T) {
	t.Parallel()

	classifier, err := NewClassifier(io.Discard)
	if err != nil {
		t.Fatalf("NewClassifier() error = %v", err)
	}

	t.Run("AircraftMake known and unknown", func(t *testing.T) {
		t.Parallel()
		makeName, ok := classifier.AircraftMake("B738")
		if !ok || makeName == "" {
			t.Fatalf("AircraftMake(B738) = (%q, %v), want non-empty match", makeName, ok)
		}
		if _, found := classifier.AircraftMake("ZZZZ_UNKNOWN"); found {
			t.Fatal("expected unknown ICAO type to return false")
		}
	})

	t.Run("OperatorByIcao known and unknown", func(t *testing.T) {
		t.Parallel()
		company, country, ok := classifier.OperatorByIcao("BAW")
		if !ok || company == "" || country == "" {
			t.Fatalf("OperatorByIcao(BAW) = (%q, %q, %v), want non-empty match", company, country, ok)
		}
		if _, _, found := classifier.OperatorByIcao("___"); found {
			t.Fatal("expected unknown operator ICAO to return false")
		}
	})

	t.Run("OperatorByMil unknown", func(t *testing.T) {
		t.Parallel()
		if _, found := classifier.OperatorByMil("ZZZZ_UNKNOWN"); found {
			t.Fatal("expected unknown mil code to return false")
		}
	})
}

func TestClassifierHexAndRegistrationEdgeCases(t *testing.T) {
	t.Parallel()

	var logBuf bytes.Buffer
	classifier, err := NewClassifier(&logBuf)
	if err != nil {
		t.Fatalf("NewClassifier() error = %v", err)
	}

	t.Run("CountryByHex invalid and out of range", func(t *testing.T) {
		t.Parallel()
		if _, ok := classifier.CountryByHex("not-hex"); ok {
			t.Fatal("expected invalid hex to return ok=false")
		}
		country, ok := classifier.CountryByHex("1000000")
		if !ok || country != ref.CountryUnknown {
			t.Fatalf("CountryByHex(1000000) = (%q, %v), want (%q, true)", country, ok, ref.CountryUnknown)
		}
	})

	t.Run("CountryByRegistration empty and unknown", func(t *testing.T) {
		t.Parallel()
		if _, ok := classifier.CountryByRegistration(""); ok {
			t.Fatal("expected empty registration to return false")
		}
		if _, ok := classifier.CountryByRegistration("0000-UNKNOWN"); ok {
			t.Fatal("expected unknown registration prefix to return false")
		}
	})
}
