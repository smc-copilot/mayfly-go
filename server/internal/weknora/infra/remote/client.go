package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mayfly-go/internal/weknora/domain/integration"
)

const (
	api             = "/api/v1"
	admin           = api + "/system/admin"
	maxResponseSize = 1 << 20
)

const (
	errAuthFailed    = integration.StatusError("auth_failed")
	errForbidden     = integration.StatusError("forbidden")
	errUnsupported   = integration.StatusError("unsupported")
	errRateLimited   = integration.StatusError("rate_limited")
	errFailed        = integration.StatusError("failed")
	errUnexpected    = integration.StatusError("unexpected")
	errTooLarge      = integration.StatusError("response_too_large")
	errConflict      = integration.StatusError("conflict")
	errNetworkDenied = integration.StatusError("network_denied")
	errTransport     = integration.StatusError("transport_failed")
	errMissingHeader = integration.StatusError("auth_header_missing")
)

type Client struct {
	base url.URL
	http *http.Client
}

var _ integration.Remote = (*Client)(nil)

// New binds the client to one configured destination. Only the operations in
// this package can form request paths. An empty private allowlist denies all
// requests to private networks.
func New(raw string) (*Client, error) {
	base, policy, err := newDestination(raw)
	if err != nil {
		return nil, err
	}
	return &Client{
		base: base,
		http: &http.Client{
			Transport:     policy.transport(),
			Timeout:       10 * time.Second,
			CheckRedirect: refuseRedirect,
		},
	}, nil
}

func refuseRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

type auth struct {
	key, bearer, public, secret string
	tenant                      uint64
}

func apiKey(credential string, tenant uint64) auth {
	return auth{key: credential, tenant: tenant}
}

func userSession(credential string) auth {
	return auth{bearer: credential}
}

func Status(err error) string {
	return integration.Status(err)
}

func (c *Client) request(ctx context.Context, method, endpoint string, query url.Values, credentials auth, payload any) (*http.Response, error) {
	dest := c.base
	dest.Path += endpoint
	dest.RawQuery = query.Encode()
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, errUnexpected
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, dest.String(), body)
	if err != nil {
		return nil, errUnexpected
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch {
	case credentials.key != "":
		req.Header.Set("X-API-Key", credentials.key)
	case credentials.bearer != "":
		req.Header.Set("Authorization", "Bearer "+credentials.bearer)
	case credentials.public != "":
		req.SetBasicAuth(credentials.public, credentials.secret)
	}
	if credentials.tenant != 0 {
		req.Header.Set("X-Tenant-ID", strconv.FormatUint(credentials.tenant, 10))
	}

	res, err := c.http.Do(req)
	if err != nil {
		// Transport errors may contain the configured URL and arbitrary remote
		// text. The caller only needs a safe failure classification.
		if errors.Is(err, errNetworkDenied) {
			return nil, errNetworkDenied
		}
		return nil, errTransport
	}
	return res, nil
}

func (c *Client) call(ctx context.Context, method, endpoint string, query url.Values, credentials auth, payload any, target any) (int, error) {
	res, err := c.request(ctx, method, endpoint, query, credentials, payload)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	status := res.StatusCode
	if status != http.StatusOK && status != http.StatusCreated {
		if status == http.StatusUnauthorized && credentials.key != "" {
			var failure struct {
				Error string `json:"error"`
			}
			if err := decodeJSON(io.LimitReader(res.Body, 4096), &failure); err == nil &&
				failure.Error == "Unauthorized: missing authentication" {
				return status, errMissingHeader
			}
		}
		return status, responseError(status)
	}
	return status, decodeJSON(res.Body, target)
}

func responseError(status int) error {
	switch status {
	case http.StatusUnauthorized:
		return errAuthFailed
	case http.StatusForbidden:
		return errForbidden
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return errUnsupported
	case http.StatusConflict:
		return errConflict
	case http.StatusTooManyRequests:
		return errRateLimited
	default:
		if status >= 500 {
			return errFailed
		}
		return errUnexpected
	}
}

func decodeJSON(reader io.Reader, target any) error {
	return decodeJSONWithLimit(reader, target, errUnexpected)
}

func decodeJSONWithLimit(reader io.Reader, target any, limitError error) error {
	data, err := io.ReadAll(io.LimitReader(reader, maxResponseSize+1))
	if err != nil {
		return errFailed
	}
	defer clear(data)
	if len(data) > maxResponseSize {
		return limitError
	}
	if json.Unmarshal(data, target) != nil {
		return errUnexpected
	}
	return nil
}

// get requires a 200 response even when a remote proxy mistakenly returns
// another nominally successful status for a read.
func (c *Client) get(ctx context.Context, endpoint string, query url.Values, credentials auth, target any) error {
	status, err := c.call(ctx, http.MethodGet, endpoint, query, credentials, nil, target)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return errUnexpected
	}
	return nil
}

func validCredential(credential string) bool {
	if credential == "" || len(credential) > 8192 {
		return false
	}
	for _, ch := range credential {
		if ch < '!' || ch > '~' {
			return false
		}
	}
	return true
}

func validLabel(value string, maximum int) bool {
	if value == "" || len(value) > maximum || strings.TrimSpace(value) != value {
		return false
	}
	for _, ch := range value {
		if ch < ' ' || ch == 0x7f {
			return false
		}
	}
	return true
}
