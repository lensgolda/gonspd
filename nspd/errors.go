// Package nspd is a Go client for the NSPD portal (nspd.gov.ru).
//
// The package implements the NSPD HTTP protocol: search by query, layer or
// theme, contour and point lookups, tab data and GeoJSON features with
// geometries normalized to EPSG:4326.
package nspd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// Sentinel errors returned by Client. Match them with errors.Is; use
// errors.As to extract *ResponseError or other typed errors.
var (
	ErrNotFound        = errors.New("nspd: not found")
	ErrBlockedIP       = errors.New("nspd: access is blocked for this IP")
	ErrTooManyRequests = errors.New("nspd: too many requests")
	ErrServer          = errors.New("nspd: server error")
	ErrResponse        = errors.New("nspd: unexpected response")
	ErrUnknownLayer    = errors.New("nspd: unknown layer")
	ErrAmbiguous       = errors.New("nspd: ambiguous search result")
	ErrTooBigContour   = errors.New("nspd: contour is too big")
)

// maxErrorBody caps how much of an error response body is read for details.
const maxErrorBody = 1 << 20

// ResponseError describes a non-2xx response from NSPD.
type ResponseError struct {
	Response *http.Response
	Kind     error
	Details  string
}

func (e *ResponseError) Error() string {
	status := 0
	if e.Response != nil {
		status = e.Response.StatusCode
	}
	return fmt.Sprintf("%s (status %d): %s", e.Kind, status, e.Details)
}

// Unwrap exposes the underlying sentinel so errors.Is works.
func (e *ResponseError) Unwrap() error { return e.Kind }

// UnknownLayerError reports a layer that is not present in the registry.
type UnknownLayerError struct {
	Key any
}

func (e *UnknownLayerError) Error() string {
	return fmt.Sprintf("%s: %v", ErrUnknownLayer, e.Key)
}

func (e *UnknownLayerError) Unwrap() error { return ErrUnknownLayer }

// AmbiguousError reports that a strict lookup matched more than one feature.
type AmbiguousError struct {
	Query string
}

func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("%s for query %q", ErrAmbiguous, e.Query)
}

func (e *AmbiguousError) Unwrap() error { return ErrAmbiguous }

// newResponseError builds a ResponseError and extracts the server message.
func newResponseError(kind error, resp *http.Response) *ResponseError {
	return &ResponseError{Response: resp, Kind: kind, Details: responseDetails(resp)}
}

// responseDetails reads the response body (bounded) and restores it so the
// caller can still inspect *ResponseError.Response.
func responseDetails(resp *http.Response) string {
	if resp == nil || resp.Body == nil {
		return "-"
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil || len(body) == 0 {
		return "-"
	}
	var payload struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &payload) == nil && payload.Message != "" {
		return payload.Message
	}
	return "-"
}
