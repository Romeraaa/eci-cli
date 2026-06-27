package client

import "testing"

// sampleHTML mirrors the real __MOONSHINE_STATE__ shape: a grid wrapper object
// (code_a id, no price) plus the line-item objects that carry the price.
const sampleHTML = `<!DOCTYPE html><html><head>
<script>window.__MOONSHINE_STATE__ = {"_internals":{"x":1},"plp":{"results":[
{"code_a":"A53720197","id":"A53720197","title":"wrapper","brand":{"name":"Polo"}},
{"brand":{"name":"Silbon"},"category":"camisas","code_a":"A11111111","gtin":"8400000000001",
 "id":"41860357","name":"Camisa de lino","media":"https://img/x.jpg","eci_provider":"El Corte Inglés",
 "price":{"currency":"EUR","discount":25,"discount_percent":35,"f_price":44.9,"o_price":69.9},"quantity":1},
{"brand":{"name":"El Ganso"},"code_a":"MP_0527762_1050","id":"99999",
 "name":"Camisa oxford","price":{"currency":"EUR","f_price":39.9,"o_price":59.9,"discount_percent":33}}
]},"facets":{"categories":[{"id":"999.1","name":"Moda hombre","count":12}]}};
window.__assetsPath = function(f){ return f; };
</script></head><body></body></html>`

func TestExtractState(t *testing.T) {
	state, err := ExtractState([]byte(sampleHTML))
	if err != nil {
		t.Fatalf("ExtractState: %v", err)
	}
	if state[0] != '{' || state[len(state)-1] != '}' {
		t.Fatalf("state not brace-bounded: %q...%q", state[:1], state[len(state)-1:])
	}
}

func TestExtractStateMissing(t *testing.T) {
	if _, err := ExtractState([]byte("<html>no state here</html>")); err == nil {
		t.Fatal("expected error when marker absent")
	}
}

func TestCollectProducts(t *testing.T) {
	state, err := ExtractState([]byte(sampleHTML))
	if err != nil {
		t.Fatal(err)
	}
	prods, err := CollectProducts(state)
	if err != nil {
		t.Fatal(err)
	}
	// Two line-items carry a price; the wrapper without a price is skipped.
	if len(prods) != 2 {
		t.Fatalf("want 2 products, got %d: %+v", len(prods), prods)
	}
	p := prods[0]
	if p.ID != "A11111111" {
		t.Errorf("ID: want code_a A11111111, got %q", p.ID)
	}
	if p.SKU != "41860357" {
		t.Errorf("SKU: want 41860357, got %q", p.SKU)
	}
	if p.Name != "Camisa de lino" {
		t.Errorf("Name: got %q", p.Name)
	}
	if p.Brand != "Silbon" {
		t.Errorf("Brand: got %q", p.Brand)
	}
	if p.Price != 44.9 || p.OldPrice != 69.9 || p.Discount != 35 {
		t.Errorf("price: got %.2f/%.2f/%d%%", p.Price, p.OldPrice, p.Discount)
	}
	if p.Image != "https://img/x.jpg" {
		t.Errorf("image: got %q", p.Image)
	}
}

func TestCollectCategories(t *testing.T) {
	state, _ := ExtractState([]byte(sampleHTML))
	cats, err := CollectCategories(state)
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 1 || cats[0].Name != "Moda hombre" || cats[0].Count != 12 {
		t.Fatalf("categories: %+v", cats)
	}
}

func TestSearchURL(t *testing.T) {
	got := SearchURL("camisa lino")
	want := "/search-nwx/?s=camisa+lino&stype=text_box"
	if got != want {
		t.Errorf("SearchURL: got %q want %q", got, want)
	}
}
