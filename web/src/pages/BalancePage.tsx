import { useCallback, useEffect, useState, type FormEvent } from 'react'
import {
  localApi,
  type DecryptedValue,
  type TopupLocalResponse,
} from '../api/local'
import { AccountGate } from '../components/AccountGate'
import { CiphertextPreview } from '../components/CiphertextPreview'
import {
  CheckCircleIcon,
  PlusIcon,
  RefreshIcon,
  ShieldAlertIcon,
} from '../components/Icons'
import { NegativeBalanceBanner } from '../components/NegativeBalanceBanner'
import { RequestJsonPanel } from '../components/RequestJsonPanel'
import { useApp } from '../context/appContextDef'
import { formatError, formatIDR, validateTopupAmount } from '../lib/format'

const TOPUP_PRESETS = [
  { label: '+25.000,75', value: '25000.75' },
  { label: '+50.000', value: '50000' },
  { label: '+100.000', value: '100000' },
  { label: '+500.000', value: '500000' },
]

function extractSentAmountPreview(requestJson: unknown): string {
  if (
    requestJson &&
    typeof requestJson === 'object' &&
    'amount' in requestJson &&
    typeof (requestJson as { amount?: unknown }).amount === 'string'
  ) {
    return (requestJson as { amount: string }).amount
  }
  return ''
}

export function BalancePage() {
  const { activeAccount, health } = useApp()
  const userId = activeAccount?.user_id ?? ''
  const activated = activeAccount?.activated ?? false

  const [balance, setBalance] = useState<DecryptedValue | null>(null)
  const [balanceUserId, setBalanceUserId] = useState('')
  const [fetching, setFetching] = useState(false)
  const [fetchError, setFetchError] = useState<string | null>(null)

  const [amountInput, setAmountInput] = useState('')
  const [touched, setTouched] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [topupError, setTopupError] = useState<string | null>(null)
  const [lastTopup, setLastTopup] = useState<{
    userId: string
    sentAmount: number
    response: TopupLocalResponse
  } | null>(null)

  const fetchBalance = useCallback(async (uid: string) => {
    setFetching(true)
    setFetchError(null)
    try {
      const res = await localApi.getBalance(uid)
      setBalance(res.balance)
      setBalanceUserId(uid)
    } catch (err) {
      setFetchError(formatError(err))
    } finally {
      setFetching(false)
    }
  }, [])

  useEffect(() => {
    if (!userId || !activated) return
    let cancelled = false
    localApi
      .getBalance(userId)
      .then((res) => {
        if (!cancelled) {
          setBalance(res.balance)
          setBalanceUserId(userId)
          setFetchError(null)
        }
      })
      .catch((err) => {
        if (!cancelled) {
          setFetchError(formatError(err))
        }
      })
    return () => {
      cancelled = true
    }
  }, [userId, activated])

  const currentBalance = balanceUserId === userId ? balance : null
  const currentLastTopup = lastTopup?.userId === userId ? lastTopup : null

  const validation = validateTopupAmount(amountInput)
  const showFieldError =
    (touched || amountInput.length > 0) && validation.error !== null

  async function handleTopup(e: FormEvent) {
    e.preventDefault()
    setTouched(true)
    setTopupError(null)

    const checked = validateTopupAmount(amountInput)
    if (checked.error !== null) {
      return
    }
    if (!userId) return

    setSubmitting(true)
    try {
      const res = await localApi.topup(userId, checked.value)
      setBalance(res.balance)
      setBalanceUserId(userId)
      setFetchError(null)
      setLastTopup({
        userId,
        sentAmount: checked.value,
        response: res,
      })
      setAmountInput('')
      setTouched(false)
    } catch (err) {
      setTopupError(formatError(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="stack-md">
      <div className="page-header">
        <div>
          <h1 className="page-title">Saldo &amp; Top-up</h1>
          <p className="page-subtitle">
            Periksa saldo terenkripsi dan isi saldo dengan enkripsi CKKS.
          </p>
        </div>
        {activeAccount && activated ? (
          <button
            type="button"
            className="btn"
            onClick={() => void fetchBalance(userId)}
            disabled={fetching || !health?.server_reachable}
          >
            {fetching ? (
              <span className="spinner" />
            ) : (
              <RefreshIcon size={15} />
            )}
            <span>Muat Ulang</span>
          </button>
        ) : null}
      </div>

      <AccountGate requireActivated />

      {activeAccount && activated ? (
        <>
          {currentBalance ? (
            <NegativeBalanceBanner balance={currentBalance} />
          ) : null}

          {/* Current Balance Card */}
          <section className="card">
            <div className="card-header">
              <div>
                <h2 className="card-title">Saldo Saat Ini</h2>
              </div>
              <span className="badge badge-neutral mono">
                {activeAccount.user_id} • {activeAccount.profile}
              </span>
            </div>

            <div className="card-body stack-sm">
              {fetchError ? (
                <div className="alert alert-danger" role="alert">
                  <ShieldAlertIcon size={18} style={{ flexShrink: 0 }} />
                  <div className="alert-body">
                    <div className="alert-title">Gagal mengambil saldo</div>
                    <div>{fetchError}</div>
                  </div>
                </div>
              ) : null}

              {currentBalance ? (
                <CiphertextPreview
                  label="Ciphertext Saldo di Server"
                  wireBadge="GET /api/v1/accounts/:id/balance"
                  decrypted={currentBalance}
                  decryptedLabel="Saldo Terdekripsi"
                />
              ) : !fetchError ? (
                <div className="empty-state" style={{ padding: '20px 12px' }}>
                  <span className="spinner" />
                  <div>Mengambil &amp; mendekripsi saldo…</div>
                </div>
              ) : null}
            </div>
          </section>

          {/* Top-up Form */}
          <section className="card">
            <div className="card-header">
              <div>
                <h2 className="card-title">Top-up Saldo</h2>
              </div>
            </div>

            <div className="card-body">
              <form
                className="form-stack"
                onSubmit={(e) => void handleTopup(e)}
                noValidate
              >
                <div className="field">
                  <label className="field-label" htmlFor="topup-amount">
                    <span>Nominal Top-up (IDR)</span>
                    <span className="field-hint tabular">
                      Maks. Rp8.000.000,00 • maks. 2 desimal
                    </span>
                  </label>
                  <div className="row" style={{ alignItems: 'stretch' }}>
                    <input
                      id="topup-amount"
                      type="text"
                      inputMode="decimal"
                      className={`input mono tabular${showFieldError ? ' invalid' : ''}`}
                      style={{ flex: '1 1 240px' }}
                      placeholder="Contoh: 50000 atau 25000.75"
                      value={amountInput}
                      onChange={(e) => {
                        setAmountInput(e.target.value)
                        if (topupError) setTopupError(null)
                      }}
                      onBlur={() => setTouched(true)}
                      disabled={submitting}
                      autoComplete="off"
                    />
                    <button
                      type="submit"
                      className="btn btn-primary"
                      disabled={
                        submitting ||
                        !health?.server_reachable ||
                        (amountInput.length > 0 && validation.error !== null)
                      }
                    >
                      {submitting ? (
                        <>
                          <span className="spinner" />
                          <span>Mengenkripsi &amp; mengirim…</span>
                        </>
                      ) : (
                        <>
                          <PlusIcon size={15} />
                          <span>Top-up Saldo</span>
                        </>
                      )}
                    </button>
                  </div>

                  {showFieldError ? (
                    <span className="field-error" role="alert">
                      {validation.error}
                    </span>
                  ) : validation.value !== null ? (
                    <span className="field-hint tabular">
                      Nominal yang akan dienkripsi:{' '}
                      <strong>{formatIDR(validation.value)}</strong>
                    </span>
                  ) : null}
                </div>

                <div className="row" style={{ gap: 8 }}>
                  <span className="field-hint">Isi cepat:</span>
                  {TOPUP_PRESETS.map((preset) => (
                    <button
                      key={preset.value}
                      type="button"
                      className="btn btn-sm"
                      disabled={submitting}
                      onClick={() => {
                        setAmountInput(preset.value)
                        setTouched(true)
                        setTopupError(null)
                      }}
                    >
                      {preset.label}
                    </button>
                  ))}
                </div>

                {topupError ? (
                  <div className="alert alert-danger" role="alert">
                    <ShieldAlertIcon size={18} style={{ flexShrink: 0 }} />
                    <div className="alert-body">
                      <div className="alert-title">Top-up gagal</div>
                      <div>{topupError}</div>
                    </div>
                  </div>
                ) : null}
              </form>
            </div>
          </section>

          {/* Last Topup Artifact Inspection */}
          {currentLastTopup ? (
            <section className="card">
              <div className="card-header">
                <div>
                  <h2 className="card-title">Hasil Top-up Terakhir</h2>
                </div>
                <span className="badge badge-ok tabular">
                  <CheckCircleIcon size={13} />
                  <span>+{formatIDR(currentLastTopup.sentAmount)}</span>
                </span>
              </div>

              <div className="card-body stack-md">
                <CiphertextPreview
                  label="Ciphertext Nominal Dikirim"
                  wireBadge="POST /api/v1/topup • amount"
                  rawPreview={extractSentAmountPreview(
                    currentLastTopup.response.request_json,
                  )}
                />

                <CiphertextPreview
                  label="Ciphertext Saldo Baru"
                  wireBadge="Respons server"
                  decrypted={currentLastTopup.response.balance}
                  decryptedLabel="Saldo Baru Terdekripsi"
                />

                <RequestJsonPanel
                  data={currentLastTopup.response.request_json}
                  title="Request JSON Top-up"
                />
              </div>
            </section>
          ) : null}
        </>
      ) : null}
    </div>
  )
}
