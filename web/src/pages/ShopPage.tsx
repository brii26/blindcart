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
import { Alert } from '../components/ui/Alert'
import { Badge } from '../components/ui/Badge'
import { Button } from '../components/ui/Button'
import { Card, CardBody, CardHeader } from '../components/ui/Card'
import { EmptyState } from '../components/ui/EmptyState'
import { PageHeader } from '../components/ui/PageHeader'
import { Spinner } from '../components/ui/Spinner'
import { Metric, MetricStrip } from '../components/ui/Stat'
import {
  controlClass,
  fieldClass,
  fieldErrorClass,
  fieldLabelClass,
  hintClass,
} from '../components/ui/styles'
import { Row, Table, TableBody, Td, Th } from '../components/ui/Table'
import { cn } from '../lib/cn'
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
    <div className="flex flex-col gap-5">
      <PageHeader
        title="Belanja"
        description="Katalog produk dan transaksi terenkripsi CKKS."
      >
        <Button onClick={() => void loadCatalog()} disabled={catalogLoading}>
          {catalogLoading ? <Spinner /> : <RefreshIcon size={15} />}
          <span>Muat Ulang</span>
        </Button>
      </PageHeader>

      <AccountGate requireActivated />

      {currentLastTx ? (
        <NegativeBalanceBanner balance={currentLastTx.balance} />
      ) : null}

      {catalogError ? (
        <Alert
          tone="danger"
          role="alert"
          icon={<ShieldAlertIcon size={18} className="shrink-0" />}
          title="Gagal memuat katalog toko"
        >
          {catalogError}
        </Alert>
      ) : null}

      <div className="grid grid-cols-1 items-start gap-6 desk:grid-cols-2">
        <Card>
          <CardHeader title="Katalog Produk">
            {catalog ? (
              <Badge tone="neutral">{catalog.products.length} produk</Badge>
            ) : null}
          </CardHeader>

          {catalogLoading && !catalog ? (
            <EmptyState>
              <Spinner />
              <div>Memuat katalog dari server…</div>
            </EmptyState>
          ) : catalog && catalog.products.length > 0 ? (
            <Table>
              <thead>
                <tr>
                  <Th>Kode</Th>
                  <Th>Produk</Th>
                  <Th numeric>Harga Satuan</Th>
                </tr>
              </thead>
              <TableBody>
                {catalog.products.map((p) => (
                  <Row
                    key={p.code}
                    clickable
                    selected={p.code === productCode}
                    onClick={() => setProductCode(p.code)}
                  >
                    <Td className="font-mono font-[650]">{p.code}</Td>
                    <Td>{p.name}</Td>
                    <Td numeric className="font-semibold">
                      {formatIDR(p.price)}
                    </Td>
                  </Row>
                ))}
              </TableBody>
            </Table>
          ) : (
            <EmptyState>Katalog produk kosong.</EmptyState>
          )}
        </Card>

        <Card>
          <CardHeader title="Formulir Pembelian" />

          <CardBody>
            <form
              className="flex flex-col gap-4"
              onSubmit={(e) => void handleSubmit(e)}
              noValidate
            >
              <div className={fieldClass}>
                <label className={fieldLabelClass} htmlFor="shop-product">
                  <span>Produk</span>
                </label>
                <select
                  id="shop-product"
                  className={controlClass()}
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

              <div className={fieldClass}>
                <label className={fieldLabelClass} htmlFor="shop-qty">
                  <span>Kuantitas</span>
                  <span className={cn(hintClass, 'tabular-nums')}>
                    Bilangan bulat 1–1.000
                  </span>
                </label>
                <input
                  id="shop-qty"
                  type="number"
                  min={1}
                  max={1000}
                  step={1}
                  className={cn(
                    controlClass(showQtyError),
                    'font-mono tabular-nums',
                  )}
                  value={qtyInput}
                  onChange={(e) => {
                    setQtyInput(e.target.value)
                    if (submitError) setSubmitError(null)
                  }}
                  onBlur={() => setQtyTouched(true)}
                  disabled={submitting}
                />
                {showQtyError ? (
                  <span className={fieldErrorClass} role="alert">
                    {qtyCheck.error}
                  </span>
                ) : null}
              </div>

              <div className={fieldClass}>
                <label className={fieldLabelClass} htmlFor="shop-discount">
                  <span>Kode Diskon</span>
                </label>
                <select
                  id="shop-discount"
                  className={controlClass()}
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
                  <span className={fieldErrorClass}>
                    Potongan tetap diskon ini melebihi harga produk terpilih.
                  </span>
                ) : null}
              </div>

              <div className="flex flex-col gap-1.5 border border-l-4 border-ink border-l-accent bg-subtle px-4 py-3.5">
                <div className="flex items-center justify-between gap-2 font-mono text-[11px] font-semibold tracking-[0.06em] text-ink-secondary uppercase">
                  <span>Estimasi Tagihan Plaintext</span>
                  <Badge tone="accent">Acuan lokal, tidak dikirim</Badge>
                </div>
                <div className="text-[24px] font-bold tracking-[-0.03em] text-ink tabular-nums">
                  {referenceEstimate !== null
                    ? formatIDR(referenceEstimate)
                    : '—'}
                </div>
                {selectedProduct && qtyCheck.value !== null ? (
                  <div className="text-[11.5px] text-ink-muted">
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
                <Alert
                  tone="danger"
                  role="alert"
                  icon={<ShieldAlertIcon size={17} className="shrink-0" />}
                >
                  {submitError}
                </Alert>
              ) : null}

              <Button
                type="submit"
                variant="primary"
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
                    <Spinner />
                    <span>Memproses transaksi…</span>
                  </>
                ) : (
                  <>
                    <CartIcon size={16} />
                    <span>Kirim Transaksi</span>
                  </>
                )}
              </Button>
            </form>
          </CardBody>
        </Card>
      </div>

      {currentLastTx ? (
        <Card>
          <CardHeader
            title="Hasil Transaksi Terakhir"
            description={
              <>
                ID Transaksi:{' '}
                <code className="font-mono">
                  {currentLastTx.transaction_id}
                </code>{' '}
                • {currentLastTx.product_code} × {currentLastTx.quantity}
                {currentLastTx.discount_code
                  ? ` • Diskon ${currentLastTx.discount_code}`
                  : ' • Tanpa diskon'}
              </>
            }
          >
            <Badge tone="ok">
              <CheckCircleIcon size={13} />
              <span>Transaksi tercatat</span>
            </Badge>
          </CardHeader>

          <CardBody className="flex flex-col gap-5">
            <MetricStrip>
              <Metric label="Tagihan Terdekripsi">
                {currentLastTx.bill.display}
              </Metric>
              <Metric label="Acuan Lokal (Plaintext)">
                {currentLastTx.reference_display}
              </Metric>
              <Metric
                label="Galat Absolut |CKKS − Acuan|"
                valueClassName="font-mono"
              >
                {formatScientificError(currentLastTx.abs_error)}
              </Metric>
            </MetricStrip>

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
          </CardBody>
        </Card>
      ) : null}
    </div>
  )
}
