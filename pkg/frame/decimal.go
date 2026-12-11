package frame

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"strings"
)

// CurrencyMinorScale returns the ISO 4217 minor-unit exponent (0, 2, or 3).
func CurrencyMinorScale(code string) int {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW",
		"PYG", "RWF", "UGX", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	default:
		return 2
	}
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
	if scale < 0 || scale > 9 {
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
func FormatDecimalScaled(val int64, scale int) string {
	if scale <= 0 {
		return strconv.FormatInt(val, 10)
	}
	neg := val < 0
	var mag uint64
	if neg {
		mag = uint64(-(val + 1)) + 1
	} else {
		mag = uint64(val)
	}
	if scale > 9 {
		pow := uint64(1)
		for i := 0; i < scale; i++ {
			pow *= 10
		}
		whole := mag / pow
		frac := mag % pow
		if neg {
			return fmt.Sprintf("-%d.%0*d", whole, scale, frac)
		}
		return fmt.Sprintf("%d.%0*d", whole, scale, frac)
	}
	pow := uint64(1)
	for i := 0; i < scale; i++ {
		pow *= 10
	}
	whole := mag / pow
	frac := mag % pow

	var stackBuf [32]byte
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

// ParseScaledE4 parses a 1e-4 scaled value (units or unit cost).
func ParseScaledE4(raw string) (int64, error) {
	return ParseDecimalScaled(raw, 4)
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
