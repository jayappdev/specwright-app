package htmlsel

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

const page = `<html><head><title>Shop</title><script>var x = "<p class=price>9</p>"</script></head><body>
<div id="main" class="content wide">
  <h1>Offers</h1>
  <ul class="products">
    <li class="product" data-sku="A-1"><a href="/p/1">Tea</a> <span class="price">4.00</span></li>
    <li class="product sale" data-sku="b-2"><a href="/p/2">Cake</a> <span class="price">6.50</span><span class="badge">-10%</span></li>
    <li class="product" data-sku="A-3"><a href="/p/3">Jam</a> <span class="price">3.20</span></li>
  </ul>
  <p>Shipping is <b>free</b>
     over 50 EUR.</p>
  <p></p>
</div>
<footer lang="en-GB"><a href="/about" rel="nofollow help">About</a></footer>
</body></html>`

func texts(t *testing.T, sel string) []string {
	t.Helper()
	doc, _ := html.Parse(strings.NewReader(page))
	s, err := Compile(sel)
	if err != nil {
		t.Fatalf("%s: %v", sel, err)
	}
	var out []string
	for _, n := range s.All(doc) {
		out = append(out, Text(n))
	}
	return out
}

func TestSelectors(t *testing.T) {
	for sel, want := range map[string]string{
		"li.product a":                      "Tea|Cake|Jam",
		"ul > li > .price":                  "4.00|6.50|3.20",
		"#main h1":                          "Offers",
		".content.wide > h1":                "Offers",
		"li.sale .price, footer a":          "6.50|About",
		"li:first-child a":                  "Tea",
		"li:last-child a":                   "Jam",
		"li:nth-child(2) a":                 "Cake",
		"li:nth-child(odd) a":               "Tea|Jam",
		"li:nth-child(-n+2) a":              "Tea|Cake",
		"li:nth-last-child(1) a":            "Jam",
		"span:last-of-type":                 "4.00|-10%|3.20",
		"span:first-of-type":                "4.00|6.50|3.20",
		"li:not(.sale) a":                   "Tea|Jam",
		"li:has(.badge) a":                  "Cake",
		`li:contains("Jam") .price`:         "3.20",
		"[data-sku^=A] a":                   "Tea|Jam",
		`[data-sku$="2"] a`:                 "Cake",
		"[data-sku*=-] a":                   "Tea|Cake|Jam",
		"[data-sku=B-2 i] a":                "Cake",
		"[rel~=help]":                       "About",
		"[lang|=en] a":                      "About",
		"h1 + ul .price:nth-of-type(1)":     "4.00|6.50|3.20",
		"h1 ~ p":                            "Shipping is free over 50 EUR.|",
		"p:empty":                           "",
		"div p b":                           "free",
		"script":                            "",
		"*[href='/p/2']":                    "Cake",
		"ul.products>li.product:only-child": "",
	} {
		if got := strings.Join(texts(t, sel), "|"); got != want {
			t.Errorf("%s: got %q, want %q", sel, got, want)
		}
	}
}

func TestSelectorErrors(t *testing.T) {
	for sel, want := range map[string]string{
		"":                "missing",
		"li:hover":        ":hover is not supported",
		"p::first-line":   "pseudo-elements",
		"[href":           "expected",
		"li:nth-child(x)": "nth-child(x)",
		"a,":              "missing",
		"div >":           "missing",
		`[a="x]`:          "not closed",
		"li:not(":         "not closed",
		"a $b":            "unexpected",
	} {
		_, err := Compile(sel)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", sel, err, want)
		}
	}
}
