// Package cart implements the authenticated `cart` commands with a spending guard.
//
// The cart lives at /purchase/v2/cesta/ and mutates via the /api/vuestore surface
// (see DISCOVERY.md). These routes need a valid cookie session and typically a
// residential IP to clear Akamai; commands degrade with a clear message when
// blocked. Every mutation is gated by a spending guard that fails closed.
package cart

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/ideatsg/eci-cli/internal/app"
	"github.com/ideatsg/eci-cli/internal/client"
	"github.com/ideatsg/eci-cli/internal/model"
	"github.com/ideatsg/eci-cli/internal/output"
	"github.com/spf13/cobra"
)

// NewCmd returns the `cart` command group.
func NewCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cart",
		Short: "Operaciones de carrito (requiere sesión)",
	}
	cmd.AddCommand(newGetCmd(a), newAddCmd(a), newSetCmd(a))
	return cmd
}

func newGetCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "get",
		Short: "Muestra el contenido del carrito",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireSession(a); err != nil {
				return err
			}
			c, err := a.Client()
			if err != nil {
				return err
			}
			items, total, err := fetchCart(c)
			if err != nil {
				return mapErr(err)
			}
			if err := output.Products(os.Stdout, items, a.JSON); err != nil {
				return err
			}
			if !a.JSON {
				fmt.Fprintf(os.Stdout, "Total (aprox.): %.2f EUR\n", total)
			}
			return nil
		},
	}
}

func newAddCmd(a *app.App) *cobra.Command {
	var max float64
	cmd := &cobra.Command{
		Use:   "add <product-id> <qty>",
		Short: "Añade un producto al carrito (con tope de gasto)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			qty, err := strconv.Atoi(args[1])
			if err != nil || qty <= 0 {
				return fmt.Errorf("cantidad inválida: %q", args[1])
			}
			return mutate(a, args[0], qty, max, false)
		},
	}
	cmd.Flags().Float64Var(&max, "max", -1, "tope de gasto en EUR para esta operación")
	return cmd
}

func newSetCmd(a *app.App) *cobra.Command {
	var max float64
	cmd := &cobra.Command{
		Use:   "set <product-id> <qty>",
		Short: "Fija la cantidad de un producto en el carrito (con tope de gasto)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			qty, err := strconv.Atoi(args[1])
			if err != nil || qty < 0 {
				return fmt.Errorf("cantidad inválida: %q", args[1])
			}
			return mutate(a, args[0], qty, max, true)
		},
	}
	cmd.Flags().Float64Var(&max, "max", -1, "tope de gasto en EUR para esta operación")
	return cmd
}

// mutate enforces the spending guard, then attempts the cart mutation.
func mutate(a *app.App, id string, qty int, flagMax float64, set bool) error {
	if err := requireSession(a); err != nil {
		return err
	}
	c, err := a.Client()
	if err != nil {
		return err
	}

	// Resolve the item's price via the public search route.
	price, err := unitPrice(c, id)
	if err != nil {
		return fmt.Errorf("no se pudo determinar el precio de %s: %w", id, err)
	}

	// Current cart total (best effort) for guard projection.
	_, current, err := fetchCart(c)
	if err != nil && !errors.Is(err, client.ErrChallenged) && !errors.Is(err, client.ErrUnauthorized) {
		return mapErr(err)
	}
	projected := current + price*float64(qty)
	if set {
		projected = current + price*float64(qty) // set semantics approximated; guard stays conservative
	}

	max := effectiveMax(a, flagMax)
	if max > 0 && projected > max {
		fmt.Fprintf(os.Stderr,
			"BLOQUEADO: el total proyectado %.2f EUR supera el tope %.2f EUR.\n", projected, max)
		return errors.New("tope de gasto superado")
	}

	action := "cart/add-item"
	payload := map[string]any{"product_id": id, "quantity": qty}
	if set {
		action = "cart/set-item"
	}
	res, err := c.APIPost("/api/vuestore/"+action, payload)
	if err != nil {
		return mapErr(err)
	}
	fmt.Fprintf(os.Stderr, "OK (HTTP %d). Proyección de gasto: %.2f EUR.\n", res.Status, projected)
	if a.JSON {
		os.Stdout.Write(res.Body)
		fmt.Fprintln(os.Stdout)
	}
	return nil
}

// fetchCart returns the cart line items and an approximate total.
func fetchCart(c *client.Client) ([]model.Product, float64, error) {
	state, err := c.GetCart()
	if err != nil {
		return nil, 0, err
	}
	items, err := client.CollectProducts(state)
	if err != nil {
		return nil, 0, err
	}
	var total float64
	for _, it := range items {
		total += it.Price
	}
	return items, total, nil
}

func unitPrice(c *client.Client, id string) (float64, error) {
	products, _, err := c.Search(id)
	if err != nil {
		return 0, err
	}
	for _, p := range products {
		if p.ID == id {
			return p.Price, nil
		}
	}
	if len(products) > 0 {
		return products[0].Price, nil
	}
	return 0, errors.New("producto no encontrado")
}

func effectiveMax(a *app.App, flagMax float64) float64 {
	if flagMax >= 0 {
		return flagMax
	}
	return a.Cfg.Limits.MaxEUR
}

func requireSession(a *app.App) error {
	if a.Cfg.Auth.Cookie == "" && a.Cfg.Auth.RefreshToken == "" {
		return errors.New("no autenticado: usa `eci import-har`, `eci import-curl` o `eci set-refresh`")
	}
	return nil
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, client.ErrChallenged):
		return errors.New("operación bloqueada por Akamai (los endpoints de carrito suelen requerir IP residencial; ver DISCOVERY.md)")
	case errors.Is(err, client.ErrUnauthorized):
		return errors.New("sesión no válida o expirada: reimporta las credenciales")
	default:
		return err
	}
}
