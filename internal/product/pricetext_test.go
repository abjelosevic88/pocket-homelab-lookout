package product

import "testing"

func TestPriceInText(t *testing.T) {
	for _, c := range []struct{ in, price, cur string }{
		{"£333.00", "333.00", "GBP"},
		{"  £333.00\n", "333.00", "GBP"},
		{"1.299,00 €", "1299.00", "EUR"},
		{"1 299,00 €", "1299.00", "EUR"},
		{"Now 149 KM", "149", "BAM"},
		{"USD 12.50", "12.50", "USD"},
		{"$1,299.99", "1299.99", "USD"},
		{"Qty 3 £10.00", "10.00", "GBP"},
		{"-15% £333.00 RRP: £399.99", "333.00", "GBP"},
		{"333.00", "333.00", ""},
		{"333.", "333", ""},
		{"In stock", "", ""},
		{"2 for 10", "", ""},
		{"Size 42 is 59,90 EUR", "59.90", "EUR"},
	} {
		p, cur := PriceInText(c.in)
		if p != c.price || cur != c.cur {
			t.Errorf("PriceInText(%q) = %q %q, want %q %q", c.in, p, cur, c.price, c.cur)
		}
	}
}
