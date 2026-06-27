// Package auth implements credential import and inspection.
//
// El Corte Inglés uses cookie-based sessions (see DISCOVERY.md). The durable
// credential is therefore the Cookie header captured from an authenticated
// browser session, imported from a HAR export or a DevTools "Copy as cURL".
package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/Romeraaa/eci-cli/internal/app"
	"github.com/Romeraaa/eci-cli/internal/client"
	"github.com/spf13/cobra"
)

// NewImportHARCmd returns `eci import-har --file <har>`.
func NewImportHARCmd(a *app.App) *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:   "import-har",
		Short: "Extrae la cookie de sesión (y refresh_token) de un fichero .har",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return errors.New("usa --file <fichero.har>")
			}
			cookie, refresh, err := parseHAR(file)
			if err != nil {
				return err
			}
			if cookie == "" && refresh == "" {
				return errors.New("no se encontraron credenciales de elcorteingles.es en el HAR")
			}
			return saveCreds(a, cookie, refresh)
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "ruta al fichero .har exportado de DevTools")
	return cmd
}

// NewImportCurlCmd returns `eci import-curl --file <txt>`.
func NewImportCurlCmd(a *app.App) *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:   "import-curl",
		Short: "Extrae cookie/Bearer de un \"Copy as cURL\" de DevTools",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return errors.New("usa --file <fichero>")
			}
			data, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			cookie, bearer := parseCurl(string(data))
			if cookie == "" && bearer == "" {
				return errors.New("no se encontró cookie ni Bearer en el comando cURL")
			}
			return saveCreds(a, cookie, bearer)
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "fichero con el comando cURL")
	return cmd
}

// NewSetRefreshCmd returns `eci set-refresh <token>`.
func NewSetRefreshCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "set-refresh <token>",
		Short: "Guarda manualmente el refresh_token / token de sesión",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a.Cfg.Auth.RefreshToken = strings.TrimSpace(args[0])
			if err := a.Cfg.Save(); err != nil {
				return err
			}
			fmt.Fprintln(os.Stderr, "refresh_token guardado en config.toml")
			return nil
		},
	}
}

// NewWhoamiCmd returns `eci whoami`.
func NewWhoamiCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Comprueba si hay una sesión válida",
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.Cfg.Auth.Cookie == "" && a.Cfg.Auth.RefreshToken == "" {
				fmt.Fprintln(os.Stderr, "Sin credenciales. Usa import-har / import-curl / set-refresh.")
				return errors.New("no autenticado")
			}
			c, err := a.Client()
			if err != nil {
				return err
			}
			// Best-effort: hit the cart route; a non-challenged 200 implies a live session.
			_, err = c.GetDocument("/purchase/v2/cesta/", client.BaseURL+"/")
			if err != nil {
				if errors.Is(err, client.ErrChallenged) {
					fmt.Fprintln(os.Stderr, "Credenciales presentes, pero la verificación fue bloqueada por Akamai")
					fmt.Fprintln(os.Stderr, "(los endpoints autenticados suelen requerir IP residencial; ver DISCOVERY.md).")
					return nil
				}
				return fmt.Errorf("sesión no válida: %w", err)
			}
			fmt.Fprintln(os.Stderr, "Sesión válida.")
			return nil
		},
	}
}

func saveCreds(a *app.App, cookie, refresh string) error {
	if cookie != "" {
		a.Cfg.Auth.Cookie = cookie
	}
	if refresh != "" {
		a.Cfg.Auth.RefreshToken = refresh
	}
	if err := a.Cfg.Save(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Credenciales guardadas (cookie=%v, token=%v).\n", cookie != "", refresh != "")
	return nil
}

// --- HAR parsing ---

type har struct {
	Log struct {
		Entries []struct {
			Request struct {
				URL     string `json:"url"`
				Headers []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"headers"`
			} `json:"request"`
			Response struct {
				Content struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"response"`
		} `json:"entries"`
	} `json:"log"`
}

var refreshRe = regexp.MustCompile(`"refresh_token"\s*:\s*"([^"]+)"`)

// parseHAR returns the longest Cookie header sent to elcorteingles.es and any
// refresh_token seen in a response body.
func parseHAR(file string) (cookie, refresh string, err error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", "", err
	}
	var h har
	if err := json.Unmarshal(data, &h); err != nil {
		return "", "", fmt.Errorf("HAR inválido: %w", err)
	}
	for _, e := range h.Log.Entries {
		if !strings.Contains(e.Request.URL, "elcorteingles.es") {
			continue
		}
		for _, hd := range e.Request.Headers {
			if strings.EqualFold(hd.Name, "cookie") && len(hd.Value) > len(cookie) {
				cookie = hd.Value
			}
		}
		if refresh == "" {
			if m := refreshRe.FindStringSubmatch(e.Response.Content.Text); m != nil {
				refresh = m[1]
			}
		}
	}
	return cookie, refresh, nil
}

// --- cURL parsing ---

// RE2 has no backreferences, so single- and double-quoted forms are matched
// separately.
var (
	curlHeaderSQ = regexp.MustCompile(`-H\s+'([^']*)'`)
	curlHeaderDQ = regexp.MustCompile(`-H\s+"([^"]*)"`)
	curlCookieSQ = regexp.MustCompile(`(?i)(?:-b|--cookie)\s+'([^']*)'`)
	curlCookieDQ = regexp.MustCompile(`(?i)(?:-b|--cookie)\s+"([^"]*)"`)
)

// parseCurl extracts a Cookie header and/or Bearer token from a copied cURL.
func parseCurl(s string) (cookie, bearer string) {
	var headers []string
	for _, m := range curlHeaderSQ.FindAllStringSubmatch(s, -1) {
		headers = append(headers, m[1])
	}
	for _, m := range curlHeaderDQ.FindAllStringSubmatch(s, -1) {
		headers = append(headers, m[1])
	}
	for _, h := range headers {
		lower := strings.ToLower(h)
		switch {
		case strings.HasPrefix(lower, "cookie:"):
			cookie = strings.TrimSpace(h[len("cookie:"):])
		case strings.HasPrefix(lower, "authorization:"):
			v := strings.TrimSpace(h[len("authorization:"):])
			bearer = strings.TrimSpace(strings.TrimPrefix(v, "Bearer"))
		}
	}
	if cookie == "" {
		if m := curlCookieSQ.FindStringSubmatch(s); m != nil {
			cookie = m[1]
		} else if m := curlCookieDQ.FindStringSubmatch(s); m != nil {
			cookie = m[1]
		}
	}
	return cookie, bearer
}
