package documents

import (
	"testing"
	"time"
)

func TestFindDate(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	for text, want := range map[string]string{
		"Grenoble, le 14 novembre 2026\nObjet":            "2026-11-14",
		"Le 1er août 2025":                                "2025-08-01",
		"PARIS LE 3 FÉVRIER 2024":                         "2024-02-03",
		"12 juin 2026":                                    "2026-06-12",
		"12 juillet 2026":                                 "2026-07-12",
		"Invoice date: March 5, 2026":                     "2026-03-05",
		"DATE 01-09-2026 09h15":                           "2026-09-01",
		"émis le 02/11/26":                                "2026-11-02",
		"2026-02-28":                                      "2026-02-28",
		"le 14\nnovembre   2026":                          "2026-11-14",
		"échéance 05/12/2027, facture du 14.11.2026":      "2026-11-14", // one to come is no document's
		"31/02/2026 puis 01/03/2026":                      "2026-03-01",
		"Tél : 01 42 33 10 22, n° 2026-118834, 12.5.1 v2": "",
		"né le 14/07/1950":                                "",
		"":                                                "",
	} {
		if got := FindDate(text, now); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}
