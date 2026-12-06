package product

import (
	"regexp"
	"strings"
)

// The amount in "£333.00", "1.299,00 €", "149 KM", "USD 12.50"…
const reAmount = `(\d{1,3}(?:[ .,]\d{3})+(?:[.,]\d{1,2})?|\d+(?:[.,]\d{1,2})?)`

// What shops write for the currency, before or after the amount.
const reCur = `(US\$|\$|£|€|¥|zł|Kč|kn|KM|Km|km|CHF|Fr\.|din\.?|[A-Z]{3})`

var (
	reCurAmount = regexp.MustCompile(reCur + `\s?` + reAmount)
	reAmountCur = regexp.MustCompile(reAmount + `\s?` + reCur + `(?:[^\p{L}]|$)`)
	reNumber    = regexp.MustCompile(`\d+(?:[ .,]\d+)*`)
)

// PriceInText finds the price in a piece of a page someone picked by hand:
// "£333.00", "1.299,00 €", "Now 149 KM", "USD 12.50". The first amount
// written with a currency wins; with no currency anywhere, a text holding a
// single number ("333.00") is that price. Price is normalised ("333.00");
// currency is the ISO code ("" = not written).
func PriceInText(text string) (price, currency string) {
	text = strings.NewReplacer(" ", " ", " ", " ", " ", " ").Replace(text)
	for _, re := range []*regexp.Regexp{reCurAmount, reAmountCur} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			sym, amt := m[1], m[2]
			if re == reAmountCur {
				sym, amt = m[2], m[1]
			}
			cur := CurrencyFromSymbol(sym)
			if cur == "" {
				continue
			}
			if p := NormalizePrice(amt); p != "" && ToMinor(p, 2) > 0 {
				return p, cur
			}
		}
	}
	if nums := reNumber.FindAllString(text, -1); len(nums) == 1 {
		if p := NormalizePrice(nums[0]); p != "" && ToMinor(p, 2) > 0 {
			return p, ""
		}
	}
	return "", ""
}

// Availability reads a shop's own words or schema.org value ("In Stock",
// "OutOfStock") as in_stock | out_of_stock | preorder ("" = unknown).
func Availability(v string) string { return availability(v) }
