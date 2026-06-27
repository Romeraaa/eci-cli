// Package output renders results as human-readable text (stdout) or as JSON
// lines for agent consumption. Logs and errors always go to stderr.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Romeraaa/eci-cli/internal/client"
	"github.com/Romeraaa/eci-cli/internal/model"
)

// Products writes products either as JSON lines (one object per line) or a table.
func Products(w io.Writer, products []model.Product, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(w)
		for _, p := range products {
			if err := enc.Encode(p); err != nil {
				return err
			}
		}
		return nil
	}
	if len(products) == 0 {
		fmt.Fprintln(os.Stderr, "Sin resultados.")
		return nil
	}
	for _, p := range products {
		price := fmt.Sprintf("%.2f %s", p.Price, defaultCur(p.Currency))
		if p.OldPrice > 0 && p.OldPrice > p.Price {
			price += fmt.Sprintf("  (antes %.2f, -%d%%)", p.OldPrice, p.Discount)
		}
		fmt.Fprintf(w, "%-11s  %s\n", p.ID, p.Name)
		meta := []string{}
		if p.Brand != "" {
			meta = append(meta, p.Brand)
		}
		meta = append(meta, price)
		fmt.Fprintf(w, "             %s\n", strings.Join(meta, "  ·  "))
		if p.URL != "" {
			fmt.Fprintf(w, "             %s%s\n", client.BaseURL, p.URL)
		}
		fmt.Fprintln(w)
	}
	return nil
}

// ProductDetail prints a single product in detail (or JSON).
func ProductDetail(w io.Writer, p model.Product, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(w).Encode(p)
	}
	fmt.Fprintf(w, "ID:       %s\n", p.ID)
	fmt.Fprintf(w, "Nombre:   %s\n", p.Name)
	if p.Brand != "" {
		fmt.Fprintf(w, "Marca:    %s\n", p.Brand)
	}
	if p.SKU != "" {
		fmt.Fprintf(w, "SKU:      %s\n", p.SKU)
	}
	fmt.Fprintf(w, "Precio:   %.2f %s\n", p.Price, defaultCur(p.Currency))
	if p.OldPrice > 0 && p.OldPrice > p.Price {
		fmt.Fprintf(w, "Antes:    %.2f %s  (-%d%%)\n", p.OldPrice, defaultCur(p.Currency), p.Discount)
	}
	if p.Seller != "" {
		fmt.Fprintf(w, "Vendedor: %s\n", p.Seller)
	}
	if p.URL != "" {
		fmt.Fprintf(w, "URL:      %s%s\n", client.BaseURL, p.URL)
	}
	if p.Image != "" {
		fmt.Fprintf(w, "Imagen:   %s\n", p.Image)
	}
	return nil
}

// Categories writes category facets as JSON lines or text.
func Categories(w io.Writer, cats []model.Category, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(w)
		for _, c := range cats {
			if err := enc.Encode(c); err != nil {
				return err
			}
		}
		return nil
	}
	if len(cats) == 0 {
		fmt.Fprintln(os.Stderr, "Sin categorías.")
		return nil
	}
	for _, c := range cats {
		line := c.Name
		if c.Count > 0 {
			line += fmt.Sprintf(" (%d)", c.Count)
		}
		if c.ID != "" {
			line += "  [" + c.ID + "]"
		}
		fmt.Fprintln(w, line)
	}
	return nil
}

func defaultCur(c string) string {
	if c == "" {
		return "EUR"
	}
	return c
}
