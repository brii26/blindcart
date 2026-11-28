package catalog

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

const (
	okProducts  = `{"products":[{"id":1,"code":"P001","name":"A","price":100}]}`
	okDiscounts = `{"discounts":[{"id":0,"code":"","name":"none","percent":0,"fixed":0}]}`
	none        = `{"id":0,"code":"","name":"none","percent":0,"fixed":0}`
)

func loadRepo(t *testing.T) *Catalog {
	t.Helper()
	c, err := Load("../../"+DefaultProductsPath, "../../"+DefaultDiscountsPath)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func billInput(t *testing.T, c *Catalog, product, discount string) (BillInput, error) {
	t.Helper()
	p, err := c.Product(product)
	if err != nil {
		t.Fatalf("product %q: %v", product, err)
	}
	d, err := c.Discount(discount)
	if err != nil {
		t.Fatalf("discount %q: %v", discount, err)
	}
	return c.BillInput(p, d)
}

func TestRepositoryData(t *testing.T) {
	c := loadRepo(t)

	in, err := billInput(t, c, "P001", "COMBO")
	if err != nil {
		t.Fatal(err)
	}
	if want := (BillInput{Price: 12500, DiscountFactor: 0.9, FixedDiscount: 500}); in != want {
		t.Fatalf("input = %+v, want %+v", in, want)
	}
	if bill := in.Price*2*in.DiscountFactor - in.FixedDiscount; bill != 22000 {
		t.Fatalf("reference bill = %v, want 22000", bill)
	}
	for _, p := range c.Response().Products {
		for _, d := range c.Response().Discounts {
			if _, err := c.BillInput(p, d); err != nil {
				t.Errorf("%s with %q: %v", p.Code, d.Code, err)
			}
		}
	}
	if err := c.CheckLimit(50_000_000); err != nil {
		t.Error(err)
	}
	if err := c.CheckLimit(1000); err == nil {
		t.Error("prices above the limit were accepted")
	}
}

func TestLookups(t *testing.T) {
	c := loadRepo(t)

	if _, err := c.Product("P999"); !errors.Is(err, ErrUnknownProduct) {
		t.Errorf("product err = %v", err)
	}
	if _, err := c.Discount("GRATIS"); !errors.Is(err, ErrUnknownDiscount) {
		t.Errorf("discount err = %v", err)
	}
	if d, err := c.Discount(""); err != nil || d.ID != NoDiscountID {
		t.Errorf("empty code = %+v, %v", d, err)
	}
	if p, ok := c.ProductByID(3); !ok || p.Code != "P003" {
		t.Errorf("product 3 = %+v, %v", p, ok)
	}
	if d, ok := c.DiscountByID(3); !ok || d.Code != "COMBO" {
		t.Errorf("discount 3 = %+v, %v", d, ok)
	}
	if _, ok := c.ProductByID(99); ok {
		t.Error("unknown product id was found")
	}
	if _, ok := c.DiscountByID(99); ok {
		t.Error("unknown discount id was found")
	}
}

func TestFixedDiscountLargerThanPrice(t *testing.T) {
	c := loadRepo(t)

	_, err := c.BillInput(Product{Price: 400}, Discount{Fixed: 500})
	if !errors.Is(err, ErrDiscountNotApplicable) {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRejectsInvalidData(t *testing.T) {
	products := func(items string) string { return `{"products":[` + items + `]}` }
	discounts := func(items string) string { return `{"discounts":[` + items + `]}` }
	item := `{"id":1,"code":"P001","name":"A","price":100}`

	cases := map[string][2]string{
		"no products":            {products(""), okDiscounts},
		"duplicate product id":   {products(item + `,{"id":1,"code":"P002","name":"B","price":1}`), okDiscounts},
		"duplicate product code": {products(item + `,{"id":2,"code":"P001","name":"B","price":1}`), okDiscounts},
		"product id zero":        {products(`{"id":0,"code":"P001","name":"A","price":1}`), okDiscounts},
		"fractional id":          {products(`{"id":1.5,"code":"P001","name":"A","price":1}`), okDiscounts},
		"price zero":             {products(`{"id":1,"code":"P001","name":"A","price":0}`), okDiscounts},
		"unknown field":          {products(`{"id":1,"code":"P001","name":"A","price":1,"x":1}`), okDiscounts},
		"trailing data":          {okProducts + `{}`, okDiscounts},
		"percent above one":      {okProducts, discounts(none + `,{"id":1,"code":"X","name":"x","percent":1.5,"fixed":0}`)},
		"negative percent":       {okProducts, discounts(none + `,{"id":1,"code":"X","name":"x","percent":-0.1,"fixed":0}`)},
		"negative fixed":         {okProducts, discounts(none + `,{"id":1,"code":"X","name":"x","percent":0,"fixed":-1}`)},
		"duplicate discount id":  {okProducts, discounts(none + `,{"id":0,"code":"X","name":"x","percent":0,"fixed":0}`)},
		"missing discount zero":  {okProducts, discounts(`{"id":1,"code":"X","name":"x","percent":0.1,"fixed":0}`)},
		"discount zero not free": {okProducts, discounts(`{"id":0,"code":"","name":"x","percent":0.1,"fixed":0}`)},
		"missing discount code":  {okProducts, discounts(none + `,{"id":1,"code":"","name":"x","percent":0.1,"fixed":0}`)},
	}
	write := func(t *testing.T, name, body string) string {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if _, err := Load(write(t, "p.json", okProducts), write(t, "d.json", okDiscounts)); err != nil {
		t.Fatalf("valid baseline rejected: %v", err)
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(write(t, "p.json", files[0]), write(t, "d.json", files[1])); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestRecoverID(t *testing.T) {
	cases := []struct {
		in   float64
		want int
		ok   bool
	}{
		{2.0004, 2, true}, {1.9996, 2, true}, {-0.0004, 0, true},
		{2.3, 0, false}, {2.02, 0, false}, {-1, 0, false},
		{math.NaN(), 0, false}, {math.Inf(1), 0, false}, {1e18, 0, false},
	}
	for _, c := range cases {
		if got, ok := RecoverID(c.in); got != c.want || ok != c.ok {
			t.Errorf("RecoverID(%v) = %d, %v, want %d, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestScenarioDataUsesKnownCodes(t *testing.T) {
	c := loadRepo(t)
	raw, err := os.ReadFile("../../test/data/u05.json")
	if err != nil {
		t.Fatal(err)
	}
	var scenario struct {
		Transactions []struct {
			Product  string `json:"product_code"`
			Discount string `json:"discount_code"`
			Quantity int    `json:"quantity"`
		} `json:"transactions"`
	}
	if err := json.Unmarshal(raw, &scenario); err != nil {
		t.Fatal(err)
	}
	if len(scenario.Transactions) == 0 {
		t.Fatal("no transactions")
	}
	for _, tx := range scenario.Transactions {
		if _, err := billInput(t, c, tx.Product, tx.Discount); err != nil || tx.Quantity < 1 {
			t.Errorf("%+v: %v", tx, err)
		}
	}
}
