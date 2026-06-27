// Package client is the HTTP layer that talks to elcorteingles.es.
//
// El Corte Inglés sits behind Akamai Bot Manager (see DISCOVERY.md). The catalog
// search route /search-nwx/ is served anonymously to clients that look like a real
// browser navigation: a full Chrome User-Agent, document-style Sec-Fetch headers,
// brotli/gzip, and a persistent cookie jar seeded from the homepage. This client
// reproduces that exactly and refuses to send XHR-style headers, which escalate to
// a crypto challenge.
package client

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// BaseURL is the public storefront origin.
	BaseURL = "https://www.elcorteingles.es"
	// DefaultUA mirrors the ECI web client (verified during discovery).
	DefaultUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
		"(KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
)

// ErrChallenged is returned when Akamai serves a bot-verification interstitial
// instead of the requested document. Callers treat this as "blocked, skip".
var ErrChallenged = errors.New("request blocked by Akamai bot challenge")

// ErrUnauthorized signals a missing/expired session for authenticated routes.
var ErrUnauthorized = errors.New("unauthorized: missing or expired session")

// Options configures a Client.
type Options struct {
	UserAgent string
	Lang      string
	Cookie    string        // raw Cookie header for authenticated routes
	RateLimit time.Duration // minimum spacing between requests (default 1s)
	MaxRetry  int           // retries on 403/429 (default 2)
	Verbose   bool          // log requests to stderr
	Timeout   time.Duration
}

// Client is a browser-imitating HTTP client with a cookie jar and rate limiting.
type Client struct {
	hc        *http.Client
	ua        string
	lang      string
	cookie    string
	rate      time.Duration
	maxRetry  int
	verbose   bool
	last      time.Time
	seeded    bool
	logger    *log.Logger
}

// New builds a Client. It never returns nil without an error.
func New(opts Options) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	if opts.UserAgent == "" {
		opts.UserAgent = DefaultUA
	}
	if opts.Lang == "" {
		opts.Lang = "es"
	}
	if opts.RateLimit == 0 {
		opts.RateLimit = time.Second
	}
	if opts.MaxRetry == 0 {
		opts.MaxRetry = 2
	}
	if opts.Timeout == 0 {
		opts.Timeout = 30 * time.Second
	}
	return &Client{
		hc:       &http.Client{Jar: jar, Timeout: opts.Timeout},
		ua:       opts.UserAgent,
		lang:     opts.Lang,
		cookie:   opts.Cookie,
		rate:     opts.RateLimit,
		maxRetry: opts.MaxRetry,
		verbose:  opts.Verbose,
		logger:   log.New(io.Discard, "", 0),
	}, nil
}

// SetVerboseLogger routes request logs to w (typically os.Stderr).
func (c *Client) SetVerboseLogger(w io.Writer) {
	c.verbose = true
	c.logger = log.New(w, "[eci] ", 0)
}

func (c *Client) throttle() {
	if !c.last.IsZero() {
		if wait := c.rate - time.Since(c.last); wait > 0 {
			time.Sleep(wait)
		}
	}
	c.last = time.Now()
}

// langHeader returns an Accept-Language string for the configured language.
func (c *Client) langHeader() string {
	l := strings.ToLower(c.lang)
	switch l {
	case "es", "":
		return "es-ES,es;q=0.9,en;q=0.8"
	default:
		return fmt.Sprintf("%s-%s,%s;q=0.9,es;q=0.8,en;q=0.7", l, strings.ToUpper(l), l)
	}
}

// documentHeaders applies the browser navigation headers that pass Akamai.
func (c *Client) documentHeaders(req *http.Request, referer, fetchSite string) {
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Accept",
		"text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	req.Header.Set("Accept-Language", c.langHeader())
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-Site", fetchSite)
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	req.Header.Set("Sec-CH-UA", `"Chromium";v="126", "Google Chrome";v="126", "Not.A/Brand";v="24"`)
	req.Header.Set("Sec-CH-UA-Mobile", "?0")
	req.Header.Set("Sec-CH-UA-Platform", `"Windows"`)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if c.cookie != "" {
		req.Header.Set("Cookie", c.cookie)
	}
}

// seed performs a one-time homepage GET so the jar holds Akamai session cookies
// before any protected route is requested.
func (c *Client) seed() {
	if c.seeded {
		return
	}
	c.seeded = true // set first so a failed seed doesn't loop
	req, err := http.NewRequest(http.MethodGet, BaseURL+"/", nil)
	if err != nil {
		return
	}
	c.documentHeaders(req, "", "none")
	c.throttle()
	resp, err := c.hc.Do(req)
	if err != nil {
		return
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if c.verbose {
		c.logger.Printf("seed GET / -> %d", resp.StatusCode)
	}
}

// looksChallenged reports whether body is an Akamai bot interstitial rather than
// the requested document.
func looksChallenged(body []byte) bool {
	if len(body) > 8000 { // real pages are tens of KB; challenges are ~1-2 KB
		return false
	}
	s := string(body)
	return strings.Contains(s, "bm-verify") ||
		strings.Contains(s, "Challenge Validation") ||
		strings.Contains(s, "/akam/challenge/") ||
		strings.Contains(s, "_sec/verify")
}

// GetDocument fetches a storefront path as a browser navigation and returns the
// decoded body. It seeds the session, throttles, retries on 403/429 (honoring
// Retry-After), and maps bot interstitials to ErrChallenged.
func (c *Client) GetDocument(path, referer string) ([]byte, error) {
	c.seed()
	full := path
	if strings.HasPrefix(path, "/") {
		full = BaseURL + path
	}
	fetchSite := "same-origin"
	if referer == "" {
		fetchSite = "none"
	}

	var lastErr error
	for attempt := 0; attempt <= c.maxRetry; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * 2 * time.Second
			if c.verbose {
				c.logger.Printf("retry %d after %s", attempt, backoff)
			}
			time.Sleep(backoff)
		}
		req, err := http.NewRequest(http.MethodGet, full, nil)
		if err != nil {
			return nil, err
		}
		c.documentHeaders(req, referer, fetchSite)
		c.throttle()
		resp, err := c.hc.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, err := decodeBody(resp)
		resp.Body.Close()
		if c.verbose {
			c.logger.Printf("GET %s -> %d (%d bytes)", path, resp.StatusCode, len(body))
		}
		if err != nil {
			lastErr = err
			continue
		}

		switch {
		case resp.StatusCode == http.StatusOK:
			if looksChallenged(body) {
				lastErr = ErrChallenged
				continue
			}
			return body, nil
		case resp.StatusCode == http.StatusTooManyRequests,
			resp.StatusCode == http.StatusForbidden,
			resp.StatusCode == http.StatusServiceUnavailable:
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				if secs, err := strconv.Atoi(strings.TrimSpace(ra)); err == nil {
					time.Sleep(time.Duration(secs) * time.Second)
				}
			}
			lastErr = fmt.Errorf("HTTP %d for %s", resp.StatusCode, path)
			if looksChallenged(body) {
				lastErr = ErrChallenged
			}
			continue
		default:
			return nil, fmt.Errorf("HTTP %d for %s", resp.StatusCode, path)
		}
	}
	if lastErr == nil {
		lastErr = errors.New("request failed")
	}
	return nil, lastErr
}

// SearchURL builds the SSR search path for a query term.
func SearchURL(query string) string {
	v := url.Values{}
	v.Set("s", query)
	v.Set("stype", "text_box")
	return "/search-nwx/?" + v.Encode()
}
