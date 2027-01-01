package cloudflare

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/shipwick/shipwick/pkg/outbound"
)

// Behind a proxy that re-signs TLS, Cloudflare's API answers with a
// certificate of the company's. The check trusts it through SHIPWICK_CA_FILE,
// like everything else that leaves the server; without that a good token is
// reported as one that could not be checked.
func TestTheCheckTrustsTheAuthoritiesOfTheCAFile(t *testing.T) {
	f := newFakeCloudflare(t)
	resigned := httptest.NewTLSServer(http.HandlerFunc(f.handle))
	defer resigned.Close()
	v := f.verifier()
	v.API = resigned.URL + "/client/v4"

	if got := v.Verify(context.Background()); got.OK {
		t.Fatal("a certificate from an authority nobody named was trusted")
	}

	ca := filepath.Join(t.TempDir(), "ca.pem")
	block := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: resigned.Certificate().Raw})
	if err := os.WriteFile(ca, block, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := outbound.Trust(ca); err != nil {
		t.Fatalf("Trust: %v", err)
	}
	if got := v.Verify(context.Background()); !got.OK || got.Address == "" {
		t.Fatalf("with the authority in the CA file: %+v", got)
	}
}
