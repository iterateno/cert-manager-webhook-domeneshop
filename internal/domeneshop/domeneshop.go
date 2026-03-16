package domeneshop

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/iterateno/cert-manager-webhook-domeneshop/internal/jsonhttp"
)

type API struct {
	Endpoint string
}

var DefaultAPI = API{
	Endpoint: "https://api.domeneshop.no/v0",
}

type Client struct {
	Auth   *url.Userinfo
	Client *http.Client
	API    API
}

// Do implements the [http.Doer] interface.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if req.Header.Get("Authorization") == "" && c.Auth != nil {
		req.Header.Set("Authorization", fmt.Sprintf("Basic %s", c.Auth))
	}

	if c.Client != nil {
		return c.Client.Do(req)
	}
	return http.DefaultClient.Do(req)
}

func NewClient(token string, secret string) Client {
	return Client{
		Auth: url.UserPassword(token, secret),
		API:  DefaultAPI,
	}
}

type Domain struct {
	ID     int    `json:"id"`
	Domain string `json:"domain"`
}

type Record struct {
	ID   int    `json:"id"`
	Host string `json:"host"`
	TTL  int    `json:"ttl"`
	Type string `json:"type"`
	Data string `json:"data"`
}

func (a API) ListDomainsURL(domain string) (*url.URL, error) {
	u, err := a.url()
	if err != nil {
		return nil, fmt.Errorf("creating URL: %w", err)
	}
	if domain != "" {
		q := u.Query()
		q.Add("domain", domain)
		u.RawQuery = q.Encode()
	}
	return u.JoinPath("domains"), nil
}

func (a API) GetRecordURL(domainID int, host, recordType string) (*url.URL, error) {
	u, err := a.url()
	if err != nil {
		return nil, fmt.Errorf("creating URL: %w", err)
	}
	u = u.JoinPath("domains", strconv.Itoa(int(domainID)), "dns")
	q := u.Query()
	if host != "" {
		q.Add("host", host)
	}
	if recordType != "" {
		q.Add("type", recordType)
	}
	u.RawQuery = q.Encode()
	return u, nil
}

func (a API) PostRecordURL(domainID int) (*url.URL, error) {
	u, err := a.url()
	if err != nil {
		return nil, fmt.Errorf("creating URL: %w", err)
	}
	u = u.JoinPath("domains", strconv.Itoa(domainID), "dns")
	return u, nil
}

func (a API) DeleteRecordURL(domainID, recordID int) (*url.URL, error) {
	u, err := a.url()
	if err != nil {
		return nil, fmt.Errorf("creating URL: %w", err)
	}
	u = u.JoinPath("domains", strconv.Itoa(domainID), "dns", strconv.Itoa(recordID))
	return u, nil
}

func (a API) url() (*url.URL, error) {
	return url.Parse(a.Endpoint)
}

func (c *Client) GetDomain(ctx context.Context, domain string) (Domain, error) {
	domain, _ = strings.CutSuffix(domain, ".")
	ds, err := c.ListDomains(ctx, domain)
	if err != nil {
		return Domain{}, err
	}
	i := slices.IndexFunc(ds, func(d Domain) bool { return d.Domain == domain })
	if i == -1 {
		return Domain{}, fmt.Errorf("no domain found")
	}
	return ds[i], nil
}

func (c *Client) ListDomains(ctx context.Context, domain string) ([]Domain, error) {
	domain, _ = strings.CutSuffix(domain, ".")
	endpoint, err := c.API.ListDomainsURL(domain)
	if err != nil {
		return nil, fmt.Errorf("creating API URL: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("creating HTTP request: %w", err)
	}

	domains, res, err := jsonhttp.Rx[[]Domain](c, req)
	if err != nil {
		return nil, fmt.Errorf("sending HTTP request: %w", err)
	}

	if err := c.httpError(res); err != nil {
		return domains, nil
	}

	return domains, nil
}

func (c *Client) ListTXT(ctx context.Context, domainID int, host string) ([]Record, error) {
	h2 := host
	// apex zones cannot be looked up using @
	if h2 == "@" {
		h2 = ""
	}
	endpoint, err := c.API.GetRecordURL(domainID, h2, "TXT")
	if err != nil {
		return nil, fmt.Errorf("creating API URL: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("creating HTTP request: %w", err)
	}

	records, res, err := jsonhttp.Rx[[]Record](c, req)
	if err != nil {
		return nil, fmt.Errorf("sending HTTP request: %w", err)
	}

	if err := c.httpError(res); err != nil {
		return records, nil
	}

	records = slices.DeleteFunc(records, func(r Record) bool {
		if r.Type != "TXT" {
			return true
		}

		if r.Host != host {
			return true
		}

		return false
	})

	return records, nil
}

func (c *Client) SetTXT(ctx context.Context, domainID int, host string, data string) error {
	endpoint, err := c.API.PostRecordURL(domainID)
	if err != nil {
		return fmt.Errorf("creating API URL: %w", err)
	}

	type reqBody struct {
		Host string `json:"host"`
		TTL  int    `json:"ttl"`
		Type string `json:"type"`
		Data string `json:"data"`
	}
	type resBody struct {
		ID int `json:"id"`
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), nil)
	if err != nil {
		return fmt.Errorf("creating HTTP request: %w", err)
	}

	created, res, err := jsonhttp.Bi[reqBody, resBody](c, req, reqBody{
		Host: host,
		TTL:  60,
		Type: "TXT",
		Data: data,
	})
	if err != nil {
		return fmt.Errorf("sending HTTP request: %w", err)
	}

	if err := c.httpError(res); err != nil {
		return nil
	}

	if created.ID == 0 {
		return fmt.Errorf("no record ID received in response payload")
	}

	return nil
}

func (c *Client) DeleteRecord(ctx context.Context, domainID int, recordID int) error {
	endpoint, err := c.API.DeleteRecordURL(domainID, recordID)
	if err != nil {
		return fmt.Errorf("creating API URL: %w", err)
	}

	r, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint.String(), nil)
	if err != nil {
		return fmt.Errorf("creating HTTP request: %w", err)
	}

	res, err := c.Do(r)
	if err != nil {
		return fmt.Errorf("sending HTTP request: %w", err)
	}
	if err := c.httpError(res); err != nil {
		return nil
	}

	return nil
}

// httpError returns an error message when the response contains client and server errors.
func (c *Client) httpError(res *http.Response) error {
	if c := res.StatusCode; c >= 400 {
		t := http.StatusText(c)
		if t != "" {
			return fmt.Errorf("unexpeced status %d %s", c, t)
		}
		return fmt.Errorf("unexpected status %d", c)
	}

	return nil
}
