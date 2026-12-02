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
    <div className="stack-md">
      <div className="page-header">
        <div>
          <h1 className="page-title">Riwayat Transaksi</h1>
          <p className="page-subtitle">
            Riwayat didekripsi lokal dari ciphertext metadata dan tagihan
            server.
          </p>
        </div>
        {activeAccount && activated ? (
          <button
            type="button"
            className="btn"
            onClick={() => void fetchHistory(userId)}
            disabled={loading || !health?.server_reachable}
          >
            {loading ? <span className="spinner" /> : <RefreshIcon size={15} />}
            <span>Muat Ulang</span>
          </button>
        ) : null}
      </div>

      <AccountGate requireActivated />

      {activeAccount && activated ? (
        <section className="card">
          <div className="card-header">
            <div>
              <h2 className="card-title">Log Transaksi Terdekripsi</h2>
            </div>
            <span className="badge badge-neutral tabular">
              {currentItems.length} transaksi
            </span>
          </div>

          {error ? (
            <div className="card-body">
              <div className="alert alert-danger" role="alert">
                <ShieldAlertIcon size={18} style={{ flexShrink: 0 }} />
                <div className="alert-body">
                  <div className="alert-title">Gagal memuat riwayat</div>
                  <div>{error}</div>
                </div>
              </div>
            </div>
          ) : isInitialLoad ? (
            <div className="empty-state">
              <span className="spinner" />
              <div>Mengambil &amp; mendekripsi riwayat transaksi…</div>
            </div>
          ) : currentItems.length === 0 ? (
            <div className="empty-state">
              <HistoryIcon size={28} style={{ color: 'var(--ink-muted)' }} />
              <div className="empty-state-title">Belum ada transaksi</div>
              <div>
                Transaksi yang Anda lakukan di halaman Belanja akan muncul di
                sini setelah didekripsi lokal.
              </div>
            </div>
          ) : (
            <div className="table-wrap">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Waktu</th>
                    <th>ID Transaksi</th>
                    <th>Produk</th>
                    <th className="num">Qty</th>
                    <th>Diskon</th>
                    <th className="num">Tagihan</th>
                    <th className="num">Detail</th>
                  </tr>
                </thead>
                <tbody>
                  {currentItems.map((tx) => {
                    const isOpen = expandedId === tx.transaction_id
                    return (
                      <Fragment key={tx.transaction_id}>
                        <tr>
                          <td
                            className="tabular"
                            style={{ whiteSpace: 'nowrap' }}
                          >
                            {formatTimestamp(tx.created_at)}
                          </td>
                          <td
                            className="mono"
                            style={{
                              fontSize: 12,
                              color: 'var(--ink-secondary)',
                            }}
                            title={tx.transaction_id}
                          >
                            {tx.transaction_id.length > 14
                              ? `${tx.transaction_id.slice(0, 14)}…`
                              : tx.transaction_id}
                          </td>
                          <td>
                            {tx.product_id_valid ? (
                              <div>
                                <span
                                  className="mono"
                                  style={{ fontWeight: 650, marginRight: 6 }}
                                >
                                  {tx.product_code}
                                </span>
                                <span>{tx.product_name}</span>
                              </div>
                            ) : (
                              <span className="badge badge-danger">
                                ID tidak valid (raw: {tx.product_id_raw})
                              </span>
                            )}
                          </td>
                          <td className="num">
                            {tx.quantity_valid ? (
                              <span
                                className="mono"
                                style={{ fontWeight: 600 }}
                              >
                                {tx.quantity}
                              </span>
                            ) : (
                              <span className="badge badge-danger">
                                Tidak valid ({tx.quantity_raw})
                              </span>
                            )}
                          </td>
                          <td>
                            {!tx.discount_id_valid ? (
                              <span className="badge badge-danger">
                                ID tidak valid (raw: {tx.discount_id_raw})
                              </span>
                            ) : tx.discount_code ? (
                              <span className="badge badge-accent mono">
                                {tx.discount_code}
                              </span>
                            ) : (
                              <span style={{ color: 'var(--ink-muted)' }}>
                                Tanpa diskon
                              </span>
                            )}
                          </td>
                          <td className="num" style={{ fontWeight: 700 }}>
                            {tx.bill.display}
                          </td>
                          <td className="num">
                            <button
                              type="button"
                              className="btn btn-sm"
                              onClick={() =>
                                setExpandedId(isOpen ? null : tx.transaction_id)
                              }
                              aria-expanded={isOpen}
                            >
                              <span>{isOpen ? 'Tutup' : 'Detail'}</span>
                              <ChevronIcon open={isOpen} size={13} />
                            </button>
                          </td>
                        </tr>

                        {isOpen ? (
                          <tr className="detail-row">
                            <td colSpan={7} className="detail-cell">
                              <div className="stack-md">
                                <div className="row-between">
                                  <span
                                    className="mono"
                                    style={{
                                      fontSize: 12,
                                      color: 'var(--ink-secondary)',
                                    }}
                                  >
                                    ID Transaksi: {tx.transaction_id}
                                  </span>
                                  <span className="badge badge-neutral">
                                    Vektor Metadata (3 slot)
                                  </span>
                                </div>

                                <div className="slot-pills">
                                  <div className="slot-pill">
                                    <span className="slot-pill-idx">
                                      Slot 0 • product_id
                                    </span>
                                    <span className="slot-pill-main">
                                      {tx.product_id_valid
                                        ? `#${tx.product_id} (${tx.product_code} — ${tx.product_name})`
                                        : 'ID tidak valid'}
                                    </span>
                                    <span className="slot-pill-raw">
                                      mentah:{' '}
                                      {tx.metadata_raw[0] ?? tx.product_id_raw}
                                    </span>
                                  </div>

                                  <div className="slot-pill">
                                    <span className="slot-pill-idx">
                                      Slot 1 • quantity
                                    </span>
                                    <span className="slot-pill-main">
                                      {tx.quantity_valid
                                        ? `${tx.quantity}`
                                        : 'Tidak valid'}
                                    </span>
                                    <span className="slot-pill-raw">
                                      mentah:{' '}
                                      {tx.metadata_raw[1] ?? tx.quantity_raw}
                                    </span>
                                  </div>

                                  <div className="slot-pill">
                                    <span className="slot-pill-idx">
                                      Slot 2 • discount_id
                                    </span>
                                    <span className="slot-pill-main">
                                      {tx.discount_id_valid
                                        ? `#${tx.discount_id} (${tx.discount_code || 'Tanpa diskon'})`
                                        : 'ID tidak valid'}
                                    </span>
                                    <span className="slot-pill-raw">
                                      mentah:{' '}
                                      {tx.metadata_raw[2] ?? tx.discount_id_raw}
                                    </span>
                                  </div>
                                </div>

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
                </tbody>
              </table>
            </div>
          )}
        </section>
      ) : null}
    </div>
  )
}
