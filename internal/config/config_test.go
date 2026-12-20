package config

import "testing"

func TestNormalizeDomain(t *testing.T) {
	got, err := NormalizeDomain(" Portfolio.ChoudhuryHomeServer.dedyn.io. ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "portfolio.choudhuryhomeserver.dedyn.io" {
		t.Fatalf("unexpected normalized domain: %q", got)
	}
}

func TestIsUnderBaseDomain(t *testing.T) {
	if !IsUnderBaseDomain("grafana.choudhuryhomeserver.dedyn.io", "choudhuryhomeserver.dedyn.io") {
		t.Fatal("expected subdomain to be accepted")
	}
	if IsUnderBaseDomain("notchoudhuryhomeserver.dedyn.io", "choudhuryhomeserver.dedyn.io") {
		t.Fatal("suffix without label boundary must be rejected")
	}
	if IsUnderBaseDomain("example.com", "choudhuryhomeserver.dedyn.io") {
		t.Fatal("unrelated domain must be rejected")
	}
}

func TestValidateUpstream(t *testing.T) {
	valid := []string{"http://127.0.0.1:18081", "http://100.83.26.116:3000", "https://192.168.1.10:8443"}
	for _, value := range valid {
		if err := ValidateUpstream(value); err != nil {
			t.Errorf("%s: %v", value, err)
		}
	}
	invalid := []string{"", "ftp://127.0.0.1:21", "http://user:pass@127.0.0.1:3000", "http://127.0.0.1:3000/path", "not-a-url"}
	for _, value := range invalid {
		if err := ValidateUpstream(value); err == nil {
			t.Errorf("expected %s to be rejected", value)
		}
	}
}
