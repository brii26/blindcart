package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"

	"github.com/brii26/blindcart/internal/wire"
)

const (
	DefaultProductsPath  = "data/catalog.json"
	DefaultDiscountsPath = "data/discounts.json"
	NoDiscountID         = 0
)

var (
	ErrUnknownProduct        = errors.New("catalog: unknown product")
	ErrUnknownDiscount       = errors.New("catalog: unknown discount")
	ErrDiscountNotApplicable = errors.New("catalog: discount does not apply to this product")
)

type (
	Product  = wire.Product
	Discount = wire.Discount
)

// BillInput holds the public operands of bill = price x quantity x DiscountFactor - FixedDiscount.
type BillInput struct {
	Price          float64
	DiscountFactor float64
	FixedDiscount  float64
}

type Catalog struct {
	products  []Product
	discounts []Discount
}

func Load(productsPath, discountsPath string) (*Catalog, error) {
	var p struct {
		Products []Product `json:"products"`
	}
	if err := readStrict(productsPath, &p); err != nil {
		return nil, err
	}
	var d struct {
		Discounts []Discount `json:"discounts"`
	}
	if err := readStrict(discountsPath, &d); err != nil {
		return nil, err
	}
	if err := validateProducts(p.Products); err != nil {
		return nil, fmt.Errorf("catalog: %s: %w", productsPath, err)
	}
	if err := validateDiscounts(d.Discounts); err != nil {
		return nil, fmt.Errorf("catalog: %s: %w", discountsPath, err)
	}
	return &Catalog{products: p.Products, discounts: d.Discounts}, nil
}

func (c *Catalog) Product(code string) (Product, error) {
	i := slices.IndexFunc(c.products, func(p Product) bool { return p.Code == code })
	if i < 0 {
		return Product{}, ErrUnknownProduct
	}
	return c.products[i], nil
}

func (c *Catalog) Discount(code string) (Discount, error) {
	i := slices.IndexFunc(c.discounts, func(d Discount) bool { return d.Code == code })
	if i < 0 {
		return Discount{}, ErrUnknownDiscount
	}
	return c.discounts[i], nil
}

func (c *Catalog) ProductByID(id int) (Product, bool) {
	i := slices.IndexFunc(c.products, func(p Product) bool { return p.ID == id })
	if i < 0 {
		return Product{}, false
	}
	return c.products[i], true
}

func (c *Catalog) DiscountByID(id int) (Discount, bool) {
	i := slices.IndexFunc(c.discounts, func(d Discount) bool { return d.ID == id })
	if i < 0 {
		return Discount{}, false
	}
	return c.discounts[i], true
}

// BillInput rejects a discount whose fixed part could make the bill of one unit negative.
func (c *Catalog) BillInput(p Product, d Discount) (BillInput, error) {
	in := BillInput{Price: p.Price, DiscountFactor: 1 - d.Percent, FixedDiscount: d.Fixed}
	if d.Fixed > 0 && in.Price*in.DiscountFactor < in.FixedDiscount {
		return BillInput{}, ErrDiscountNotApplicable
	}
	return in, nil
}

// CheckLimit verifies that every price fits the largest value the encryption profile supports.
func (c *Catalog) CheckLimit(maxAbsValue float64) error {
	for _, p := range c.products {
		if p.Price > maxAbsValue {
			return fmt.Errorf("catalog: product %s price %v exceeds the limit %v", p.Code, p.Price, maxAbsValue)
		}
	}
	return nil
}

func (c *Catalog) Response() wire.CatalogResponse {
	return wire.CatalogResponse{Products: slices.Clone(c.products), Discounts: slices.Clone(c.discounts)}
}

func readStrict(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("catalog: %w", err)
	}
	defer func() { _ = f.Close() }()

	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("catalog: %s: %w", path, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("catalog: %s: unexpected data after the JSON object", path)
	}
	return nil
}

func validateProducts(products []Product) error {
	if len(products) == 0 {
		return errors.New("no products")
	}
	ids, codes := map[int]bool{}, map[string]bool{}
	for _, p := range products {
		switch {
		case p.ID <= 0:
			return fmt.Errorf("product %q: id must be positive", p.Code)
		case ids[p.ID]:
			return fmt.Errorf("duplicate product id %d", p.ID)
		case p.Code == "" || p.Name == "":
			return fmt.Errorf("product %d: code and name are required", p.ID)
		case codes[p.Code]:
			return fmt.Errorf("duplicate product code %q", p.Code)
		case !(p.Price > 0) || math.IsInf(p.Price, 0):
			return fmt.Errorf("product %q: price must be positive", p.Code)
		}
		ids[p.ID], codes[p.Code] = true, true
	}
	return nil
}

func validateDiscounts(discounts []Discount) error {
	ids, codes := map[int]bool{}, map[string]bool{}
	for _, d := range discounts {
		switch {
		case d.ID < 0:
			return fmt.Errorf("discount %q: id must not be negative", d.Code)
		case ids[d.ID]:
			return fmt.Errorf("duplicate discount id %d", d.ID)
		case codes[d.Code]:
			return fmt.Errorf("duplicate discount code %q", d.Code)
		case d.Name == "":
			return fmt.Errorf("discount %d: name is required", d.ID)
		case d.ID == NoDiscountID && (d.Code != "" || d.Percent != 0 || d.Fixed != 0):
			return errors.New("discount 0 must have an empty code, percent 0 and fixed 0")
		case d.ID != NoDiscountID && d.Code == "":
			return fmt.Errorf("discount %d: code is required", d.ID)
		case !(d.Percent >= 0 && d.Percent <= 1):
			return fmt.Errorf("discount %q: percent must be between 0 and 1", d.Code)
		case !(d.Fixed >= 0) || math.IsInf(d.Fixed, 0):
			return fmt.Errorf("discount %q: fixed must not be negative", d.Code)
		}
		ids[d.ID], codes[d.Code] = true, true
	}
	if !ids[NoDiscountID] {
		return errors.New("discount 0 (no discount) is missing")
	}
	return nil
}
