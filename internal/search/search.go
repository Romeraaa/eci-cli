// Package search implements the `search` and `batch` commands.
package search

import (
	"bufio"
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

// NewSearchCmd returns `eci search <query>`.
func NewSearchCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "search <query>",
		Short: "Búsqueda full-text de productos",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := strings.Join(args, " ")
			c, err := a.Client()
			if err != nil {
				return err
			}
			products, _, err := c.Search(query)
			if err != nil {
				if errors.Is(err, client.ErrChallenged) {
					return fmt.Errorf("la búsqueda fue bloqueada por la protección anti-bot (Akamai); reintenta más tarde")
				}
				return err
			}
			products = limit(products, a.Limit)
			return output.Products(os.Stdout, products, a.JSON)
		},
	}
}

// NewBatchCmd returns `eci batch -f <file>` (one query term per line).
func NewBatchCmd(a *app.App) *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:   "batch",
		Short: "Búsqueda masiva: un término por línea de un fichero",
		RunE: func(cmd *cobra.Command, args []string) error {
			terms, err := readTerms(file, args)
			if err != nil {
				return err
			}
			if len(terms) == 0 {
				return errors.New("no hay términos: usa -f <fichero> o pásalos como argumentos")
			}
			c, err := a.Client()
			if err != nil {
				return err
			}
			var failed int
			for _, term := range terms {
				products, _, err := c.Search(term)
				if err != nil {
					failed++
					fmt.Fprintf(os.Stderr, "[%s] error: %v\n", term, err)
					continue
				}
				products = limit(products, a.Limit)
				if a.JSON {
					// Tag each line with its query term for agent consumption.
					if err := writeTagged(term, products); err != nil {
						return err
					}
				} else {
					fmt.Fprintf(os.Stdout, "== %s ==\n", term)
					if err := output.Products(os.Stdout, products, false); err != nil {
						return err
					}
				}
			}
			if failed == len(terms) {
				return fmt.Errorf("todas las búsquedas (%d) fallaron", failed)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "fichero con un término de búsqueda por línea")
	return cmd
}

func limit(p []model.Product, n int) []model.Product {
	if n > 0 && len(p) > n {
		return p[:n]
	}
	return p
}

// readTerms reads terms from a file (one per line, '#' comments allowed) and/or
// from positional args.
func readTerms(file string, args []string) ([]string, error) {
	var terms []string
	terms = append(terms, args...)
	if file == "" {
		return terms, nil
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line != "" {
			terms = append(terms, line)
		}
	}
	return terms, sc.Err()
}

// taggedProduct wraps a product with the query that produced it.
type taggedProduct struct {
	Query string `json:"query"`
	model.Product
}

func writeTagged(term string, products []model.Product) error {
	out := os.Stdout
	for _, p := range products {
		if err := encodeJSONLine(out, taggedProduct{Query: term, Product: p}); err != nil {
			return err
		}
	}
	return nil
}
