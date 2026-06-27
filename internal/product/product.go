// Package product implements the `product` command.
//
// El Corte Inglés product detail pages (PDP) are behind an Akamai bot challenge
// (see DISCOVERY.md), so detail is resolved through the search route, which
// indexes the ECI reference: GET /search-nwx/?s=<id> returns that product.
package product

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Romeraaa/eci-cli/internal/app"
	"github.com/Romeraaa/eci-cli/internal/client"
	"github.com/Romeraaa/eci-cli/internal/model"
	"github.com/Romeraaa/eci-cli/internal/output"
	"github.com/spf13/cobra"
)

// NewCmd returns `eci product <id>`.
func NewCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "product <id>",
		Short: "Detalle de producto + precio (por referencia ECI, p.ej. A53654609)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := strings.TrimSpace(args[0])
			c, err := a.Client()
			if err != nil {
				return err
			}
			products, _, err := c.Search(id)
			if err != nil {
				if errors.Is(err, client.ErrChallenged) {
					return fmt.Errorf("petición bloqueada por la protección anti-bot (Akamai)")
				}
				return err
			}
			p, ok := pick(products, id)
			if !ok {
				return fmt.Errorf("producto %q no encontrado", id)
			}
			return output.ProductDetail(os.Stdout, p, a.JSON)
		},
	}
}

// pick returns the product whose id matches exactly (case-insensitive), falling
// back to the first result when there is no exact id match.
func pick(products []model.Product, id string) (model.Product, bool) {
	if len(products) == 0 {
		return model.Product{}, false
	}
	for _, p := range products {
		if strings.EqualFold(p.ID, id) {
			return p, true
		}
	}
	// If the query was a reference, only an exact match is meaningful.
	if strings.HasPrefix(strings.ToUpper(id), "A") {
		return model.Product{}, false
	}
	return products[0], true
}
