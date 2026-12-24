package frame

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"strings"
)

// CurrencyMinorScale returns the ISO 4217 minor-unit exponent (0, 2, 3, or 4).
func CurrencyMinorScale(code string) int {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW",
		"PYG", "RWF", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	case "CLF", "UYW":
		return 4
	default:
		return 2
	}
}

var iso4217Currencies = map[string]bool{
	"AED": true, "AFN": true, "ALL": true, "AMD": true, "ANG": true, "AOA": true,
	"ARS": true, "AUD": true, "AWG": true, "AZN": true, "BAM": true, "BBD": true,
	"BDT": true, "BGN": true, "BHD": true, "BIF": true, "BMD": true, "BND": true,
	"BOB": true, "BOV": true, "BRL": true, "BSD": true, "BTN": true, "BWP": true,
	"BYN": true, "BZD": true, "CAD": true, "CDF": true, "CHE": true, "CHF": true,
	"CHW": true, "CLF": true, "CLP": true, "CNY": true, "COP": true, "COU": true,
	"CRC": true, "CUC": true, "CUP": true, "CVE": true, "CZK": true, "DJF": true,
	"DKK": true, "DOP": true, "DZD": true, "EGP": true, "ERN": true, "ETB": true,
	"EUR": true, "FJD": true, "FKP": true, "GBP": true, "GEL": true, "GHS": true,
	"GIP": true, "GMD": true, "GNF": true, "GTQ": true, "GYD": true, "HKD": true,
	"HNL": true, "HRK": true, "HTG": true, "HUF": true, "IDR": true, "ILS": true,
	"INR": true, "IQD": true, "IRR": true, "ISK": true, "JMD": true, "JOD": true,
	"JPY": true, "KES": true, "KGS": true, "KHR": true, "KMF": true, "KPW": true,
	"KRW": true, "KWD": true, "KYD": true, "KZT": true, "LAK": true, "LBP": true,
	"LKR": true, "LRD": true, "LSL": true, "LYD": true, "MAD": true, "MDL": true,
	"MGA": true, "MKD": true, "MMK": true, "MNT": true, "MOP": true, "MRU": true,
	"MUR": true, "MVR": true, "MWK": true, "MXN": true, "MXV": true, "MYR": true,
	"MZN": true, "NAD": true, "NGN": true, "NIO": true, "NOK": true, "NPR": true,
	"NZD": true, "OMR": true, "PAB": true, "PEN": true, "PGK": true, "PHP": true,
	"PKR": true, "PLN": true, "PYG": true, "QAR": true, "RON": true, "RSD": true,
	"RUB": true, "RWF": true, "SAR": true, "SBD": true, "SCR": true, "SDG": true,
	"SEK": true, "SGD": true, "SHP": true, "SLE": true, "SLL": true, "SOS": true,
	"SRD": true, "SSP": true, "STN": true, "SVC": true, "SYP": true, "SZL": true,
	"THB": true, "TJS": true, "TMT": true, "TND": true, "TOP": true, "TRY": true,
	"TTD": true, "TWD": true, "TZS": true, "UAH": true, "UGX": true, "USD": true,
	"USN": true, "UYI": true, "UYU": true, "UYW": true, "UZS": true, "VED": true,
	"VES": true, "VND": true, "VUV": true, "WST": true, "XAF": true, "XCD": true,
	"XCG": true, "XDR": true, "XOF": true, "XPF": true, "YER": true, "ZAR": true,
	"ZMW": true, "ZWL": true,
}

// IsValidISOCurrency reports whether code is a recognized ISO 4217 alphabetic currency code.
func IsValidISOCurrency(code string) bool {
	return iso4217Currencies[strings.ToUpper(strings.TrimSpace(code))]
}

func previewNumericRaw(raw string) string {
	s := strings.TrimSpace(raw)
	count := 0
	for i := range s {
		if count == 24 {
			return s[:i] + "..."
		}
		count++
	}
	return s
}

// ParseDecimalScaled parses an integer or decimal string into val * 10^scale using strict int64 arithmetic.
func ParseDecimalScaled(raw string, scale int) (int64, error) {
	return parseDecimalScaled(raw, scale, false)
}

func parseDecimalScaled(raw string, scale int, strictPrecision bool) (int64, error) {
	if scale < 0 || scale > 10 {
		return 0, fmt.Errorf("invalid decimal scale %d", scale)
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, errors.New("empty numeric value")
	}
	neg := false
	switch s[0] {
	case '-':
		neg = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	if s == "" {
		return 0, errors.New("missing digits")
	}

	var intPart, fracPart string
	dotIdx := strings.IndexByte(s, '.')
	if dotIdx < 0 {
		if strings.IndexByte(s, ',') >= 0 {
			return 0, fmt.Errorf("unexpected comma in numeric value %q", previewNumericRaw(raw))
		}
		intPart = s
	} else {
		intPart = s[:dotIdx]
		fracPart = s[dotIdx+1:]
		if strings.IndexByte(fracPart, '.') >= 0 || strings.IndexByte(fracPart, ',') >= 0 {
			return 0, fmt.Errorf("multiple decimal separators in %q", previewNumericRaw(raw))
		}
	}

	if intPart == "" && fracPart == "" {
		return 0, fmt.Errorf("invalid numeric value %q", previewNumericRaw(raw))
	}

	var acc int64
	for i := 0; i < len(intPart); i++ {
		c := intPart[i]
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("invalid digit %q in %q", c, previewNumericRaw(raw))
		}
		d := int64(c - '0')
		if acc > (math.MaxInt64-d)/10 {
			return 0, fmt.Errorf("integer overflow parsing %q", previewNumericRaw(raw))
		}
		acc = acc*10 + d
	}

	for i := 0; i < scale; i++ {
		var d int64
		if i < len(fracPart) {
			c := fracPart[i]
			if c < '0' || c > '9' {
				return 0, fmt.Errorf("invalid fractional digit %q in %q", c, previewNumericRaw(raw))
			}
			d = int64(c - '0')
		}
		if acc > (math.MaxInt64-d)/10 {
			return 0, fmt.Errorf("scale overflow parsing %q", previewNumericRaw(raw))
		}
		acc = acc*10 + d
	}

	for i := scale; i < len(fracPart); i++ {
		c := fracPart[i]
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("invalid fractional digit %q in %q", c, previewNumericRaw(raw))
		}
		if strictPrecision && c != '0' {
			return 0, fmt.Errorf("non-zero sub-minor digit for scale %d in %q", scale, previewNumericRaw(raw))
		}
	}
	if !strictPrecision && len(fracPart) > scale && fracPart[scale] >= '5' {
		if acc == math.MaxInt64 {
			return 0, fmt.Errorf("rounding overflow parsing %q", previewNumericRaw(raw))
		}
		acc++
	}

	if neg {
		return -acc, nil
	}
	return acc, nil
}

// FormatDecimalScaled formats a scaled int64 value with fixed fractional width.
// Scales outside [1, 18] are safely handled without uint64 overflow, divide-by-zero, or unbounded loops.
func FormatDecimalScaled(val int64, scale int) string {
	if scale <= 0 {
		return strconv.FormatInt(val, 10)
	}
	if scale > 18 {
		scale = 18
	}
	var pow10 = [19]uint64{
		1,
		10,
		100,
		1_000,
		10_000,
		100_000,
		1_000_000,
		10_000_000,
		100_000_000,
		1_000_000_000,
		10_000_000_000,
		100_000_000_000,
		1_000_000_000_000,
		10_000_000_000_000,
		100_000_000_000_000,
		1_000_000_000_000_000,
		10_000_000_000_000_000,
		100_000_000_000_000_000,
		1_000_000_000_000_000_000,
	}
	neg := val < 0
	var mag uint64
	if neg {
		mag = uint64(-(val + 1)) + 1
	} else {
		mag = uint64(val)
	}
	pow := pow10[scale]
	whole := mag / pow
	frac := mag % pow

	var stackBuf [48]byte
	b := stackBuf[:0]
	if neg {
		b = append(b, '-')
	}
	b = strconv.AppendUint(b, whole, 10)
	b = append(b, '.')
	start := len(b)
	b = b[:start+scale]
	for i := scale - 1; i >= 0; i-- {
		b[start+i] = byte('0' + frac%10)
		frac /= 10
	}
	return string(b)
}

// ParseScaledE4 parses a 1e-4 scaled value (units or unit cost),
// rejecting non-zero digits past 4 fractional places.
func ParseScaledE4(raw string) (int64, error) {
	return parseDecimalScaled(raw, 4, true)
}

// FormatScaledE4 formats a 1e-4 scaled int64 (e.g. 24000 -> "2.4000").
func FormatScaledE4(val int64) string {
	return FormatDecimalScaled(val, 4)
}

// ParseScaledE6 parses a 1e-6 scaled value (tax rates, e.g. 0.20 -> 200000).
func ParseScaledE6(raw string) (int64, error) {
	return ParseDecimalScaled(raw, 6)
}

// FormatScaledE6 formats a 1e-6 scaled int64.
func FormatScaledE6(val int64) string {
	return FormatDecimalScaled(val, 6)
}

// ParseScaledE10 parses a 1e-10 scaled tax rate (LEDES XML TaxRateDecimal fractionDigits=10),
// rejecting non-zero digits past 10 fractional places.
func ParseScaledE10(raw string) (int64, error) {
	return parseDecimalScaled(raw, 10, true)
}

// FormatScaledE10 formats a 1e-10 scaled int64.
func FormatScaledE10(val int64) string {
	return FormatDecimalScaled(val, 10)
}

// RateE10ToE6 rounds a 1e-10 scaled tax rate to 1e-6 using half-up rounding.
func RateE10ToE6(rateE10 int64) int64 {
	if rateE10 == 0 {
		return 0
	}
	neg := rateE10 < 0
	mag := absUint64(rateE10)
	q := mag / 10_000
	if mag%10_000 >= 5_000 {
		q++
	}
	if neg {
		return -int64(q)
	}
	return int64(q)
}

// EffectiveTaxRateE10 returns rateE10 when populated, otherwise scales rateE6 * 10000.
func EffectiveTaxRateE10(rateE10, rateE6 int64) int64 {
	if rateE10 != 0 {
		return rateE10
	}
	if rateE6 == 0 {
		return 0
	}
	if rateE6 > math.MaxInt64/10_000 || rateE6 < math.MinInt64/10_000 {
		return 0
	}
	return rateE6 * 10_000
}

// FormatTaxRate formats a tax rate preserving up to 10 fractional digits while keeping
// 6-decimal formatting when trailing 4 digits are zero.
func FormatTaxRate(rateE10, rateE6 int64) string {
	e10 := EffectiveTaxRateE10(rateE10, rateE6)
	if e10%10_000 == 0 {
		return FormatScaledE6(e10 / 10_000)
	}
	s := FormatScaledE10(e10)
	dot := strings.IndexByte(s, '.')
	if dot < 0 {
		return s
	}
	minLen := dot + 1 + 6
	end := len(s)
	for end > minLen && s[end-1] == '0' {
		end--
	}
	return s[:end]
}

// ScaleMinorToE4Checked converts a minor-unit amount (at minorScale 0..4) into 1e-4 unit-cost precision.
func ScaleMinorToE4Checked(minor int64, minorScale int) (int64, bool) {
	if minorScale < 0 {
		minorScale = 0
	}
	if minorScale >= 4 {
		div := int64(1)
		for i := 4; i < minorScale; i++ {
			div *= 10
		}
		return minor / div, true
	}
	mul := int64(1)
	for i := minorScale; i < 4; i++ {
		mul *= 10
	}
	if minor > math.MaxInt64/mul || minor < math.MinInt64/mul {
		return 0, false
	}
	return minor * mul, true
}

// ParseMinor parses a monetary amount into ISO 4217 minor units (scale 0, 2, or 3),
// rejecting non-zero fractional digits past the currency's minor precision.
func ParseMinor(raw string, scale int) (int64, error) {
	return parseDecimalScaled(raw, scale, true)
}

// FormatMinor formats ISO 4217 minor units into a decimal string.
func FormatMinor(val int64, scale int) string {
	return FormatDecimalScaled(val, scale)
}

// AddInt64Checked adds two int64 values and reports false on overflow.
func AddInt64Checked(a, b int64) (int64, bool) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, false
	}
	return a + b, true
}

// SubInt64Checked subtracts b from a and reports false on overflow.
func SubInt64Checked(a, b int64) (int64, bool) {
	if (b < 0 && a > math.MaxInt64+b) || (b > 0 && a < math.MinInt64+b) {
		return 0, false
	}
	return a - b, true
}

// CalcLineTotalMinor computes deterministic line total in ISO 4217 minor units:
// round(units_e4 * rate_e4 * 10^minorScale / 10^8) + adjMinor.
func CalcLineTotalMinor(unitsE4, rateE4, adjMinor int64, minorScale int, mode RoundingMode) int64 {
	v, _ := CalcLineTotalMinorChecked(unitsE4, rateE4, adjMinor, minorScale, mode)
	return v
}

func absUint64(v int64) uint64 {
	if v < 0 {
		return uint64(-(v + 1)) + 1
	}
	return uint64(v)
}

func roundDivUint128(hi, lo, denom uint64, neg bool, mode RoundingMode) (int64, bool) {
	if hi >= denom {
		return 0, false
	}
	q, rem := bits.Div64(hi, lo, denom)
	twice := rem << 1
	if twice > denom || (twice == denom && (mode == RoundingHalfUp || q&1 != 0)) {
		q++
	}
	if q == 0 {
		return 0, true
	}
	if neg {
		const maxNegMag = uint64(math.MaxInt64) + 1
		if q > maxNegMag {
			return 0, false
		}
		if q == maxNegMag {
			return math.MinInt64, true
		}
		return -int64(q), true
	}
	if q > math.MaxInt64 {
		return 0, false
	}
	return int64(q), true
}

// CalcLineTotalMinorChecked computes deterministic line total in ISO 4217 minor units,
// returning false if the rounded result or addition with adjMinor overflows int64.
func CalcLineTotalMinorChecked(unitsE4, rateE4, adjMinor int64, minorScale int, mode RoundingMode) (int64, bool) {
	if minorScale < 0 {
		minorScale = 0
	}
	if minorScale > 6 {
		minorScale = 6
	}
	if mode != RoundingHalfEven {
		mode = RoundingHalfUp
	}

	if unitsE4 == 0 || rateE4 == 0 {
		return adjMinor, true
	}

	const denom uint64 = 100_000_000 // 10^8
	pow := uint64(1)
	for i := 0; i < minorScale; i++ {
		pow *= 10
	}

	neg := (unitsE4 < 0) != (rateE4 < 0)
	u := absUint64(unitsE4)
	r := absUint64(rateE4)

	hi, lo := bits.Mul64(u, r)
	if pow != 1 {
		loHi, loLo := bits.Mul64(lo, pow)
		hiHi, hiLo := bits.Mul64(hi, pow)
		mid, carry := bits.Add64(hiLo, loHi, 0)
		if hiHi+carry != 0 {
			return 0, false
		}
		hi, lo = mid, loLo
	}
	rounded, ok := roundDivUint128(hi, lo, denom, neg, mode)
	if !ok {
		return 0, false
	}
	return AddInt64Checked(rounded, adjMinor)
}

// CalcTaxMinor computes round(baseMinor * taxRateE6 / 1_000_000).
func CalcTaxMinor(baseMinor, taxRateE6 int64, mode RoundingMode) int64 {
	v, _ := CalcTaxMinorChecked(baseMinor, taxRateE6, mode)
	return v
}

// CalcTaxMinorChecked computes round(baseMinor * taxRateE6 / 1_000_000),
// returning false if the rounded result overflows int64.
func CalcTaxMinorChecked(baseMinor, taxRateE6 int64, mode RoundingMode) (int64, bool) {
	if mode != RoundingHalfEven {
		mode = RoundingHalfUp
	}
	if baseMinor == 0 || taxRateE6 == 0 {
		return 0, true
	}
	const denom uint64 = 1_000_000
	neg := (baseMinor < 0) != (taxRateE6 < 0)
	hi, lo := bits.Mul64(absUint64(baseMinor), absUint64(taxRateE6))
	return roundDivUint128(hi, lo, denom, neg, mode)
}

// CalcTaxMinorE10Checked computes round(baseMinor * taxRateE10 / 10_000_000_000),
// returning false if the rounded result overflows int64.
func CalcTaxMinorE10Checked(baseMinor, taxRateE10 int64, mode RoundingMode) (int64, bool) {
	if mode != RoundingHalfEven {
		mode = RoundingHalfUp
	}
	if baseMinor == 0 || taxRateE10 == 0 {
		return 0, true
	}
	const denom uint64 = 10_000_000_000
	neg := (baseMinor < 0) != (taxRateE10 < 0)
	hi, lo := bits.Mul64(absUint64(baseMinor), absUint64(taxRateE10))
	return roundDivUint128(hi, lo, denom, neg, mode)
}
