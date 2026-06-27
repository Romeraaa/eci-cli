package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// APIResult holds a raw API response.
type APIResult struct {
	Status int
	Body   []byte
}

// doAPI performs an authenticated XHR-style request against the /api/vuestore
// surface. Unlike document navigations, API calls carry fetch/CORS headers and
// the session cookie. These routes require a valid session and pass Akamai only
// from a trusted (often residential) IP; ErrUnauthorized / ErrChallenged are
// returned so callers can degrade gracefully.
func (c *Client) doAPI(method, path string, payload any) (*APIResult, error) {
	c.seed()
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	full := path
	if len(path) > 0 && path[0] == '/' {
		full = BaseURL + path
	}
	req, err := http.NewRequest(method, full, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", c.langHeader())
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", BaseURL)
	req.Header.Set("Referer", BaseURL+"/")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cookie != "" {
		req.Header.Set("Cookie", c.cookie)
	}

	c.throttle()
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := decodeBody(resp)
	if err != nil {
		return nil, err
	}
	if c.verbose {
		c.logger.Printf("%s %s -> %d (%d bytes)", method, path, resp.StatusCode, len(data))
	}
	if looksChallenged(data) {
		return nil, ErrChallenged
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, ErrUnauthorized
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d para %s", resp.StatusCode, path)
	}
	return &APIResult{Status: resp.StatusCode, Body: data}, nil
}

// GetCart fetches the cart page and returns its hydration state JSON.
func (c *Client) GetCart() ([]byte, error) {
	body, err := c.GetDocument("/purchase/v2/cesta/", BaseURL+"/")
	if err != nil {
		return nil, err
	}
	state, err := ExtractState(body)
	if err != nil {
		return nil, fmt.Errorf("parse cesta: %w", err)
	}
	return state, nil
}

// APIGet performs an authenticated GET against an /api/vuestore path.
func (c *Client) APIGet(path string) (*APIResult, error) { return c.doAPI(http.MethodGet, path, nil) }

// APIPost performs an authenticated POST against an /api/vuestore path.
func (c *Client) APIPost(path string, payload any) (*APIResult, error) {
	return c.doAPI(http.MethodPost, path, payload)
}
