package auth

import "testing"

func TestParseCurlDoubleQuotes(t *testing.T) {
	cmd := `curl "https://www.elcorteingles.es/api/x" ` +
		`-H "accept: application/json" ` +
		`-H "cookie: _abck=abc; bm_sz=def; session=xyz" ` +
		`-H "authorization: Bearer TOK123"`
	cookie, bearer := parseCurl(cmd)
	if cookie != "_abck=abc; bm_sz=def; session=xyz" {
		t.Errorf("cookie: got %q", cookie)
	}
	if bearer != "TOK123" {
		t.Errorf("bearer: got %q", bearer)
	}
}

func TestParseCurlSingleQuotesAndBFlag(t *testing.T) {
	cmd := `curl 'https://www.elcorteingles.es/' -b 'session=abc; foo=bar'`
	cookie, _ := parseCurl(cmd)
	if cookie != "session=abc; foo=bar" {
		t.Errorf("cookie: got %q", cookie)
	}
}
