package domeneshop

import (
	"cmp"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Integration returns a client for integration testing. If not running integration tests, t.Skip is called.
func Integration(t testing.TB) Client {
	t.Helper()

	integration, _ := strconv.ParseBool(os.Getenv("DOMENESHOP_INTEGRATION"))
	if !integration {
		t.Skip("DOMENESHOP_INTEGRATION is not truthy")
	}

	return NewClient(os.Getenv("DOMENESHOP_TOKEN"), os.Getenv("DOMENESHOP_SECRET"))
}

func IntegrationDomain(t testing.TB) string {
	integration, _ := strconv.ParseBool(os.Getenv("DOMENESHOP_INTEGRATION"))
	if !integration {
		t.Skip("DOMENESHOP_INTEGRATION is not truthy")
	}

	return os.Getenv("DOMENESHOP_INTEGRATION_DOMAIN")
}

func TestClient_Integration(t *testing.T) {
	c := Integration(t)
	d := IntegrationDomain(t)

	dom, err := c.GetDomain(t.Context(), d)
	if err != nil {
		t.Fatalf("GetDomain(ctx, %q) error = %v; want no err", d, err)
	}
	t.Logf("%#v", dom)

	subdomain := cmp.Or(os.Getenv("DOMENESHOP_INTEGRATION_SUBDOMAIN"), "integration._cert-manager-testing")
	require.NotEmptyf(t, d, "DOMENESHOP_INTEGRATION_DOMAIN must not be empty")

	// test subdomain and TXT record contents
	data := "validation-data-example"

	t.Run("list txt domains", func(t *testing.T) {
		records, err := c.ListTXT(t.Context(), dom.ID, subdomain)
		if err != nil {
			t.Fatalf("ListTXT(ctx, %d) error = %v; want no err", dom.ID, err)
		}
		t.Logf("%#v", records)
	})

	t.Run("create validation record", func(t *testing.T) {
		err := c.SetTXT(t.Context(), dom.ID, subdomain, data)
		if err != nil {
			t.Fatalf("SetTXT(ctx, %d, %q, %q) error = %v; want no err", dom.ID, subdomain, data, err)
		}
	})

	t.Run("delete validation record", func(t *testing.T) {
		records, err := c.ListTXT(t.Context(), dom.ID, subdomain)
		if err != nil {
			t.Fatalf("ListTXT(ctx, %d) error = %v; want no err", dom.ID, err)
		}

		// Be really, really sure that we are not deleting the wrong records here:
		records = slices.DeleteFunc(records, func(r Record) bool {
			if r.Host != subdomain {
				return true
			}
			if r.Type != "TXT" {
				return true
			}
			if r.Data != data {
				return true
			}
			return false
		})

		for _, r := range records {
			t.Logf("deleting live record %#v", r)
			if err := c.DeleteRecord(t.Context(), dom.ID, r.ID); err != nil {
				t.Fatalf("c.DeleteRecord(ctx, %d, %d) error = %v; want no err", dom.ID, r.ID, err)
			}
		}
	})
}

func ReadFixture(t *testing.T, name ...string) []byte {
	t.Helper()
	name = slices.Insert(name, 0, "testdata")
	bs, err := os.ReadFile(filepath.Join(name...))
	if err != nil {
		t.Fatalf("os.ReadFile(%q) error = %v; want no err", name, err)
	}
	return bs
}

func MockHandler(t *testing.T, h http.Handler) *Client {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)

	c := &Client{
		Auth:   nil,
		Client: s.Client(),
		API:    API{Endpoint: s.URL},
	}

	return c
}

func TestClient_mocked(t *testing.T) {
	t.Run("ListDomains", func(t *testing.T) {
		c := MockHandler(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(ReadFixture(t, "payloads/listdomains-01.json"))
		}))

		domains, err := c.ListDomains(t.Context(), "example.com")
		require.NoErrorf(t, err, "ListDomains(%q) error = %v; want no err", "example.com", err)
		require.Len(t, domains, 1)
		assert.Equal(t, "example.com", domains[0].Domain)
	})

	t.Run("GetDomain", func(t *testing.T) {
		c := MockHandler(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(ReadFixture(t, "payloads/listdomains-01.json"))
		}))

		domain, err := c.GetDomain(t.Context(), "example.com")
		require.NoErrorf(t, err, "GetDomain(%q) error = %v; want no err", "example.com", err)
		assert.Equal(t, "example.com", domain.Domain)

		_, err = c.GetDomain(t.Context(), "examples.com")
		require.Errorf(t, err, "GetDomain(%q) error = nil; want err", "examples.com")
	})

	t.Run("ListTXT", func(t *testing.T) {
		c := MockHandler(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(ReadFixture(t, "payloads/records-01.json"))
		}))

		records, err := c.ListTXT(t.Context(), 1234, "foo.bar")
		require.NoErrorf(t, err, "ListTXT() error = %v; want no err", err)
		require.Len(t, records, 5)
		for _, r := range records {
			assert.Equal(t, "foo.bar", r.Host)
		}
	})
}
