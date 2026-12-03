import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
} from 'react'
import { localApi, type TransactLocalResponse } from '../api/local'
import type { CatalogResponse } from '../api/types'
import { AccountGate } from '../components/AccountGate'
import { CiphertextPreview } from '../components/CiphertextPreview'
import {
  CartIcon,
  CheckCircleIcon,
  RefreshIcon,
  ShieldAlertIcon,
} from '../components/Icons'
import { NegativeBalanceBanner } from '../components/NegativeBalanceBanner'
import { RequestJsonPanel } from '../components/RequestJsonPanel'
import { useApp } from '../context/appContextDef'
import {
  describeDiscount,
  formatError,
  formatIDR,
  formatScientificError,
  validateQuantity,
} from '../lib/format'

export function ShopPage() {
  const { activeAccount, health } = useApp()
  const userId = activeAccount?.user_id ?? ''
  const activated = activeAccount?.activated ?? false

  const [catalog, setCatalog] = useState<CatalogResponse | null>(null)
  const [catalogLoading, setCatalogLoading] = useState(true)
  const [catalogError, setCatalogError] = useState<string | null>(null)

  const [productCode, setProductCode] = useState('')
  const [discountCode, setDiscountCode] = useState('')
  const [qtyInput, setQtyInput] = useState('1')
  const [qtyTouched, setQtyTouched] = useState(false)

  const [submitting, setSubmitting] = useState(false)
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [lastTx, setLastTx] = useState<{
    userId: string
    response: TransactLocalResponse
  } | null>(null)

  const loadCatalog = useCallback(async () => {
    setCatalogLoading(true)
    setCatalogError(null)
    try {
      const cat = await localApi.getCatalog()
      setCatalog(cat)
      setProductCode((curr) =>
        curr && cat.products.some((p) => p.code === curr)
          ? curr
          : (cat.products[0]?.code ?? ''),
      )
    } catch (err) {
      setCatalogError(formatError(err))
    } finally {
      setCatalogLoading(false)
    }
  }, [])

  useEffect(() => {
    let cancelled = false
    localApi
      .getCatalog()
      .then((cat) => {
        if (!cancelled) {
          setCatalog(cat)
          setProductCode((curr) =>
            curr && cat.products.some((p) => p.code === curr)
              ? curr
              : (cat.products[0]?.code ?? ''),
          )
          setCatalogError(null)
          setCatalogLoading(false)
        }
      })
      .catch((err) => {
        if (!cancelled) {
          setCatalogError(formatError(err))
          setCatalogLoading(false)
        }
      })
    return () => {
      cancelled = true
    }
  }, [])

  const selectedProduct = useMemo(
    () => catalog?.products.find((p) => p.code === productCode) ?? null,
    [catalog, productCode],
  )

  const selectedDiscount = useMemo(
    () => catalog?.discounts.find((d) => d.code === discountCode) ?? null,
    [catalog, discountCode],
  )

  const qtyCheck = validateQuantity(qtyInput)
  const showQtyError =
    (qtyTouched || qtyInput.length > 0) && qtyCheck.error !== null

  const discountInapplicable = Boolean(
    selectedProduct &&
    selectedDiscount &&
    selectedDiscount.fixed > 0 &&
    selectedProduct.price * (1 - selectedDiscount.percent) <
      selectedDiscount.fixed,
  )

  const referenceEstimate = useMemo(() => {
    if (!selectedProduct || qtyCheck.value === null) return null
    const pct = selectedDiscount?.percent ?? 0
    const fixed = selectedDiscount?.fixed ?? 0
    return selectedProduct.price * qtyCheck.value * (1 - pct) - fixed
  }, [selectedProduct, selectedDiscount, qtyCheck.value])

  const currentLastTx = lastTx?.userId === userId ? lastTx.response : null

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setQtyTouched(true)
    setSubmitError(null)

    if (!userId || !activated) return
    if (!selectedProduct) {
      setSubmitError('Pilih produk terlebih dahulu.')
      return
    }
    const checked = validateQuantity(qtyInput)
    if (checked.error !== null) return
    if (discountInapplicable) {
      setSubmitError(
        'Diskon potongan tetap tidak berlaku karena melebihi harga produk setelah diskon persen.',
      )
      return
    }

    setSubmitting(true)
    try {
      const res = await localApi.transact(userId, {
        product_code: selectedProduct.code,
        discount_code: discountCode,
        quantity: checked.value,
      })
      setLastTx({ userId, response: res })
    } catch (err) {
      setSubmitError(formatError(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="stack-md">
      <div className="page-header">
        <div>
          <h1 className="page-title">Belanja</h1>
          <p className="page-subtitle">
            Katalog produk dan transaksi terenkripsi CKKS.
          </p>
        </div>
        <button
          type="button"
          className="btn"
          onClick={() => void loadCatalog()}
          disabled={catalogLoading}
        >
          {catalogLoading ? (
            <span className="spinner" />
          ) : (
            <RefreshIcon size={15} />
          )}
          <span>Muat Ulang</span>
        </button>
      </div>

      <AccountGate requireActivated />

      {currentLastTx ? (
        <NegativeBalanceBanner balance={currentLastTx.balance} />
      ) : null}

      {catalogError ? (
        <div className="alert alert-danger" role="alert">
          <ShieldAlertIcon size={18} style={{ flexShrink: 0 }} />
          <div className="alert-body">
            <div className="alert-title">Gagal memuat katalog toko</div>
            <div>{catalogError}</div>
          </div>
        </div>
      ) : null}

      <div className="grid-2" style={{ alignItems: 'start' }}>
        {/* Product Catalog Table */}
        <section className="card">
          <div className="card-header">
            <div>
              <h2 className="card-title">Katalog Produk</h2>
            </div>
            {catalog ? (
              <span className="badge badge-neutral">
                {catalog.products.length} produk
              </span>
            ) : null}
          </div>

          {catalogLoading && !catalog ? (
            <div className="empty-state">
              <span className="spinner" />
              <div>Memuat katalog dari server…</div>
            </div>
          ) : catalog && catalog.products.length > 0 ? (
            <div className="table-wrap">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Kode</th>
                    <th>Produk</th>
                    <th className="num">Harga Satuan</th>
                  </tr>
                </thead>
                <tbody>
                  {catalog.products.map((p) => {
                    const isSelected = p.code === productCode
                    return (
                      <tr
                        key={p.code}
                        className={`clickable${isSelected ? ' selected' : ''}`}
                        onClick={() => setProductCode(p.code)}
                      >
                        <td className="mono" style={{ fontWeight: 650 }}>
                          {p.code}
                        </td>
                        <td>{p.name}</td>
                        <td className="num" style={{ fontWeight: 600 }}>
                          {formatIDR(p.price)}
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          ) : (
            <div className="empty-state">Katalog produk kosong.</div>
          )}
        </section>

        {/* Purchase Form */}
        <section className="card">
          <div className="card-header">
            <div>
              <h2 className="card-title">Formulir Pembelian</h2>
            </div>
          </div>

          <div className="card-body">
            <form
              className="form-stack"
              onSubmit={(e) => void handleSubmit(e)}
              noValidate
            >
              <div className="field">
                <label className="field-label" htmlFor="shop-product">
                  <span>Produk</span>
                </label>
                <select
                  id="shop-product"
                  className="select"
                  value={productCode}
                  onChange={(e) => setProductCode(e.target.value)}
                  disabled={submitting || !catalog}
                >
                  {catalog?.products.map((p) => (
                    <option key={p.code} value={p.code}>
                      {p.code} — {p.name} ({formatIDR(p.price)})
                    </option>
                  ))}
                </select>
              </div>

              <div className="field">
                <label className="field-label" htmlFor="shop-qty">
                  <span>Kuantitas</span>
                  <span className="field-hint tabular">
                    Bilangan bulat 1–1.000
                  </span>
                </label>
                <input
                  id="shop-qty"
                  type="number"
                  min={1}
                  max={1000}
                  step={1}
                  className={`input mono tabular${showQtyError ? ' invalid' : ''}`}
                  value={qtyInput}
                  onChange={(e) => {
                    setQtyInput(e.target.value)
                    if (submitError) setSubmitError(null)
                  }}
                  onBlur={() => setQtyTouched(true)}
                  disabled={submitting}
                />
                {showQtyError ? (
                  <span className="field-error" role="alert">
                    {qtyCheck.error}
                  </span>
                ) : null}
              </div>

              <div className="field">
                <label className="field-label" htmlFor="shop-discount">
                  <span>Kode Diskon</span>
                </label>
                <select
                  id="shop-discount"
                  className="select"
                  value={discountCode}
                  onChange={(e) => setDiscountCode(e.target.value)}
                  disabled={submitting || !catalog}
                >
                  <option value="">Tanpa diskon</option>
                  {catalog?.discounts
                    .filter((d) => d.code !== '')
                    .map((d) => (
                      <option key={d.code} value={d.code}>
                        {d.code} — {d.name} (
                        {describeDiscount(d.percent, d.fixed)})
                      </option>
                    ))}
                </select>
                {discountInapplicable ? (
                  <span className="field-error">
                    Potongan tetap diskon ini melebihi harga produk terpilih.
                  </span>
                ) : null}
              </div>

              {/* Local reference box */}
              <div className="ref-box">
                <div className="ref-box-kicker">
                  <span>Estimasi Tagihan Plaintext</span>
                  <span className="badge badge-accent">
                    Acuan lokal, tidak dikirim
                  </span>
                </div>
                <div className="ref-box-value">
                  {referenceEstimate !== null
                    ? formatIDR(referenceEstimate)
                    : '—'}
                </div>
                {selectedProduct && qtyCheck.value !== null ? (
                  <div className="field-hint mono" style={{ fontSize: 11.5 }}>
                    {formatIDR(selectedProduct.price)} × {qtyCheck.value}
                    {selectedDiscount && selectedDiscount.percent > 0
                      ? ` × (1 − ${selectedDiscount.percent})`
                      : ''}
                    {selectedDiscount && selectedDiscount.fixed > 0
                      ? ` − ${formatIDR(selectedDiscount.fixed)}`
                      : ''}
                  </div>
                ) : null}
              </div>

              {submitError ? (
                <div className="alert alert-danger" role="alert">
                  <ShieldAlertIcon size={17} style={{ flexShrink: 0 }} />
                  <div className="alert-body">{submitError}</div>
                </div>
              ) : null}

              <button
                type="submit"
                className="btn btn-primary"
                disabled={
                  submitting ||
                  !activeAccount ||
                  !activated ||
                  !health?.server_reachable ||
                  !selectedProduct ||
                  qtyCheck.error !== null ||
                  discountInapplicable
                }
              >
                {submitting ? (
                  <>
                    <span className="spinner" />
                    <span>Memproses transaksi…</span>
                  </>
                ) : (
                  <>
                    <CartIcon size={16} />
                    <span>Kirim Transaksi</span>
                  </>
                )}
              </button>
            </form>
          </div>
        </section>
      </div>

      {/* Transaction Result */}
      {currentLastTx ? (
        <section className="card">
          <div className="card-header">
            <div>
              <h2 className="card-title">Hasil Transaksi Terakhir</h2>
              <p className="card-desc">
                ID Transaksi:{' '}
                <code className="mono">{currentLastTx.transaction_id}</code> •{' '}
                {currentLastTx.product_code} × {currentLastTx.quantity}
                {currentLastTx.discount_code
                  ? ` • Diskon ${currentLastTx.discount_code}`
                  : ' • Tanpa diskon'}
              </p>
            </div>
            <span className="badge badge-ok">
              <CheckCircleIcon size={13} />
              <span>Transaksi tercatat</span>
            </span>
          </div>

          <div className="card-body stack-md">
            <div className="metric-strip">
              <div className="metric-cell">
                <span className="metric-cell-label">Tagihan Terdekripsi</span>
                <span className="metric-cell-val">
                  {currentLastTx.bill.display}
                </span>
              </div>
              <div className="metric-cell">
                <span className="metric-cell-label">
                  Acuan Lokal (Plaintext)
                </span>
                <span className="metric-cell-val">
                  {currentLastTx.reference_display}
                </span>
              </div>
              <div className="metric-cell">
                <span className="metric-cell-label">
                  Galat Absolut |CKKS − Acuan|
                </span>
                <span className="metric-cell-val mono">
                  {formatScientificError(currentLastTx.abs_error)}
                </span>
              </div>
            </div>

            <CiphertextPreview
              label="Ciphertext Tagihan"
              wireBadge="POST /api/v1/transact • bill"
              decrypted={currentLastTx.bill}
              decryptedLabel="Tagihan Terdekripsi"
            />

            <CiphertextPreview
              label="Ciphertext Saldo Baru"
              wireBadge="POST /api/v1/transact • balance"
              decrypted={currentLastTx.balance}
              decryptedLabel="Saldo Baru Terdekripsi"
            />

            <RequestJsonPanel
              data={currentLastTx.request_json}
              title="Request JSON Transaksi"
            />
          </div>
        </section>
      ) : null}
    </div>
  )
}
