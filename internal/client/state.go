package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/Romeraaa/eci-cli/internal/model"
)

// stateMarker precedes the hydration blob in every SSR page.
var stateMarker = []byte("window.__MOONSHINE_STATE__")

// idPattern matches ECI product references, e.g. "A53654609".
var idPattern = regexp.MustCompile(`^A\d{5,}$`)

// ExtractState pulls the JSON object assigned to window.__MOONSHINE_STATE__ out of
// an SSR HTML page by brace-matching from the first '{' after the marker, so it is
// resilient to whatever follows the assignment.
func ExtractState(html []byte) ([]byte, error) {
	i := bytes.Index(html, stateMarker)
	if i < 0 {
		return nil, errors.New("__MOONSHINE_STATE__ not found in response")
	}
	// Find the '{' that opens the object (skip past " = ").
	j := bytes.IndexByte(html[i:], '{')
	if j < 0 {
		return nil, errors.New("malformed state: no opening brace")
	}
	start := i + j
	depth := 0
	inStr := false
	esc := false
	for k := start; k < len(html); k++ {
		ch := html[k]
		if inStr {
			switch {
			case esc:
				esc = false
			case ch == '\\':
				esc = true
			case ch == '"':
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return html[start : k+1], nil
			}
		}
	}
	return nil, errors.New("malformed state: unbalanced braces")
}

// --- ordered JSON model (preserves document order so search relevance is kept) ---

type kv struct {
	key string
	val any
}

type omap []kv

func (o omap) get(key string) (any, bool) {
	for _, e := range o {
		if e.key == key {
			return e.val, true
		}
	}
	return nil, false
}

// decodeOrdered parses JSON into a structure where objects keep their key order.
func decodeOrdered(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return decodeValue(dec)
}

func decodeValue(dec *json.Decoder) (any, error) {
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return t, nil // string, json.Number, bool, nil
	}
	switch delim {
	case '{':
		var o omap
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, _ := kt.(string)
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			o = append(o, kv{key, v})
		}
		if _, err := dec.Token(); err != nil { // consume '}'
			return nil, err
		}
		return o, nil
	case '[':
		var arr []any
		for dec.More() {
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		if _, err := dec.Token(); err != nil { // consume ']'
			return nil, err
		}
		return arr, nil
	}
	return nil, errors.New("unexpected delimiter")
}

// CollectProducts walks the hydration state in document order and returns unique
// purchasable products, deduped by ECI reference.
//
// In __MOONSHINE_STATE__ the items that carry a real price are "line-item" style
// objects with a price{f_price} sub-object, a name, and a code_a ECI reference
// (id holds the numeric SKU). We target those rather than the grid wrapper
// objects, which omit the price.
func CollectProducts(stateJSON []byte) ([]model.Product, error) {
	root, err := decodeOrdered(stateJSON)
	if err != nil {
		return nil, err
	}
	var out []model.Product
	seen := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		switch node := v.(type) {
		case omap:
			if p, ok := productFrom(node); ok {
				key := p.ID
				if key == "" {
					key = p.SKU
				}
				if key != "" && !seen[key] {
					seen[key] = true
					out = append(out, p)
				}
			}
			for _, e := range node {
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

// productFrom converts an ordered object into a Product if it has the line-item
// signature: a price{f_price} sub-object and a name.
func productFrom(o omap) (model.Product, bool) {
	pricev, ok := o.get("price")
	priceObj, isObj := pricev.(omap)
	if !ok || !isObj {
		return model.Product{}, false
	}
	if _, hasF := priceObj.get("f_price"); !hasF {
		return model.Product{}, false
	}
	name := strField(o, "name")
	if name == "" {
		name = strField(o, "title")
	}
	if strings.TrimSpace(name) == "" {
		return model.Product{}, false
	}

	p := model.Product{Name: name}
	// ID: prefer the ECI reference (code_a, e.g. "A53654609").
	p.ID = strField(o, "code_a")
	sku := strField(o, "id")
	if p.ID == "" {
		p.ID = strField(o, "reference")
	}
	if p.ID == "" {
		p.ID = sku
	}
	p.SKU = sku
	if p.SKU == "" {
		p.SKU = strField(o, "gtin")
	}

	p.Price = numField(priceObj, "f_price")
	p.OldPrice = numField(priceObj, "o_price")
	p.Discount = int(numField(priceObj, "discount_percent"))
	if cur, ok := priceObj.get("currency"); ok {
		p.Currency, _ = cur.(string)
	}
	if b, ok := o.get("brand"); ok {
		if bo, ok := b.(omap); ok {
			p.Brand = strField(bo, "name")
		} else if bs, ok := b.(string); ok {
			p.Brand = bs
		}
	}
	p.Seller = strField(o, "seller")
	if p.Seller == "" {
		p.Seller = strField(o, "eci_provider")
	}
	for _, k := range []string{"url", "_uri", "share_url"} {
		if u := strField(o, k); u != "" {
			p.URL = u
			break
		}
	}
	p.Image = imageFrom(o)
	return p, true
}

func strField(o omap, key string) string {
	if v, ok := o.get(key); ok {
		s, _ := v.(string)
		return s
	}
	return ""
}

func numField(o omap, key string) float64 {
	v, ok := o.get(key)
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case json.Number:
		f, _ := n.Float64()
		return f
	case float64:
		return n
	case string:
		var f float64
		if _, err := jsonUnmarshalNumber(n, &f); err == nil {
			return f
		}
	}
	return 0
}

func jsonUnmarshalNumber(s string, f *float64) (bool, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return false, errors.New("empty")
	}
	err := json.Unmarshal([]byte(s), f)
	return err == nil, err
}

// imageFrom extracts a best-effort image URL from a product's image/media object.
func imageFrom(o omap) string {
	imgv, ok := o.get("image")
	if !ok {
		imgv, ok = o.get("media")
	}
	if !ok {
		return ""
	}
	if s, ok := imgv.(string); ok {
		return s
	}
	img, ok := imgv.(omap)
	if !ok {
		return ""
	}
	if s, ok := img.get("default_source"); ok {
		if str, ok := s.(string); ok && str != "" {
			return str
		}
	}
	if sv, ok := img.get("sources"); ok {
		if src, ok := sv.(omap); ok {
			for _, key := range []string{"medium", "big", "small", "zoom"} {
				if u, ok := src.get(key); ok {
					if str, ok := u.(string); ok && str != "" {
						return str
					}
				}
			}
		}
	}
	return ""
}
