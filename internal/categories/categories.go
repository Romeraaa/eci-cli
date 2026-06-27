// Package categories implements the `categories` command.
//
// Category browse pages (/<cat>/<subcat>/) are behind an Akamai bot challenge
// (see DISCOVERY.md), so the category tree is derived from the facets embedded in
// search results, and the homepage navigation state. Listing the products of a
// category is attempted via its path and degrades gracefully when challenged.
package categories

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

// NewCmd returns `eci categories`.
func NewCmd(a *app.App) *cobra.Command {
	var id, query string
	cmd := &cobra.Command{
		Use:   "categories",
		Short: "Árbol de categorías (facetas) o productos de una categoría",
		Long: "Muestra el árbol de categorías derivado de las facetas de búsqueda.\n" +
			"Con --query muestra las facetas de esa búsqueda.\n" +
			"Con --id <path> intenta listar los productos de una categoría (puede estar\n" +
			"bloqueado por la protección anti-bot; ver DISCOVERY.md).",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.Client()
			if err != nil {
				return err
			}
			if id != "" {
				return listCategoryProducts(a, c, id)
			}
			return listCategoryTree(a, c, query)
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "ruta/slug de la categoría a listar (p.ej. moda-hombre/camisas)")
	cmd.Flags().StringVar(&query, "query", "", "deriva las categorías de las facetas de esta búsqueda")
	return cmd
}

func listCategoryTree(a *app.App, c *client.Client, query string) error {
	var state []byte
	var err error
	if query != "" {
		_, state, err = c.Search(query)
	} else {
		// Default: a broad term tends to surface the top-level facet tree.
		_, state, err = c.Search("ropa")
	}
	if err != nil {
		if errors.Is(err, client.ErrChallenged) {
			return fmt.Errorf("petición bloqueada por la protección anti-bot (Akamai)")
		}
		return err
	}
	cats, err := client.CollectCategories(state)
	if err != nil {
		return err
	}
	if a.Limit > 0 && len(cats) > a.Limit {
		cats = cats[:a.Limit]
	}
	return output.Categories(os.Stdout, cats, a.JSON)
}

func listCategoryProducts(a *app.App, c *client.Client, id string) error {
	path := "/" + strings.Trim(id, "/") + "/"
	body, err := c.GetDocument(path, client.BaseURL+"/")
	if err != nil {
		if errors.Is(err, client.ErrChallenged) {
			return fmt.Errorf("la navegación de categorías está bloqueada por Akamai; "+
				"usa `eci search` o `eci categories --query <término>` en su lugar (ver DISCOVERY.md)")
		}
		return err
	}
	state, err := client.ExtractState(body)
	if err != nil {
		return fmt.Errorf("parse categoría: %w", err)
	}
	products, err := client.CollectProducts(state)
	if err != nil {
		return err
	}
	products = limit(products, a.Limit)
	return output.Products(os.Stdout, products, a.JSON)
}

func limit(p []model.Product, n int) []model.Product {
	if n > 0 && len(p) > n {
		return p[:n]
	}
	return p
}
