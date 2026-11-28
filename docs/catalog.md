# Catalog and discounts

| File | Content |
| --- | --- |
| `data/catalog.json` | products: integer `id`, string `code`, name, unit price |
| `data/discounts.json` | discounts: integer `id`, string `code`, name, `percent` (0 to 1), `fixed` |
| `test/data/` | inputs for the test scenarios. Amounts are strings so they can be read exactly. |

Bill: `t = price x quantity x (1 - percent) - fixed`.

## ID mapping

Transaction metadata is the encrypted vector `[product_id, quantity, discount_id]`. The client maps the integers back to codes and names using the catalog from `GET /api/v1/catalog`. Discount ID 0 with the empty code means no discount.

IDs are part of stored history, so an ID must never be reused for another product or discount.

## Recovering IDs

CKKS decryption is approximate. A value `x` is accepted as ID `round(x)` only when `|x - round(x)| <= 0.01` and the result is not negative. Otherwise it is reported as invalid and is not rounded.

## Rules checked on load

- Product IDs are positive and unique, codes are unique, prices are positive.
- Discount IDs and codes are unique, `percent` is between 0 and 1, `fixed` is not negative.
- Discount 0 exists and gives no reduction.

A discount with a fixed part does not apply to a product when `price x (1 - percent) < fixed`, because the bill of one unit would be negative.
