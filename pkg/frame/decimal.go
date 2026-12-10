package frame

import (
	"errors"
	"fmt"
	"math"
	"math/big"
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
	}
	if len(fracPart) > scale && fracPart[scale] >= '5' {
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
		return fmt.Sprintf("%d", val)
	}
	neg := val < 0
	var mag uint64
	if neg {
		mag = uint64(-(val + 1)) + 1
	} else {
		mag = uint64(val)
	}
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

// ParseMinor parses a monetary amount into ISO 4217 minor units (scale 0, 2, or 3).
func ParseMinor(raw string, scale int) (int64, error) {
	return ParseDecimalScaled(raw, scale)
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

	const denom int64 = 100_000_000 // 10^8
	pow := int64(1)
	for i := 0; i < minorScale; i++ {
		pow *= 10
	}

	absU := unitsE4
	if absU < 0 {
		absU = -absU
	}
	absR := rateE4
	if absR < 0 {
		absR = -absR
	}

	if minorScale <= 3 && unitsE4 != math.MinInt64 && rateE4 != math.MinInt64 && absU <= 1_000_000_000 && absR <= 1_000_000_000 {
		if absU <= 90_000_000 && absR <= 90_000_000 && minorScale <= 2 {
			gross := unitsE4 * rateE4 * pow
			return AddInt64Checked(roundDivInt64(gross, denom, mode), adjMinor)
		}
		if minorScale == 0 && absU <= 1_000_000_000 && absR <= 1_000_000_000 {
			gross := unitsE4 * rateE4
			return AddInt64Checked(roundDivInt64(gross, denom, mode), adjMinor)
		}
	}

	// Big-int exact path
	bigGross := new(big.Int).Mul(big.NewInt(unitsE4), big.NewInt(rateE4))
	bigGross.Mul(bigGross, big.NewInt(pow))
	rounded := roundDivBig(bigGross, big.NewInt(denom), mode)
	if !rounded.IsInt64() {
		return 0, false
	}
	return AddInt64Checked(rounded.Int64(), adjMinor)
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
	const denom int64 = 1_000_000
	absB := baseMinor
	if absB < 0 {
		absB = -absB
	}
	absT := taxRateE6
	if absT < 0 {
		absT = -absT
	}
	if baseMinor != math.MinInt64 && taxRateE6 != math.MinInt64 && absB <= 1_000_000_000 && absT <= 1_000_000_000 {
		return roundDivInt64(baseMinor*taxRateE6, denom, mode), true
	}
	bigProd := new(big.Int).Mul(big.NewInt(baseMinor), big.NewInt(taxRateE6))
	rounded := roundDivBig(bigProd, big.NewInt(denom), mode)
	if !rounded.IsInt64() {
		return 0, false
	}
	return rounded.Int64(), true
}

func roundDivInt64(num, denom int64, mode RoundingMode) int64 {
	q := num / denom
	rem := num % denom
	if rem == 0 {
		return q
	}
	neg := num < 0
	absRem := rem
	if absRem < 0 {
		absRem = -absRem
	}
	twice := absRem * 2
	roundUp := false
	if twice > denom {
		roundUp = true
	} else if twice == denom {
		if mode == RoundingHalfUp {
			roundUp = true
		} else {
			// HalfEven: round away from zero if q is odd
			if q%2 != 0 {
				roundUp = true
			}
		}
	}
	if roundUp {
		if neg {
			q--
		} else {
			q++
		}
	}
	return q
}

func roundDivBig(num, denom *big.Int, mode RoundingMode) *big.Int {
	q := new(big.Int)
	rem := new(big.Int)
	q.QuoRem(num, denom, rem)
	if rem.Sign() == 0 {
		return q
	}
	absRem := new(big.Int).Abs(rem)
	twice := new(big.Int).Lsh(absRem, 1)
	cmp := twice.Cmp(denom)
	roundUp := false
	if cmp > 0 {
		roundUp = true
	} else if cmp == 0 {
		if mode == RoundingHalfUp {
			roundUp = true
		} else {
			var mod2 big.Int
			mod2.And(q, big.NewInt(1))
			if mod2.Sign() != 0 {
				roundUp = true
			}
		}
	}
	if roundUp {
		if num.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q
}
