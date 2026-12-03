package core

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

const htmlBadGateway = "<html>Bad Gateway</html>"

// closeTracker records whether the caller closed the response body.
type closeTracker struct {
	io.Reader
	closed bool
}

func (c *closeTracker) Close() error {
	c.closed = true
	return nil
}

func jsonResponse(status int, body string) (*http.Response, *closeTracker) {
	tracker := &closeTracker{Reader: strings.NewReader(body)}
	header := make(http.Header)
	header.Set("Content-Type", "application/json")
	header.Set("X-Request-ID", "req-1")
	return &http.Response{
		StatusCode:    status,
		Header:        header,
		Body:          tracker,
		ContentLength: int64(len(body)),
	}, tracker
}

func TestDecodeResponseNonJSONErrorBody(t *testing.T) {
	tests := []struct {
		status   int
		sentinel error
	}{
		{http.StatusBadRequest, ErrValidation},
		{http.StatusUnauthorized, ErrUnauthorized},
		{http.StatusForbidden, ErrUnauthorized},
		{http.StatusNotFound, ErrNotFound},
		{http.StatusInternalServerError, ErrInternal},
		{http.StatusBadGateway, ErrInternal},
		{http.StatusServiceUnavailable, ErrInternal},
		{http.StatusGatewayTimeout, ErrInternal},
	}
	for _, tt := range tests {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			response, body := jsonResponse(tt.status, htmlBadGateway)
			defer func() { _ = response.Body.Close() }()

			got, err := DecodeResponse[samplePayload](response, http.StatusOK)
			if got != nil {
				t.Fatalf("got payload %+v, want nil", got)
			}
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("got %T (%v), want *APIError", err, err)
			}
			if apiErr.StatusCode != tt.status {
				t.Errorf("StatusCode = %d, want %d", apiErr.StatusCode, tt.status)
			}
			if apiErr.RequestID != "req-1" {
				t.Errorf("RequestID = %q, want %q", apiErr.RequestID, "req-1")
			}
			if string(apiErr.Raw) != htmlBadGateway {
				t.Errorf("Raw = %q, want %q", apiErr.Raw, htmlBadGateway)
			}
			if !errors.Is(err, tt.sentinel) {
				t.Errorf("errors.Is(err, %v) = false for %v", tt.sentinel, err)
			}
			if !body.closed {
				t.Error("response body was not closed")
			}
		})
	}
}

func TestDecodeResponseStructuredErrorBody(t *testing.T) {
	response, _ := jsonResponse(http.StatusBadRequest,
		`{"errors":[{"location":"name","code":"value_error","message":"bad name"}],"request_id":"req-2"}`)
	defer func() { _ = response.Body.Close() }()

	_, err := DecodeResponse[samplePayload](response, http.StatusOK)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("got %T (%v), want *APIError", err, err)
	}
	if apiErr.RequestID != "req-2" || apiErr.Code() != "value_error" {
		t.Errorf("got RequestID %q, Code %q", apiErr.RequestID, apiErr.Code())
	}
}

func TestDecodeResponseSuccess(t *testing.T) {
	response, body := jsonResponse(http.StatusCreated, `{"name":"vol-1"}`)
	defer func() { _ = response.Body.Close() }()

	got, err := DecodeResponse[samplePayload](response, http.StatusOK, http.StatusCreated)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil || got.Name != "vol-1" {
		t.Fatalf("got payload %+v, want name %q", got, "vol-1")
	}
	if !body.closed {
		t.Error("response body was not closed")
	}
}

func TestDecodeResponseNonJSONSuccessBody(t *testing.T) {
	response, _ := jsonResponse(http.StatusOK, htmlBadGateway)
	defer func() { _ = response.Body.Close() }()

	_, err := DecodeResponse[samplePayload](response, http.StatusOK)
	var respErr *ResponseError
	if !errors.As(err, &respErr) {
		t.Fatalf("got %T (%v), want *ResponseError", err, err)
	}
	if respErr.StatusCode != http.StatusOK || string(respErr.Raw) != htmlBadGateway {
		t.Errorf("got StatusCode %d, Raw %q", respErr.StatusCode, respErr.Raw)
	}
}

func TestDecodeEmptyResponse(t *testing.T) {
	response, body := jsonResponse(http.StatusNoContent, "")
	defer func() { _ = response.Body.Close() }()
	if err := DecodeEmptyResponse(response, http.StatusNoContent); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !body.closed {
		t.Error("response body was not closed")
	}

	failed, _ := jsonResponse(http.StatusBadGateway, htmlBadGateway)
	defer func() { _ = failed.Body.Close() }()
	err := DecodeEmptyResponse(failed, http.StatusNoContent)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("got %T (%v), want *APIError", err, err)
	}
	if !errors.Is(err, ErrInternal) {
		t.Errorf("errors.Is(err, ErrInternal) = false for %v", err)
	}
}

func TestDecodeResponseNilResponse(t *testing.T) {
	if _, err := DecodeResponse[samplePayload](nil, http.StatusOK); err == nil {
		t.Fatal("got nil error for a nil response")
	}
	if err := DecodeEmptyResponse(nil, http.StatusNoContent); err == nil {
		t.Fatal("got nil error for a nil response")
	}
}
