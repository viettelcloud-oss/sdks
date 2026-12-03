package core

import (
	"errors"
	"net/http"
)

// DecodeResponse reads and closes the body of response, then validates the
// status and decodes the payload as [ParseResponse] does.
//
// The facade calls the raw generated client and passes the response here,
// instead of using the oapi-codegen Parse*Response helpers. Those helpers
// decode a documented error status before the facade can see it, and return a
// bare JSON error when the body is not JSON, for example an HTML page from a
// gateway with Content-Type application/json. Here every 4xx/5xx response
// becomes an [*APIError], whatever the body holds.
func DecodeResponse[T any](response *http.Response, expectedStatus int, otherStatuses ...int) (*T, error) {
	body, err := readAndCloseBody(response)
	if err != nil {
		return nil, err
	}
	return ParseResponse[T](response, body, nil, expectedStatus, otherStatuses...)
}

// DecodeEmptyResponse reads and closes the body of response, then validates
// the status as [ParseEmptyResponse] does.
func DecodeEmptyResponse(response *http.Response, expectedStatus int, otherStatuses ...int) error {
	body, err := readAndCloseBody(response)
	if err != nil {
		return err
	}
	return ParseEmptyResponse(response, body, expectedStatus, otherStatuses...)
}

func readAndCloseBody(response *http.Response) ([]byte, error) {
	if response == nil {
		return nil, errors.New("core: nil HTTP response")
	}
	if response.Body == nil {
		return nil, nil
	}
	defer func() { _ = response.Body.Close() }()
	return ReadResponseBody(response)
}
