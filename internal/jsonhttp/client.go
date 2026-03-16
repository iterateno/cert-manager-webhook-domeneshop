package jsonhttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Doer is implemented by http.Client.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

func prepareRequest(req *http.Request, v any) error {
	var (
		encout bytes.Buffer
	)

	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if err := json.NewEncoder(&encout).Encode(v); err != nil {
		return fmt.Errorf("encoding request body as JSON: %w", err)
	}

	req.Body = io.NopCloser(&encout)

	return nil
}

func handleResponse(res *http.Response, t any) error {
	if !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		return fmt.Errorf("unexpected content type %q", res.Header.Get("Content-Type"))
	}

	var (
		dErr, cErr error
	)
	if err := json.NewDecoder(res.Body).Decode(t); err != nil {
		dErr = fmt.Errorf("decoding JSON response: %w", err)
	}
	cErr = res.Body.Close()

	return errors.Join(dErr, cErr)
}

// Tx the HTTP request with b as the JSON-encoded body.
func Tx[TReq any](d Doer, req *http.Request, b TReq) (*http.Response, error) {
	if err := prepareRequest(req, b); err != nil {
		return nil, err
	}

	res, err := d.Do(req)
	if err != nil {
		return nil, err
	}

	return res, err
}

// Rx sends the HTTP request and returns the response along with the body after JSON decoding.
func Rx[TRes any](d Doer, req *http.Request) (TRes, *http.Response, error) {
	var out TRes

	res, err := d.Do(req)
	if err != nil {
		return out, res, err
	}

	err = handleResponse(res, &out)

	return out, res, err
}

// Bi adds b as a JSON-encoded body to req, sends the request, and decodes the response, returning it with the body.
func Bi[TReq any, TRes any](d Doer, req *http.Request, b TReq) (TRes, *http.Response, error) {
	var out TRes

	if err := prepareRequest(req, b); err != nil {
		return out, nil, err
	}

	res, err := d.Do(req)
	if err != nil {
		return out, res, err
	}

	err = handleResponse(res, &out)

	return out, res, err
}
