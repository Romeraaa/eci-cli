// Package model holds the shared data types emitted by the CLI.
package model

// Product is the normalized view of an El Corte Inglés catalog item, flattened
// from the deeply-nested __MOONSHINE_STATE__ blob embedded in search pages.
type Product struct {
	ID       string  `json:"id"`                 // ECI reference, e.g. "A53654609"
	Name     string  `json:"name"`               //
	Brand    string  `json:"brand,omitempty"`    //
	SKU      string  `json:"sku,omitempty"`      //
	Seller   string  `json:"seller,omitempty"`   //
	Price    float64 `json:"price"`              // final price (after discount)
	OldPrice float64 `json:"old_price,omitempty"`// list price, when discounted
	Discount int     `json:"discount_pct,omitempty"`
	Currency string  `json:"currency,omitempty"`
	URL      string  `json:"url,omitempty"`      // path relative to the site root
	Image    string  `json:"image,omitempty"`
}

// Category is a node of the navigation / facet tree.
type Category struct {
	ID       string     `json:"id,omitempty"`
	Name     string     `json:"name"`
	Slug     string     `json:"slug,omitempty"`
	URL      string     `json:"url,omitempty"`
	Count    int        `json:"count,omitempty"`
	Children []Category `json:"children,omitempty"`
}
