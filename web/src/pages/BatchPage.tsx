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
import { Alert } from '../components/ui/Alert'
import { Badge } from '../components/ui/Badge'
import { Button } from '../components/ui/Button'
import { Card, CardBody, CardHeader } from '../components/ui/Card'
import { PageHeader } from '../components/ui/PageHeader'
import { Spinner } from '../components/ui/Spinner'
import { Metric, MetricStrip, Slot, SlotGrid } from '../components/ui/Stat'
import {
  controlClass,
  fieldErrorClass,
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
    <div className="flex flex-col gap-5">
      <PageHeader
        title="Batch Tagihan (SIMD)"
        description="Hitung tagihan beberapa item sekaligus dalam satu ciphertext SIMD."
      >
        <Button onClick={() => void loadCatalog()} disabled={catalogLoading}>
          {catalogLoading ? <Spinner /> : <RefreshIcon size={15} />}
          <span>Muat Ulang</span>
        </Button>
      </PageHeader>

      <Alert
        tone="info"
        role="note"
        icon={<LayersIcon size={17} className="mt-0.5 shrink-0" />}
      >
        Mode batch hanya menghitung tagihan tanpa mengubah saldo atau riwayat.
        Pembelian tetap dilakukan melalui halaman <strong>Belanja</strong>.
      </Alert>

      <AccountGate requireActivated />

      {catalogError ? (
        <Alert
          tone="danger"
          role="alert"
          icon={<ShieldAlertIcon size={18} className="shrink-0" />}
          title="Gagal memuat katalog"
        >
          {catalogError}
        </Alert>
      ) : null}

      {catalog ? (
        <Card>
          <CardHeader title={<>Daftar Item ({rows.length} slot)</>}>
            <div className="flex flex-wrap items-center gap-2.5">
              <Button
                size="sm"
                onClick={() => applyPreset(2)}
                disabled={submitting}
              >
                Isi Contoh 2 Item
              </Button>
              <Button
                size="sm"
                onClick={() => applyPreset(8)}
                disabled={submitting}
              >
                Isi Contoh 8 Item
              </Button>
              <Button size="sm" onClick={addRow} disabled={submitting}>
                <PlusIcon size={14} />
                <span>Tambah Item</span>
              </Button>
            </div>
          </CardHeader>

          <CardBody>
            <form
              className="flex flex-col gap-4"
              onSubmit={(e) => void handleSubmit(e)}
              noValidate
            >
              <div className="flex flex-col gap-2.5">
                {rowEvaluations.map(
                  ({ row, qtyCheck, discountInapplicable, refBill }, index) => (
                    <div key={row.id} className="flex flex-col gap-1">
                      <div className="grid grid-cols-1 items-center gap-2.5 border border-line bg-subtle px-3 py-2.5 desk:grid-cols-[64px_minmax(0,1.5fr)_74px_minmax(0,1.15fr)_118px_34px]">
                        <Badge tone="neutral">Slot {index}</Badge>

                        <select
                          aria-label={`Produk slot ${index}`}
                          className={controlClass()}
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
                          className={cn(
                            controlClass(Boolean(qtyCheck.error)),
                            'font-mono tabular-nums',
                          )}
                          value={row.quantity}
                          onChange={(e) =>
                            updateRow(row.id, { quantity: e.target.value })
                          }
                          disabled={submitting}
                        />

                        <select
                          aria-label={`Diskon slot ${index}`}
                          className={controlClass(discountInapplicable)}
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
                          className="text-right text-[12.5px] text-ink-secondary tabular-nums"
                          title="Acuan lokal, tidak dikirim"
                        >
                          <div className="text-[10.5px] text-ink-muted">
                            Acuan lokal
                          </div>
                          <strong className="text-ink">
                            {refBill !== null ? formatIDR(refBill) : '—'}
                          </strong>
                        </div>

                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => removeRow(row.id)}
                          disabled={submitting || rows.length <= 1}
                          title="Hapus baris"
                          aria-label={`Hapus slot ${index}`}
                        >
                          <TrashIcon size={14} />
                        </Button>
                      </div>

                      {qtyCheck.error ? (
                        <span className={fieldErrorClass}>
                          Slot {index}: {qtyCheck.error}
                        </span>
                      ) : discountInapplicable ? (
                        <span className={fieldErrorClass}>
                          Slot {index}: Potongan tetap diskon melebihi harga
                          produk setelah diskon persen.
                        </span>
                      ) : null}
                    </div>
                  ),
                )}
              </div>

              {submitError ? (
                <Alert
                  tone="danger"
                  role="alert"
                  icon={<ShieldAlertIcon size={18} className="shrink-0" />}
                >
                  {submitError}
                </Alert>
              ) : null}

              <div className="flex flex-wrap items-center justify-between gap-3">
                <span className={hintClass}>
                  Total <strong>{rows.length}</strong> item akan dikemas menjadi{' '}
                  <strong>1 ciphertext</strong> kuantitas tunggal.
                </span>
                <Button
                  type="submit"
                  variant="primary"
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
                      <Spinner />
                      <span>Menghitung {rows.length} tagihan SIMD…</span>
                    </>
                  ) : (
                    <>
                      <LayersIcon size={15} />
                      <span>Hitung {rows.length} Tagihan (1 Operasi SIMD)</span>
                    </>
                  )}
                </Button>
              </div>
            </form>
          </CardBody>
        </Card>
      ) : null}

      {currentResult ? (
        <Card>
          <CardHeader title="Hasil Batch (SIMD)">
            <Badge tone="ok">
              <CheckCircleIcon size={13} />
              <span>1 ciphertext untuk {currentResult.n} tagihan</span>
            </Badge>
          </CardHeader>

          <CardBody className="flex flex-col gap-5">
            <MetricStrip>
              <Metric label="Packing SIMD">
                1 ciphertext → {currentResult.n} tagihan
              </Metric>
              <Metric label={<>Total Acuan ({currentResult.n} Item)</>}>
                {formatIDR(totalReference)}
              </Metric>
              <Metric label="Galat Maksimum" valueClassName="font-mono">
                {formatScientificError(maxAbsError)}
              </Metric>
            </MetricStrip>

            <div className="grid grid-cols-1 gap-6 desk:grid-cols-2">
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

            <div className="overflow-hidden border border-line">
              <Table>
                <thead>
                  <tr>
                    <Th>Slot</Th>
                    <Th>Produk</Th>
                    <Th numeric>Qty</Th>
                    <Th>Diskon</Th>
                    <Th numeric>Tagihan Terdekripsi</Th>
                    <Th numeric>Nilai Mentah CKKS</Th>
                    <Th numeric>Acuan Lokal</Th>
                    <Th numeric>Galat |e|</Th>
                  </tr>
                </thead>
                <TableBody>
                  {currentResult.slots.map((slot) => (
                    <Row key={slot.slot}>
                      <Td className="font-mono font-[650]">#{slot.slot}</Td>
                      <Td>
                        <span className="mr-1.5 font-mono font-semibold">
                          {slot.product_code}
                        </span>
                        <span>{slot.product_name}</span>
                      </Td>
                      <Td numeric className="font-mono">
                        {slot.quantity}
                      </Td>
                      <Td>
                        {slot.discount_code ? (
                          <Badge tone="accent">{slot.discount_code}</Badge>
                        ) : (
                          <span className="text-ink-muted">—</span>
                        )}
                      </Td>
                      <Td numeric className="font-bold">
                        {slot.bill_display}
                      </Td>
                      <Td
                        numeric
                        className="font-mono text-[12px] text-ink-secondary"
                      >
                        {slot.bill_raw}
                      </Td>
                      <Td numeric>{slot.reference_display}</Td>
                      <Td numeric className="font-mono text-[12px]">
                        {formatScientificError(slot.abs_error)}
                      </Td>
                    </Row>
                  ))}
                </TableBody>
              </Table>
            </div>

            {currentResult.padding_slots.length > 0 ? (
              <div className="flex flex-col gap-2.5">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div className="text-[13px] font-[650]">
                    Slot Sisa / Zero Padding (Slot {currentResult.n}–
                    {currentResult.n + currentResult.padding_slots.length - 1})
                  </div>
                  <Badge tone="neutral">Slot di luar n bernilai ≈ 0</Badge>
                </div>
                <SlotGrid columns={4}>
                  {currentResult.padding_slots.map((pad) => (
                    <Slot
                      key={pad.slot}
                      label={<>Slot {pad.slot} (padding)</>}
                      valueClassName="font-mono"
                    >
                      {pad.decrypted_raw}
                    </Slot>
                  ))}
                </SlotGrid>
              </div>
            ) : null}

            <RequestJsonPanel
              data={currentResult.request_json}
              title="Request JSON Batch (SIMD)"
            />
          </CardBody>
        </Card>
      ) : null}
    </div>
  )
}
