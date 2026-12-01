import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
} from 'react'
import {
  localApi,
  type BatchBillLocalItem,
  type BatchBillsLocalResponse,
} from '../api/local'
import type { CatalogResponse } from '../api/types'
import { AccountGate } from '../components/AccountGate'
import { CiphertextPreview } from '../components/CiphertextPreview'
import {
  CheckCircleIcon,
  LayersIcon,
  PlusIcon,
  RefreshIcon,
  ShieldAlertIcon,
  TrashIcon,
} from '../components/Icons'
import { RequestJsonPanel } from '../components/RequestJsonPanel'
import { useApp } from '../context/appContextDef'
import {
  describeDiscount,
  formatError,
  formatIDR,
  formatScientificError,
  validateQuantity,
} from '../lib/format'

interface RowDraft {
  id: number
  productCode: string
  quantity: string
  discountCode: string
}

function buildPresetRows(
  catalog: CatalogResponse,
  count: 2 | 8,
  startId: number,
): RowDraft[] {
  const products = catalog.products
  const discounts = catalog.discounts
  const hasCode = (list: Array<{ code: string }>, code: string) =>
    list.some((x) => x.code === code)

  const p = (idx: number) =>
    products[idx % products.length]?.code ?? products[0]?.code ?? ''
  const nonEmptyDiscounts = discounts.filter((x) => x.code !== '')
  const d = (preferred: string, fallbackIdx: number) => {
    if (hasCode(discounts, preferred)) return preferred
    return nonEmptyDiscounts[fallbackIdx % nonEmptyDiscounts.length]?.code ?? ''
  }

  const template: Array<{ product: string; qty: string; discount: string }> =
    count === 2
      ? [
          { product: p(0), qty: '2', discount: d('COMBO', 0) },
          { product: p(1), qty: '1', discount: d('POTONG500', 1) },
        ]
      : [
          { product: p(0), qty: '2', discount: d('COMBO', 0) },
          { product: p(1), qty: '1', discount: d('HEMAT10', 1) },
          { product: p(2), qty: '3', discount: '' },
          { product: p(3), qty: '1', discount: d('POTONG500', 2) },
          { product: p(0), qty: '4', discount: d('SETENGAH', 3) },
          { product: p(1), qty: '2', discount: d('COMBO', 0) },
          { product: p(2), qty: '5', discount: d('HEMAT10', 1) },
          { product: p(4), qty: '1', discount: d('SETENGAH', 3) },
        ]

  return template.map((t, idx) => ({
    id: startId + idx,
    productCode: t.product,
    quantity: t.qty,
    discountCode: t.discount,
  }))
}

export function BatchPage() {
  const { activeAccount, health } = useApp()
  const userId = activeAccount?.user_id ?? ''
  const activated = activeAccount?.activated ?? false

  const [catalog, setCatalog] = useState<CatalogResponse | null>(null)
  const [catalogLoading, setCatalogLoading] = useState(true)
  const [catalogError, setCatalogError] = useState<string | null>(null)

  const [rows, setRows] = useState<RowDraft[]>([])
  const [nextRowId, setNextRowId] = useState(10)

  const [submitting, setSubmitting] = useState(false)
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [result, setResult] = useState<{
    userId: string
    response: BatchBillsLocalResponse
  } | null>(null)

  const loadCatalog = useCallback(async () => {
    setCatalogLoading(true)
    setCatalogError(null)
    try {
      const cat = await localApi.getCatalog()
      setCatalog(cat)
      setRows((curr) => (curr.length > 0 ? curr : buildPresetRows(cat, 2, 1)))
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
          setRows((curr) =>
            curr.length > 0 ? curr : buildPresetRows(cat, 2, 1),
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

  function applyPreset(count: 2 | 8) {
    if (!catalog || catalog.products.length === 0) return
    setRows(buildPresetRows(catalog, count, nextRowId))
    setNextRowId((n) => n + count + 1)
    setSubmitError(null)
  }

  function addRow() {
    if (!catalog || catalog.products.length === 0) return
    const prod = catalog.products[rows.length % catalog.products.length]
    setRows((prev) => [
      ...prev,
      {
        id: nextRowId,
        productCode: prod?.code ?? '',
        quantity: '1',
        discountCode: '',
      },
    ])
    setNextRowId((n) => n + 1)
  }

  function updateRow(id: number, patch: Partial<RowDraft>) {
    setRows((prev) => prev.map((r) => (r.id === id ? { ...r, ...patch } : r)))
    if (submitError) setSubmitError(null)
  }

  function removeRow(id: number) {
    setRows((prev) =>
      prev.length <= 1 ? prev : prev.filter((r) => r.id !== id),
    )
  }

  const rowEvaluations = useMemo(() => {
    return rows.map((row) => {
      const prod =
        catalog?.products.find((p) => p.code === row.productCode) ?? null
      const disc =
        catalog?.discounts.find((d) => d.code === row.discountCode) ?? null
      const qtyCheck = validateQuantity(row.quantity)
      const discountInapplicable = Boolean(
        prod &&
        disc &&
        disc.fixed > 0 &&
        prod.price * (1 - disc.percent) < disc.fixed,
      )
      const refBill =
        prod && qtyCheck.value !== null
          ? prod.price * qtyCheck.value * (1 - (disc?.percent ?? 0)) -
            (disc?.fixed ?? 0)
          : null
      return {
        row,
        prod,
        disc,
        qtyCheck,
        discountInapplicable,
        refBill,
      }
    })
  }, [rows, catalog])

  const hasValidationIssue = rowEvaluations.some(
    (e) => !e.prod || e.qtyCheck.error !== null || e.discountInapplicable,
  )

  const currentResult = result?.userId === userId ? result.response : null

  const maxAbsError = useMemo(() => {
    if (!currentResult || currentResult.slots.length === 0) return 0
    return Math.max(...currentResult.slots.map((s) => s.abs_error))
  }, [currentResult])

  const totalReference = useMemo(() => {
    if (!currentResult) return 0
    return currentResult.slots.reduce((acc, s) => acc + s.reference_bill, 0)
  }, [currentResult])

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setSubmitError(null)

    if (!userId || !activated) return
    if (rows.length === 0) {
      setSubmitError('Tambahkan minimal 1 item untuk dihitung.')
      return
    }
    if (hasValidationIssue) {
      setSubmitError(
        'Periksa kembali kuantitas (1–1.000) dan kecocokan diskon pada setiap baris item.',
      )
      return
    }

    const items: BatchBillLocalItem[] = rowEvaluations.map((ev) => ({
      product_code: ev.row.productCode,
      discount_code: ev.row.discountCode,
      quantity: ev.qtyCheck.value ?? 1,
    }))

    setSubmitting(true)
    try {
      const res = await localApi.batchBills(userId, items)
      setResult({ userId, response: res })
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
          <h1 className="page-title">Batch Tagihan (SIMD)</h1>
          <p className="page-subtitle">
            Hitung tagihan beberapa item sekaligus dalam satu ciphertext SIMD.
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

      {/* Mandatory disclaimer */}
      <div className="alert alert-info" role="note">
        <LayersIcon size={17} style={{ flexShrink: 0, marginTop: 2 }} />
        <div className="alert-body">
          Mode batch hanya menghitung tagihan tanpa mengubah saldo atau riwayat.
          Pembelian tetap dilakukan melalui halaman <strong>Belanja</strong>.
        </div>
      </div>

      <AccountGate requireActivated />

      {catalogError ? (
        <div className="alert alert-danger" role="alert">
          <ShieldAlertIcon size={18} style={{ flexShrink: 0 }} />
          <div className="alert-body">
            <div className="alert-title">Gagal memuat katalog</div>
            <div>{catalogError}</div>
          </div>
        </div>
      ) : null}

      {/* Item builder */}
      {catalog ? (
        <section className="card">
          <div className="card-header">
            <div>
              <h2 className="card-title">Daftar Item ({rows.length} slot)</h2>
            </div>
            <div className="row">
              <button
                type="button"
                className="btn btn-sm"
                onClick={() => applyPreset(2)}
                disabled={submitting}
              >
                Isi Contoh 2 Item
              </button>
              <button
                type="button"
                className="btn btn-sm"
                onClick={() => applyPreset(8)}
                disabled={submitting}
              >
                Isi Contoh 8 Item
              </button>
              <button
                type="button"
                className="btn btn-sm"
                onClick={addRow}
                disabled={submitting}
              >
                <PlusIcon size={14} />
                <span>Tambah Item</span>
              </button>
            </div>
          </div>

          <div className="card-body">
            <form
              className="form-stack"
              onSubmit={(e) => void handleSubmit(e)}
              noValidate
            >
              <div className="stack-sm">
                {rowEvaluations.map(
                  ({ row, qtyCheck, discountInapplicable, refBill }, index) => (
                    <div key={row.id} className="stack-sm" style={{ gap: 4 }}>
                      <div className="batch-row">
                        <span className="badge badge-neutral mono">
                          Slot {index}
                        </span>

                        <select
                          aria-label={`Produk slot ${index}`}
                          className="select"
                          value={row.productCode}
                          onChange={(e) =>
                            updateRow(row.id, { productCode: e.target.value })
                          }
                          disabled={submitting}
                        >
                          {catalog.products.map((p) => (
                            <option key={p.code} value={p.code}>
                              {p.code} — {p.name} ({formatIDR(p.price)})
                            </option>
                          ))}
                        </select>

                        <input
                          aria-label={`Kuantitas slot ${index}`}
                          type="number"
                          min={1}
                          max={1000}
                          step={1}
                          className={`input mono tabular${qtyCheck.error ? ' invalid' : ''}`}
                          value={row.quantity}
                          onChange={(e) =>
                            updateRow(row.id, { quantity: e.target.value })
                          }
                          disabled={submitting}
                        />

                        <select
                          aria-label={`Diskon slot ${index}`}
                          className={`select${discountInapplicable ? ' invalid' : ''}`}
                          value={row.discountCode}
                          onChange={(e) =>
                            updateRow(row.id, { discountCode: e.target.value })
                          }
                          disabled={submitting}
                        >
                          <option value="">Tanpa diskon</option>
                          {catalog.discounts
                            .filter((d) => d.code !== '')
                            .map((d) => (
                              <option key={d.code} value={d.code}>
                                {d.code} ({describeDiscount(d.percent, d.fixed)}
                                )
                              </option>
                            ))}
                        </select>

                        <div
                          className="tabular"
                          style={{
                            textAlign: 'right',
                            fontSize: 12.5,
                            color: 'var(--ink-secondary)',
                          }}
                          title="Acuan lokal, tidak dikirim"
                        >
                          <div
                            style={{
                              fontSize: 10.5,
                              color: 'var(--ink-muted)',
                            }}
                          >
                            Acuan lokal
                          </div>
                          <strong style={{ color: 'var(--ink-primary)' }}>
                            {refBill !== null ? formatIDR(refBill) : '—'}
                          </strong>
                        </div>

                        <button
                          type="button"
                          className="btn btn-ghost btn-sm"
                          onClick={() => removeRow(row.id)}
                          disabled={submitting || rows.length <= 1}
                          title="Hapus baris"
                          aria-label={`Hapus slot ${index}`}
                        >
                          <TrashIcon size={14} />
                        </button>
                      </div>

                      {qtyCheck.error ? (
                        <span className="field-error">
                          Slot {index}: {qtyCheck.error}
                        </span>
                      ) : discountInapplicable ? (
                        <span className="field-error">
                          Slot {index}: Potongan tetap diskon melebihi harga
                          produk setelah diskon persen.
                        </span>
                      ) : null}
                    </div>
                  ),
                )}
              </div>

              {submitError ? (
                <div className="alert alert-danger" role="alert">
                  <ShieldAlertIcon size={18} style={{ flexShrink: 0 }} />
                  <div className="alert-body">{submitError}</div>
                </div>
              ) : null}

              <div className="row-between">
                <span className="field-hint">
                  Total <strong>{rows.length}</strong> item akan dikemas menjadi{' '}
                  <strong>1 ciphertext</strong> kuantitas tunggal.
                </span>
                <button
                  type="submit"
                  className="btn btn-primary"
                  disabled={
                    submitting ||
                    !activeAccount ||
                    !activated ||
                    !health?.server_reachable ||
                    hasValidationIssue
                  }
                >
                  {submitting ? (
                    <>
                      <span className="spinner" />
                      <span>Menghitung {rows.length} tagihan SIMD…</span>
                    </>
                  ) : (
                    <>
                      <LayersIcon size={15} />
                      <span>Hitung {rows.length} Tagihan (1 Operasi SIMD)</span>
                    </>
                  )}
                </button>
              </div>
            </form>
          </div>
        </section>
      ) : null}

      {/* SIMD Result */}
      {currentResult ? (
        <section className="card">
          <div className="card-header">
            <div>
              <h2 className="card-title">Hasil Batch (SIMD)</h2>
            </div>
            <span className="badge badge-ok">
              <CheckCircleIcon size={13} />
              <span>1 ciphertext untuk {currentResult.n} tagihan</span>
            </span>
          </div>

          <div className="card-body stack-md">
            <div className="metric-strip">
              <div className="metric-cell">
                <span className="metric-cell-label">Packing SIMD</span>
                <span className="metric-cell-val">
                  1 ciphertext → {currentResult.n} tagihan
                </span>
              </div>
              <div className="metric-cell">
                <span className="metric-cell-label">
                  Total Acuan ({currentResult.n} Item)
                </span>
                <span className="metric-cell-val">
                  {formatIDR(totalReference)}
                </span>
              </div>
              <div className="metric-cell">
                <span className="metric-cell-label">Galat Maksimum</span>
                <span className="metric-cell-val mono">
                  {formatScientificError(maxAbsError)}
                </span>
              </div>
            </div>

            <div className="grid-2">
              <CiphertextPreview
                label="Ciphertext Input (quantities)"
                wireBadge={`1 ciphertext untuk ${currentResult.n} kuantitas`}
                ciphertext={currentResult.quantities_ciphertext}
              />
              <CiphertextPreview
                label="Ciphertext Output (bills)"
                wireBadge={`1 ciphertext untuk ${currentResult.n} tagihan`}
                ciphertext={currentResult.bills_ciphertext}
              />
            </div>

            {/* Per-slot results table */}
            <div
              style={{
                border: '1px solid var(--border-subtle)',
                borderRadius: 'var(--radius-md)',
                overflow: 'hidden',
              }}
            >
              <div className="table-wrap">
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>Slot</th>
                      <th>Produk</th>
                      <th className="num">Qty</th>
                      <th>Diskon</th>
                      <th className="num">Tagihan Terdekripsi</th>
                      <th className="num">Nilai Mentah CKKS</th>
                      <th className="num">Acuan Lokal</th>
                      <th className="num">Galat |e|</th>
                    </tr>
                  </thead>
                  <tbody>
                    {currentResult.slots.map((slot) => (
                      <tr key={slot.slot}>
                        <td className="mono" style={{ fontWeight: 650 }}>
                          #{slot.slot}
                        </td>
                        <td>
                          <span
                            className="mono"
                            style={{ fontWeight: 600, marginRight: 6 }}
                          >
                            {slot.product_code}
                          </span>
                          <span>{slot.product_name}</span>
                        </td>
                        <td className="num mono">{slot.quantity}</td>
                        <td>
                          {slot.discount_code ? (
                            <span className="badge badge-accent mono">
                              {slot.discount_code}
                            </span>
                          ) : (
                            <span style={{ color: 'var(--ink-muted)' }}>—</span>
                          )}
                        </td>
                        <td className="num" style={{ fontWeight: 700 }}>
                          {slot.bill_display}
                        </td>
                        <td
                          className="num mono"
                          style={{
                            fontSize: 12,
                            color: 'var(--ink-secondary)',
                          }}
                        >
                          {slot.bill_raw}
                        </td>
                        <td className="num">{slot.reference_display}</td>
                        <td className="num mono" style={{ fontSize: 12 }}>
                          {formatScientificError(slot.abs_error)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>

            {/* Padding slots proof */}
            {currentResult.padding_slots.length > 0 ? (
              <div className="stack-sm">
                <div className="row-between">
                  <div style={{ fontWeight: 650, fontSize: 13 }}>
                    Slot Sisa / Zero Padding (Slot {currentResult.n}–
                    {currentResult.n + currentResult.padding_slots.length - 1})
                  </div>
                  <span className="badge badge-neutral">
                    Slot di luar n bernilai ≈ 0
                  </span>
                </div>
                <div className="padding-grid">
                  {currentResult.padding_slots.map((pad) => (
                    <div key={pad.slot} className="slot-pill">
                      <span className="slot-pill-idx">
                        Slot {pad.slot} (padding)
                      </span>
                      <span className="slot-pill-main mono">
                        {pad.decrypted_raw}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            ) : null}

            <RequestJsonPanel
              data={currentResult.request_json}
              title="Request JSON Batch (SIMD)"
            />
          </div>
        </section>
      ) : null}
    </div>
  )
}
