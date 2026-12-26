package frame

import (
	"math/big"
	"testing"
)

func FuzzParseLEDESRoundTrip(f *testing.F) {
	f.Add([]byte("LEDES1998B[]\nINVOICE_DATE|INVOICE_NUMBER|CLIENT_ID|LAW_FIRM_MATTER_ID|INVOICE_TOTAL|BILLING_START_DATE|BILLING_END_DATE|INVOICE_DESCRIPTION|LINE_ITEM_NUMBER|EXP/FEE/INV_ADJ_TYPE|LINE_ITEM_NUMBER_OF_UNITS|LINE_ITEM_ADJUSTMENT_AMOUNT|LINE_ITEM_TOTAL|LINE_ITEM_DATE|LINE_ITEM_TASK_CODE|LINE_ITEM_EXPENSE_CODE|LINE_ITEM_ACTIVITY_CODE|TIMEKEEPER_ID|LINE_ITEM_DESCRIPTION|LAW_FIRM_ID|LINE_ITEM_UNIT_COST|TIMEKEEPER_NAME|TIMEKEEPER_CLASSIFICATION|CLIENT_MATTER_ID[]\n20260115|INV-1|CL1|M1|100.00|20260101|20260131|Desc|1|F|1.0000|0.00|100.00|20260110|L110||A101|TK1|Work|LF1|100.00|Alice|PT|CM1[]\n"))
	f.Add([]byte("<?xml version=\"1.0\"?><ledesxmlebilling2.1><firm><lf_id>F1</lf_id><client><cl_id>C1</cl_id><invoice><invoice_info><inv_id>I1</inv_id><inv_date>20260115</inv_date><inv_total_net_due>10.00</inv_total_net_due></invoice_info><matter><lf_matter_id>M1</lf_matter_id><fee><line_item_number>1</line_item_number><tk_id>T1</tk_id><tk_level>PT</tk_level><units>1</units><rate>10</rate><total_amount>10.00</total_amount></fee></matter></invoice></client></firm></ledesxmlebilling2.1>"))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 64*1024 {
			return
		}
		_ = ScanXMLFirewall(data)
		doc, err := Parse(data, ParseOptions{})
		if err != nil {
			return
		}
		_ = ValidateMath(doc, RoundingHalfUp)
		_ = ValidateMath(doc, RoundingHalfEven)
		formatted, fErr := Format(doc, doc.Dialect)
		if fErr != nil {
			return
		}
		doc2, rErr := Parse(formatted, ParseOptions{})
		if rErr != nil {
			return
		}
		_ = ValidateMath(doc2, RoundingHalfUp)
	})
}

func TestCalcLineTotalBigRatOracle(t *testing.T) {
	scales := []int{0, 2, 3, 4}
	units := []int64{0, 1, 2500, 12500, -5000, 100000}
	rates := []int64{0, 1, 3333, 1234567, 5000000, -250000}
	adjs := []int64{0, 1, -1, -500, 250}

	pow10 := func(n int) *big.Int {
		p := big.NewInt(1)
		ten := big.NewInt(10)
		for i := 0; i < n; i++ {
			p.Mul(p, ten)
		}
		return p
	}
	roundHalfUpRat := func(r *big.Rat) int64 {
		neg := r.Sign() < 0
		abs := new(big.Rat).Abs(r)
		num := abs.Num()
		den := abs.Denom()
		q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
		twice := new(big.Int).Lsh(rem, 1)
		if twice.Cmp(den) >= 0 {
			q.Add(q, big.NewInt(1))
		}
		out := q.Int64()
		if neg {
			return -out
		}
		return out
	}

	e8 := pow10(8)
	for _, sc := range scales {
		msPow := pow10(sc)
		for _, u := range units {
			for _, rt := range rates {
				for _, adj := range adjs {
					got, ok := CalcLineTotalMinorChecked(u, rt, adj, sc, RoundingHalfUp)
					if !ok {
						t.Fatalf("unexpected overflow: u=%d rt=%d adj=%d sc=%d", u, rt, adj, sc)
					}
					prod := new(big.Int).Mul(big.NewInt(u), big.NewInt(rt))
					prod.Mul(prod, msPow)
					rat := new(big.Rat).SetFrac(prod, e8)
					want := roundHalfUpRat(rat) + adj
					if got != want {
						t.Fatalf("scale=%d u=%d rt=%d adj=%d: got=%d want=%d", sc, u, rt, adj, got, want)
					}
				}
			}
		}
	}
}
