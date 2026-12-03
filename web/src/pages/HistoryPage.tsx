import { Fragment, useCallback, useEffect, useState } from 'react'
import { localApi, type TransactionItem } from '../api/local'
import { AccountGate } from '../components/AccountGate'
import { CiphertextPreview } from '../components/CiphertextPreview'
import {
  ChevronIcon,
  HistoryIcon,
  RefreshIcon,
  ShieldAlertIcon,
} from '../components/Icons'
import { Alert } from '../components/ui/Alert'
import { Badge } from '../components/ui/Badge'
import { Button } from '../components/ui/Button'
import { Card, CardBody, CardHeader } from '../components/ui/Card'
import { EmptyState } from '../components/ui/EmptyState'
import { PageHeader } from '../components/ui/PageHeader'
import { Spinner } from '../components/ui/Spinner'
import { Slot, SlotGrid } from '../components/ui/Stat'
import { Row, Table, TableBody, Td, Th } from '../components/ui/Table'
import { useApp } from '../context/appContextDef'
import { formatError, formatTimestamp } from '../lib/format'

export function HistoryPage() {
  const { activeAccount, health } = useApp()
  const userId = activeAccount?.user_id ?? ''
  const activated = activeAccount?.activated ?? false

  const [items, setItems] = useState<TransactionItem[]>([])
  const [itemsUserId, setItemsUserId] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [expandedId, setExpandedId] = useState<string | null>(null)

  const fetchHistory = useCallback(async (uid: string) => {
    setLoading(true)
    setError(null)
    try {
      const res = await localApi.getTransactions(uid)
      setItems(res.transactions ?? [])
      setItemsUserId(uid)
    } catch (err) {
      setError(formatError(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    if (!userId || !activated) return
    let cancelled = false
    localApi
      .getTransactions(userId)
      .then((res) => {
        if (!cancelled) {
          setItems(res.transactions ?? [])
          setItemsUserId(userId)
          setError(null)
          setExpandedId(null)
        }
      })
      .catch((err) => {
        if (!cancelled) {
          setError(formatError(err))
        }
      })
    return () => {
      cancelled = true
    }
  }, [userId, activated])

  const currentItems = itemsUserId === userId ? items : []
  const isInitialLoad =
    Boolean(activeAccount && activated) && itemsUserId !== userId && !error

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title="Riwayat Transaksi"
        description="Riwayat didekripsi lokal dari ciphertext metadata dan tagihan server."
      >
        {activeAccount && activated ? (
          <Button
            onClick={() => void fetchHistory(userId)}
            disabled={loading || !health?.server_reachable}
          >
            {loading ? <Spinner /> : <RefreshIcon size={15} />}
            <span>Muat Ulang</span>
          </Button>
        ) : null}
      </PageHeader>

      <AccountGate requireActivated />

      {activeAccount && activated ? (
        <Card>
          <CardHeader title="Log Transaksi Terdekripsi">
            <Badge tone="neutral">
              <span className="tabular-nums">
                {currentItems.length} transaksi
              </span>
            </Badge>
          </CardHeader>

          {error ? (
            <CardBody>
              <Alert
                tone="danger"
                role="alert"
                icon={<ShieldAlertIcon size={18} className="shrink-0" />}
                title="Gagal memuat riwayat"
              >
                {error}
              </Alert>
            </CardBody>
          ) : isInitialLoad ? (
            <EmptyState>
              <Spinner />
              <div>Mengambil &amp; mendekripsi riwayat transaksi…</div>
            </EmptyState>
          ) : currentItems.length === 0 ? (
            <EmptyState
              icon={<HistoryIcon size={28} className="text-ink-muted" />}
              title="Belum ada transaksi"
            >
              <div>
                Transaksi yang Anda lakukan di halaman Belanja akan muncul di
                sini setelah didekripsi lokal.
              </div>
            </EmptyState>
          ) : (
            <Table>
              <thead>
                <tr>
                  <Th>Waktu</Th>
                  <Th>ID Transaksi</Th>
                  <Th>Produk</Th>
                  <Th numeric>Qty</Th>
                  <Th>Diskon</Th>
                  <Th numeric>Tagihan</Th>
                  <Th numeric>Detail</Th>
                </tr>
              </thead>
              <TableBody>
                {currentItems.map((tx) => {
                  const isOpen = expandedId === tx.transaction_id
                  return (
                    <Fragment key={tx.transaction_id}>
                      <Row>
                        <Td className="whitespace-nowrap tabular-nums">
                          {formatTimestamp(tx.created_at)}
                        </Td>
                        <Td
                          className="font-mono text-[12px] text-ink-secondary"
                          title={tx.transaction_id}
                        >
                          {tx.transaction_id.length > 14
                            ? `${tx.transaction_id.slice(0, 14)}…`
                            : tx.transaction_id}
                        </Td>
                        <Td>
                          {tx.product_id_valid ? (
                            <div>
                              <span className="mr-1.5 font-mono font-[650]">
                                {tx.product_code}
                              </span>
                              <span>{tx.product_name}</span>
                            </div>
                          ) : (
                            <Badge tone="danger">
                              ID tidak valid (raw: {tx.product_id_raw})
                            </Badge>
                          )}
                        </Td>
                        <Td numeric>
                          {tx.quantity_valid ? (
                            <span className="font-mono font-semibold">
                              {tx.quantity}
                            </span>
                          ) : (
                            <Badge tone="danger">
                              Tidak valid ({tx.quantity_raw})
                            </Badge>
                          )}
                        </Td>
                        <Td>
                          {!tx.discount_id_valid ? (
                            <Badge tone="danger">
                              ID tidak valid (raw: {tx.discount_id_raw})
                            </Badge>
                          ) : tx.discount_code ? (
                            <Badge tone="accent">{tx.discount_code}</Badge>
                          ) : (
                            <span className="text-ink-muted">Tanpa diskon</span>
                          )}
                        </Td>
                        <Td numeric className="font-bold">
                          {tx.bill.display}
                        </Td>
                        <Td numeric>
                          <Button
                            size="sm"
                            onClick={() =>
                              setExpandedId(isOpen ? null : tx.transaction_id)
                            }
                            aria-expanded={isOpen}
                          >
                            <span>{isOpen ? 'Tutup' : 'Detail'}</span>
                            <ChevronIcon open={isOpen} size={13} />
                          </Button>
                        </Td>
                      </Row>

                      {isOpen ? (
                        <tr>
                          <td
                            colSpan={7}
                            className="border-b border-line bg-subtle px-5 py-4.5 align-middle"
                          >
                            <div className="flex flex-col gap-5">
                              <div className="flex flex-wrap items-center justify-between gap-3">
                                <span className="font-mono text-[12px] text-ink-secondary">
                                  ID Transaksi: {tx.transaction_id}
                                </span>
                                <Badge tone="neutral">
                                  Vektor Metadata (3 slot)
                                </Badge>
                              </div>

                              <SlotGrid columns={3}>
                                <Slot
                                  label="Slot 0 • product_id"
                                  raw={
                                    <>
                                      mentah:{' '}
                                      {tx.metadata_raw[0] ?? tx.product_id_raw}
                                    </>
                                  }
                                >
                                  {tx.product_id_valid
                                    ? `#${tx.product_id} (${tx.product_code} — ${tx.product_name})`
                                    : 'ID tidak valid'}
                                </Slot>

                                <Slot
                                  label="Slot 1 • quantity"
                                  raw={
                                    <>
                                      mentah:{' '}
                                      {tx.metadata_raw[1] ?? tx.quantity_raw}
                                    </>
                                  }
                                >
                                  {tx.quantity_valid
                                    ? `${tx.quantity}`
                                    : 'Tidak valid'}
                                </Slot>

                                <Slot
                                  label="Slot 2 • discount_id"
                                  raw={
                                    <>
                                      mentah:{' '}
                                      {tx.metadata_raw[2] ?? tx.discount_id_raw}
                                    </>
                                  }
                                >
                                  {tx.discount_id_valid
                                    ? `#${tx.discount_id} (${tx.discount_code || 'Tanpa diskon'})`
                                    : 'ID tidak valid'}
                                </Slot>
                              </SlotGrid>

                              <CiphertextPreview
                                label="Ciphertext Metadata"
                                wireBadge="metadata [product_id, qty, discount_id]"
                                ciphertext={tx.metadata_preview}
                              />

                              <CiphertextPreview
                                label="Ciphertext Tagihan"
                                wireBadge="bill"
                                decrypted={tx.bill}
                                decryptedLabel="Tagihan Terdekripsi"
                              />
                            </div>
                          </td>
                        </tr>
                      ) : null}
                    </Fragment>
                  )
                })}
              </TableBody>
            </Table>
          )}
        </Card>
      ) : null}
    </div>
  )
}
