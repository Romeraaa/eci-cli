package client

import (
	"fmt"

	"github.com/Romeraaa/eci-cli/internal/model"
)

// Search fetches the SSR search page for query and returns the products parsed
// from its hydration state, plus the raw state JSON (useful for facet/category
// extraction).
func (c *Client) Search(query string) ([]model.Product, []byte, error) {
	body, err := c.GetDocument(SearchURL(query), BaseURL+"/")
	if err != nil {
		return nil, nil, err
	}
	state, err := ExtractState(body)
	if err != nil {
		return nil, nil, fmt.Errorf("parse search results: %w", err)
	}
	products, err := CollectProducts(state)
	if err != nil {
		return nil, state, fmt.Errorf("collect products: %w", err)
	}
	return products, state, nil
}

// CollectCategories walks a hydration state and returns category facet nodes
// (best effort: names + counts from the search "categories" facet).
func CollectCategories(stateJSON []byte) ([]model.Category, error) {
	root, err := decodeOrdered(stateJSON)
	if err != nil {
		return nil, err
	}
	var out []model.Category
	seen := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		switch node := v.(type) {
		case omap:
			for _, e := range node {
				if e.key == "categories" {
					if arr, ok := e.val.([]any); ok {
						for _, it := range arr {
							if co, ok := it.(omap); ok {
								if cat, ok := categoryFrom(co); ok {
									k := cat.Name + "|" + cat.ID
									if !seen[k] {
										seen[k] = true
										out = append(out, cat)
									}
								}
							}
						}
					}
				}
				walk(e.val)
			}
		case []any:
			for _, e := range node {
				walk(e)
			}
		}
	}
	walk(root)
	return out, nil
}

func categoryFrom(o omap) (model.Category, bool) {
	namev, ok := o.get("name")
	if !ok {
		return model.Category{}, false
	}
	name, _ := namev.(string)
	if name == "" {
		return model.Category{}, false
	}
	c := model.Category{Name: name}
	if v, ok := o.get("id"); ok {
		switch id := v.(type) {
		case string:
			c.ID = id
		}
	}
	if v, ok := o.get("slug"); ok {
		c.Slug, _ = v.(string)
	}
	if v, ok := o.get("url"); ok {
		c.URL, _ = v.(string)
	}
	c.Count = int(numField(o, "count"))
	if c.Count == 0 {
		c.Count = int(numField(o, "total"))
	}
	return c, true
}
