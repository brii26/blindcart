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
import { Alert } from '../components/ui/Alert'
import { Badge } from '../components/ui/Badge'
import { Button } from '../components/ui/Button'
import { Card, CardBody, CardHeader } from '../components/ui/Card'
import { EmptyState } from '../components/ui/EmptyState'
import { PageHeader } from '../components/ui/PageHeader'
import { Spinner } from '../components/ui/Spinner'
import {
  controlClass,
  fieldClass,
  fieldErrorClass,
  fieldLabelClass,
  hintClass,
} from '../components/ui/styles'
import { cn } from '../lib/cn'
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
    <div className="flex flex-col gap-5">
      <PageHeader
        title="Saldo & Top-up"
        description="Periksa saldo terenkripsi dan isi saldo dengan enkripsi CKKS."
      >
        {activeAccount && activated ? (
          <Button
            onClick={() => void fetchBalance(userId)}
            disabled={fetching || !health?.server_reachable}
          >
            {fetching ? <Spinner /> : <RefreshIcon size={15} />}
            <span>Muat Ulang</span>
          </Button>
        ) : null}
      </PageHeader>

      <AccountGate requireActivated />

      {activeAccount && activated ? (
        <>
          {currentBalance ? (
            <NegativeBalanceBanner balance={currentBalance} />
          ) : null}

          <Card>
            <CardHeader title="Saldo Saat Ini">
              <Badge tone="neutral">
                {activeAccount.user_id} • {activeAccount.profile}
              </Badge>
            </CardHeader>

            <CardBody className="flex flex-col gap-2.5">
              {fetchError ? (
                <Alert
                  tone="danger"
                  role="alert"
                  icon={<ShieldAlertIcon size={18} className="shrink-0" />}
                  title="Gagal mengambil saldo"
                >
                  {fetchError}
                </Alert>
              ) : null}

              {currentBalance ? (
                <CiphertextPreview
                  label="Ciphertext Saldo di Server"
                  wireBadge="GET /api/v1/accounts/:id/balance"
                  decrypted={currentBalance}
                  decryptedLabel="Saldo Terdekripsi"
                />
              ) : !fetchError ? (
                <EmptyState compact>
                  <Spinner />
                  <div>Mengambil &amp; mendekripsi saldo…</div>
                </EmptyState>
              ) : null}
            </CardBody>
          </Card>

          <Card>
            <CardHeader title="Top-up Saldo" />

            <CardBody>
              <form
                className="flex flex-col gap-4"
                onSubmit={(e) => void handleTopup(e)}
                noValidate
              >
                <div className={fieldClass}>
                  <label className={fieldLabelClass} htmlFor="topup-amount">
                    <span>Nominal Top-up (IDR)</span>
                    <span className={cn(hintClass, 'tabular-nums')}>
                      Maks. Rp8.000.000,00 • maks. 2 desimal
                    </span>
                  </label>
                  <div className="flex flex-wrap items-stretch gap-2.5">
                    <input
                      id="topup-amount"
                      type="text"
                      inputMode="decimal"
                      className={cn(
                        controlClass(showFieldError),
                        'flex-[1_1_240px] font-mono tabular-nums',
                      )}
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
                    <Button
                      type="submit"
                      variant="primary"
                      disabled={
                        submitting ||
                        !health?.server_reachable ||
                        (amountInput.length > 0 && validation.error !== null)
                      }
                    >
                      {submitting ? (
                        <>
                          <Spinner />
                          <span>Mengenkripsi &amp; mengirim…</span>
                        </>
                      ) : (
                        <>
                          <PlusIcon size={15} />
                          <span>Top-up Saldo</span>
                        </>
                      )}
                    </Button>
                  </div>

                  {showFieldError ? (
                    <span className={fieldErrorClass} role="alert">
                      {validation.error}
                    </span>
                  ) : validation.value !== null ? (
                    <span className={cn(hintClass, 'tabular-nums')}>
                      Nominal yang akan dienkripsi:{' '}
                      <strong>{formatIDR(validation.value)}</strong>
                    </span>
                  ) : null}
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <span className={hintClass}>Isi cepat:</span>
                  {TOPUP_PRESETS.map((preset) => (
                    <Button
                      key={preset.value}
                      size="sm"
                      disabled={submitting}
                      onClick={() => {
                        setAmountInput(preset.value)
                        setTouched(true)
                        setTopupError(null)
                      }}
                    >
                      {preset.label}
                    </Button>
                  ))}
                </div>

                {topupError ? (
                  <Alert
                    tone="danger"
                    role="alert"
                    icon={<ShieldAlertIcon size={18} className="shrink-0" />}
                    title="Top-up gagal"
                  >
                    {topupError}
                  </Alert>
                ) : null}
              </form>
            </CardBody>
          </Card>

          {currentLastTopup ? (
            <Card>
              <CardHeader title="Hasil Top-up Terakhir">
                <Badge tone="ok">
                  <CheckCircleIcon size={13} />
                  <span className="tabular-nums">
                    +{formatIDR(currentLastTopup.sentAmount)}
                  </span>
                </Badge>
              </CardHeader>

              <CardBody className="flex flex-col gap-5">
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
              </CardBody>
            </Card>
          ) : null}
        </>
      ) : null}
    </div>
  )
}
