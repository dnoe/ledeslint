package frame

import "testing"

func TestXMLScopedTKSumExtAndTaxTiers(t *testing.T) {
	t.Run("tksum persists across sibling invoices in same matter", func(t *testing.T) {
		xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<ledesxmlebilling2.1>
  <firm>
    <lf_id>FIRM1</lf_id>
    <client>
      <cl_id>CL1</cl_id>
      <matter>
        <lf_matter_id>MAT1</lf_matter_id>
        <tksum>
          <tk_id>TK1</tk_id>
          <tk_fname>Jane</tk_fname>
          <tk_lname>Doe</tk_lname>
          <tk_level>PT</tk_level>
        </tksum>
        <invoice>
          <inv_id>INV1</inv_id>
          <inv_date>20261201</inv_date>
          <inv_start_date>20261101</inv_start_date>
          <inv_end_date>20261130</inv_end_date>
          <inv_total_net_due>100.00</inv_total_net_due>
          <fee>
            <charge_date>20261115</charge_date>
            <tk_id>TK1</tk_id>
            <units>1.00</units>
            <rate>100.00</rate>
            <total_amount>100.00</total_amount>
          </fee>
        </invoice>
        <invoice>
          <inv_id>INV2</inv_id>
          <inv_date>20261202</inv_date>
          <inv_start_date>20261101</inv_start_date>
          <inv_end_date>20261130</inv_end_date>
          <inv_total_net_due>200.00</inv_total_net_due>
          <fee>
            <charge_date>20261116</charge_date>
            <tk_id>TK1</tk_id>
            <units>2.00</units>
            <rate>100.00</rate>
            <total_amount>200.00</total_amount>
          </fee>
        </invoice>
      </matter>
    </client>
  </firm>
</ledesxmlebilling2.1>`
		doc, err := Parse([]byte(xmlData), ParseOptions{})
		if err != nil {
			t.Fatalf("Parse failed: %v", err)
		}
		if len(doc.Invoices) != 2 {
			t.Fatalf("expected 2 invoices, got %d", len(doc.Invoices))
		}
		for i, inv := range doc.Invoices {
			li := inv.LineItems[0]
			if li.TimekeeperName != "Jane Doe" || li.TimekeeperClass != "PT" {
				t.Errorf("invoice %d (%s) lost tksum backfill: name=%q class=%q", i, inv.InvoiceNumber, li.TimekeeperName, li.TimekeeperClass)
			}
		}
	})

	t.Run("extend_header isolated by firm client matter scope", func(t *testing.T) {
		xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<ledesxmlebilling2.1>
  <firm>
    <lf_id>FIRM1</lf_id>
    <extend_header vendor="V" app="A" sequence="1" name="firm_ext" value="fval"/>
    <client>
      <cl_id>CL1</cl_id>
      <extend_header vendor="V" app="A" sequence="2" name="client1_ext" value="c1val"/>
      <matter>
        <lf_matter_id>MAT1</lf_matter_id>
        <extend_header vendor="V" app="A" sequence="3" name="matter1_ext" value="m1val"/>
        <invoice>
          <inv_id>INV1</inv_id>
          <inv_date>20261201</inv_date>
          <inv_start_date>20261101</inv_start_date>
          <inv_end_date>20261130</inv_end_date>
          <inv_total_net_due>100.00</inv_total_net_due>
          <fee>
            <charge_date>20261115</charge_date>
            <tk_id>TK1</tk_id>
            <tk_level>PT</tk_level>
            <units>1.00</units>
            <rate>100.00</rate>
            <total_amount>100.00</total_amount>
          </fee>
        </invoice>
      </matter>
      <matter>
        <lf_matter_id>MAT2</lf_matter_id>
        <invoice>
          <inv_id>INV2</inv_id>
          <inv_date>20261201</inv_date>
          <inv_start_date>20261101</inv_start_date>
          <inv_end_date>20261130</inv_end_date>
          <inv_total_net_due>100.00</inv_total_net_due>
          <fee>
            <charge_date>20261115</charge_date>
            <tk_id>TK1</tk_id>
            <tk_level>PT</tk_level>
            <units>1.00</units>
            <rate>100.00</rate>
            <total_amount>100.00</total_amount>
          </fee>
        </invoice>
      </matter>
    </client>
    <client>
      <cl_id>CL2</cl_id>
      <matter>
        <lf_matter_id>MAT3</lf_matter_id>
        <invoice>
          <inv_id>INV3</inv_id>
          <inv_date>20261201</inv_date>
          <inv_start_date>20261101</inv_start_date>
          <inv_end_date>20261130</inv_end_date>
          <inv_total_net_due>100.00</inv_total_net_due>
          <fee>
            <charge_date>20261115</charge_date>
            <tk_id>TK1</tk_id>
            <tk_level>PT</tk_level>
            <units>1.00</units>
            <rate>100.00</rate>
            <total_amount>100.00</total_amount>
          </fee>
        </invoice>
      </matter>
    </client>
  </firm>
</ledesxmlebilling2.1>`
		doc, err := Parse([]byte(xmlData), ParseOptions{})
		if err != nil {
			t.Fatalf("Parse failed: %v", err)
		}
		if len(doc.Invoices) != 3 {
			t.Fatalf("expected 3 invoices, got %d", len(doc.Invoices))
		}
		hasExt := func(inv Invoice, name string) bool {
			for _, e := range inv.ExtendHeaders {
				if e.Name == name {
					return true
				}
			}
			return false
		}
		if !hasExt(doc.Invoices[0], "firm_ext") || !hasExt(doc.Invoices[0], "client1_ext") || !hasExt(doc.Invoices[0], "matter1_ext") {
			t.Errorf("INV1 missing expected scoped extensions: %+v", doc.Invoices[0].ExtendHeaders)
		}
		if !hasExt(doc.Invoices[1], "firm_ext") || !hasExt(doc.Invoices[1], "client1_ext") || hasExt(doc.Invoices[1], "matter1_ext") {
			t.Errorf("INV2 leaked matter1_ext or lost parent scope: %+v", doc.Invoices[1].ExtendHeaders)
		}
		if !hasExt(doc.Invoices[2], "firm_ext") || hasExt(doc.Invoices[2], "client1_ext") || hasExt(doc.Invoices[2], "matter1_ext") {
			t.Errorf("INV3 leaked client1_ext/matter1_ext or lost firm_ext: %+v", doc.Invoices[2].ExtendHeaders)
		}
	})

	t.Run("nested tax_tier_detail does not double count outer tax summary", func(t *testing.T) {
		xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<ledesxmlebilling2.1>
  <firm>
    <lf_id>FIRM1</lf_id>
    <client>
      <cl_id>CL1</cl_id>
      <matter>
        <lf_matter_id>MAT1</lf_matter_id>
        <invoice>
          <inv_id>INV1</inv_id>
          <inv_date>20261201</inv_date>
          <inv_start_date>20261101</inv_start_date>
          <inv_end_date>20261130</inv_end_date>
          <inv_total_net_due>119.00</inv_total_net_due>
          <fee>
            <charge_date>20261115</charge_date>
            <tk_id>TK1</tk_id>
            <tk_level>PT</tk_level>
            <units>1.00</units>
            <rate>100.00</rate>
            <total_amount>100.00</total_amount>
            <tax>
              <tx_amt>19.00</tx_amt>
              <tx_rate>0.19</tx_rate>
              <tax_tier_detail>
                <tx_type>VAT</tx_type>
                <tx_rate>0.10</tx_rate>
                <tx_amt>10.00</tx_amt>
              </tax_tier_detail>
              <tax_tier_detail>
                <tx_type>SUR</tx_type>
                <tx_rate>0.09</tx_rate>
                <tx_amt>9.00</tx_amt>
              </tax_tier_detail>
            </tax>
          </fee>
        </invoice>
      </matter>
    </client>
  </firm>
</ledesxmlebilling2.1>`
		doc, err := Parse([]byte(xmlData), ParseOptions{})
		if err != nil {
			t.Fatalf("Parse failed: %v", err)
		}
		inv := doc.Invoices[0]
		if inv.ComputedTaxMinor != 1900 {
			t.Errorf("expected ComputedTaxMinor=1900, got %d (taxes=%+v)", inv.ComputedTaxMinor, inv.LineItems[0].Taxes)
		}
		if len(inv.LineItems[0].Taxes) != 2 {
			t.Errorf("expected 2 tax tiers, got %d", len(inv.LineItems[0].Taxes))
		}
	})

	t.Run("explicit xml 2.0 keeps dialect with regulatory_statement", func(t *testing.T) {
		xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<ledesxmlebilling2.0>
  <firm>
    <lf_id>FIRM1</lf_id>
    <client>
      <cl_id>CL1</cl_id>
      <matter>
        <lf_matter_id>MAT1</lf_matter_id>
        <invoice>
          <inv_id>INV1</inv_id>
          <inv_date>20261201</inv_date>
          <inv_start_date>20261101</inv_start_date>
          <inv_end_date>20261130</inv_end_date>
          <regulatory_statement>Example notice</regulatory_statement>
          <inv_total_net_due>100.00</inv_total_net_due>
          <fee>
            <charge_date>20261115</charge_date>
            <tk_id>TK1</tk_id>
            <tk_level>PT</tk_level>
            <units>1.00</units>
            <rate>100.00</rate>
            <total_amount>100.00</total_amount>
          </fee>
        </invoice>
      </matter>
    </client>
  </firm>
</ledesxmlebilling2.0>`
		doc, err := Parse([]byte(xmlData), ParseOptions{})
		if err != nil {
			t.Fatalf("Parse failed: %v", err)
		}
		if doc.Dialect != DialectXML20 {
			t.Errorf("expected DialectXML20, got %s", doc.Dialect)
		}
	})
}
