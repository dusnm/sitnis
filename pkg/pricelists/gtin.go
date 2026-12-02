package pricelists

// NormalizeGTIN turns a barcode (GTIN-8, -12, -13 or -14, e.g. an EAN-13)
// into its 14-digit form, so barcodes printed in different lengths
// compare equal. It reports false for anything that doesn't identify one
// product everywhere: not digits, a wrong length or check digit, all
// zeros, or a store-internal number (GTIN-13 prefixes 02, 04 and 2x: a
// shop's own codes for weighed goods, reused by every chain).
func NormalizeGTIN(s string) (string, bool) {
	n := len(s)
	if n != 8 && n != 12 && n != 13 && n != 14 {
		return "", false
	}

	zero := true
	for i := range n {
		if s[i] < '0' || s[i] > '9' {
			return "", false
		}

		if s[i] != '0' {
			zero = false
		}
	}

	if zero {
		return "", false
	}

	g := "00000000000000"[:14-n] + s

	// GS1 check digit: weights 3 and 1 alternate from the rightmost data
	// digit.
	sum := 0
	for i := range 13 {
		d := int(g[i] - '0')
		if i%2 == 0 {
			d *= 3
		}

		sum += d
	}

	if (10-sum%10)%10 != int(g[13]-'0') {
		return "", false
	}

	// Restricted circulation numbers, as a GTIN-13 (g[1:] when g[0] is
	// the GTIN-14 padding zero).
	if g[0] == '0' {
		g13 := g[1:]
		if g13[0] == '2' || g13[:2] == "02" || g13[:2] == "04" {
			return "", false
		}
	}

	return g, true
}
