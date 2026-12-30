package documents

import "testing"

func TestIsMachineName(t *testing.T) {
	for title, want := range map[string]bool{
		"IMG 20261114 183022": true, "IMG-20261114-WA0012": true, "scan0012": true, "Scan 2026-11-14": true, "Document (3)": true,
		"PXL 20261114 120000.MP": true, "3f2504e0-4f89-41d3-9a0c-0305e82c3301": true, "Capture d'écran 2026-11-14": true, "001": true,
		"Facture eau": false, "Facture2026": false, "Scan contrat": false, "Relevé": false, "EDF 2026": false,
	} {
		if got := isMachineName(title); got != want {
			t.Errorf("%q: %v", title, got)
		}
	}
}

func TestFindTitle(t *testing.T) {
	for text, want := range map[string]string{
		"SOCIÉTÉ DES EAUX DE LA VALLÉE\n12 rue de l'Église, 38000 Grenoble\n\nLe 14 novembre 2026\n\nObjet : facture d'eau n° 2026-118834\n\nMadame,": "SOCIÉTÉ DES EAUX DE LA VALLÉE, facture d'eau n° 2026-118834",
		"  EDF                      Mme Dupré\n14/11/2026\nVotre facture du mois de novembre      Page 1\n":                                           "EDF, Votre facture du mois de novembre",
		"SUPERMARCHÉ DU CENTRE\nTel 04 76 00 00 00\nJAMBON BLANC   2,50":                                                                              "SUPERMARCHÉ DU CENTRE",
		"Attestation d'assurance\nblah": "Attestation d'assurance",
		"14/11/2026\n12,50 €\n|| -- ~":  "",
		"Madame Dupré\n":                "",
		"":                              "",
	} {
		if got := FindTitle(text); got != want {
			t.Errorf("%q\n got %q\nwant %q", text, got, want)
		}
	}
}
