// Command eci is an unofficial, agent-friendly CLI for elcorteingles.es.
package main

import (
	"fmt"
	"os"

	"github.com/Romeraaa/eci-cli/internal/app"
	"github.com/Romeraaa/eci-cli/internal/auth"
	"github.com/Romeraaa/eci-cli/internal/cart"
	"github.com/Romeraaa/eci-cli/internal/categories"
	"github.com/Romeraaa/eci-cli/internal/product"
	"github.com/Romeraaa/eci-cli/internal/search"
	"github.com/spf13/cobra"
)

// version is overridden at build time via -ldflags.
var version = "dev"

func main() {
	a, err := app.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	root := &cobra.Command{
		Use:           "eci",
		Short:         "CLI no oficial para elcorteingles.es",
		Long:          "eci — CLI no oficial y amigable para agentes para elcorteingles.es.",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	// Global flags, accepted in any position after the subcommand.
	pf := root.PersistentFlags()
	pf.BoolVar(&a.JSON, "json", false, "salida JSON (una línea por resultado) a stdout")
	pf.StringVar(&a.Lang, "lang", a.Lang, "idioma (p.ej. es)")
	pf.IntVar(&a.Limit, "limit", a.Limit, "número máximo de resultados")
	pf.BoolVarP(&a.Verbose, "verbose", "v", false, "logs de peticiones a stderr")

	root.AddCommand(
		search.NewSearchCmd(a),
		search.NewBatchCmd(a),
		product.NewCmd(a),
		categories.NewCmd(a),
		cart.NewCmd(a),
		auth.NewImportHARCmd(a),
		auth.NewImportCurlCmd(a),
		auth.NewSetRefreshCmd(a),
		auth.NewWhoamiCmd(a),
	)

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
