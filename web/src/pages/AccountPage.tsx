import { useState, type FormEvent } from 'react'
import {
  localApi,
  type ActivateLocalResponse,
  type KeyKind,
} from '../api/local'
import { CiphertextPreview } from '../components/CiphertextPreview'
import {
  CheckCircleIcon,
  DownloadIcon,
  KeyIcon,
  ShieldAlertIcon,
  UploadIcon,
} from '../components/Icons'
import { RequestJsonPanel } from '../components/RequestJsonPanel'
import { Alert } from '../components/ui/Alert'
import { Badge, ProfileBadge } from '../components/ui/Badge'
import { Button } from '../components/ui/Button'
import { Card, CardBody, CardHeader } from '../components/ui/Card'
import { Modal } from '../components/ui/Modal'
import { PageHeader } from '../components/ui/PageHeader'
import { Spinner } from '../components/ui/Spinner'
import { DetailGrid, DetailItem } from '../components/ui/Stat'
import {
  controlClass,
  fieldClass,
  fieldErrorClass,
  fieldLabelClass,
  hintClass,
} from '../components/ui/styles'
import { Row, Table, TableBody, Td, Th } from '../components/ui/Table'
import { useApp } from '../context/appContextDef'
import { cn } from '../lib/cn'
import { formatBytes, formatError, validateUserId } from '../lib/format'

const PROFILE_HINTS: Record<string, string> = {
  P1: 'P1 — LogN=14 (default, lebih cepat)',
  P2: 'P2 — LogN=15 (satu level perkalian tambahan)',
}

const EXPORT_ITEMS: Array<{
  kind: KeyKind
  filename: string
  desc: string
  sensitive?: boolean
}> = [
  {
    kind: 'params',
    filename: 'params.bin',
    desc: 'Parameter CKKS (ring & skala).',
  },
  {
    kind: 'public',
    filename: 'public.key',
    desc: 'Kunci publik untuk enkripsi.',
  },
  {
    kind: 'relin',
    filename: 'relin.key',
    desc: 'Kunci relinearisasi perkalian.',
  },
  {
    kind: 'secret',
    filename: 'secret.key',
    desc: 'Kunci rahasia dekripsi. Jangan dibagikan.',
    sensitive: true,
  },
]

function triggerDownload(url: string, filename: string) {
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
}

export function AccountPage() {
  const {
    health,
    accounts,
    keysDir,
    activeAccount,
    setActiveUserId,
    refreshAll,
  } = useApp()

  const profiles = health?.profiles?.length ? health.profiles : ['P1', 'P2']
  const defaultProfile = health?.default_profile || profiles[0] || 'P1'

  // Create account form
  const [newUserId, setNewUserId] = useState('')
  const [selectedProfile, setSelectedProfile] = useState('')
  const [creating, setCreating] = useState(false)
  const [createError, setCreateError] = useState<string | null>(null)
  const [createSuccess, setCreateSuccess] = useState<string | null>(null)

  // Activate state
  const [activating, setActivating] = useState(false)
  const [activateError, setActivateError] = useState<string | null>(null)
  const [activateResult, setActivateResult] =
    useState<ActivateLocalResponse | null>(null)

  // Secret export modal
  const [secretModalOpen, setSecretModalOpen] = useState(false)

  // Import account form
  const [importUserId, setImportUserId] = useState('')
  const [importOverwrite, setImportOverwrite] = useState(false)
  const [importFiles, setImportFiles] = useState<
    Partial<Record<KeyKind, File>>
  >({})
  const [importInputKey, setImportInputKey] = useState(0)
  const [importing, setImporting] = useState(false)
  const [importError, setImportError] = useState<string | null>(null)
  const [importSuccess, setImportSuccess] = useState<string | null>(null)

  const effectiveProfile = selectedProfile || defaultProfile
  const userIdValidation = newUserId ? validateUserId(newUserId) : null

  async function handleCreateAccount(e: FormEvent) {
    e.preventDefault()
    setCreateError(null)
    setCreateSuccess(null)

    const trimmed = newUserId.trim()
    const validationErr = validateUserId(trimmed)
    if (validationErr) {
      setCreateError(validationErr)
      return
    }

    setCreating(true)
    try {
      const created = await localApi.createAccount({
        user_id: trimmed,
        profile: effectiveProfile,
      })
      await refreshAll(created.user_id)
      setNewUserId('')
      setActivateResult(null)
      setActivateError(null)
      setCreateSuccess(
        `Kunci CKKS untuk akun "${created.user_id}" (${created.profile}) berhasil dibuat dan disimpan di keystore lokal.`,
      )
    } catch (err) {
      setCreateError(formatError(err))
    } finally {
      setCreating(false)
    }
  }

  async function handleActivate() {
    if (!activeAccount) return
    setActivateError(null)
    setActivating(true)
    try {
      const res = await localApi.activateAccount(activeAccount.user_id)
      setActivateResult(res)
      await refreshAll(activeAccount.user_id)
    } catch (err) {
      setActivateError(formatError(err))
    } finally {
      setActivating(false)
    }
  }

  function handleExportClick(kind: KeyKind, filename: string) {
    if (!activeAccount) return
    if (kind === 'secret') {
      setSecretModalOpen(true)
      return
    }
    triggerDownload(
      localApi.exportKeyUrl(activeAccount.user_id, kind),
      filename,
    )
  }

  function confirmSecretDownload() {
    if (!activeAccount) return
    triggerDownload(
      localApi.exportKeyUrl(activeAccount.user_id, 'secret'),
      'secret.key',
    )
    setSecretModalOpen(false)
  }

  async function handleImportAccount(e: FormEvent) {
    e.preventDefault()
    setImportError(null)
    setImportSuccess(null)

    const trimmed = importUserId.trim()
    const validationErr = validateUserId(trimmed)
    if (validationErr) {
      setImportError(validationErr)
      return
    }

    const requiredKinds: KeyKind[] = ['params', 'secret', 'public', 'relin']
    const missing = requiredKinds.filter((k) => !importFiles[k])
    if (missing.length > 0) {
      setImportError(
        `Lengkapi keempat berkas kunci sebelum impor (belum dipilih: ${missing.join(', ')}).`,
      )
      return
    }

    const formData = new FormData()
    formData.append('user_id', trimmed)
    if (importOverwrite) {
      formData.append('overwrite', 'true')
    }
    for (const kind of requiredKinds) {
      const file = importFiles[kind]
      if (file) {
        formData.append(kind, file)
      }
    }

    setImporting(true)
    try {
      const res = await localApi.importAccount(formData)
      await refreshAll(res.account.user_id)
      setImportUserId('')
      setImportOverwrite(false)
      setImportFiles({})
      setImportInputKey((k) => k + 1)
      setActivateResult(null)
      setImportSuccess(
        `Akun "${res.account.user_id}" (${res.account.profile}) berhasil diimpor dan lolos validasi kriptografi lokal.`,
      )
    } catch (err) {
      setImportError(formatError(err))
    } finally {
      setImporting(false)
    }
  }

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title="Akun & Kunci CKKS"
        description="Buat akun, aktivasi ke server, serta ekspor dan impor berkas kunci lokal."
      >
        {keysDir ? (
          <Badge tone="neutral" title={`Direktori keystore: ${keysDir}`}>
            {accounts.length} akun lokal
          </Badge>
        ) : null}
      </PageHeader>

      {activeAccount ? (
        <Card>
          <CardHeader title="Akun Aktif">
            <div className="flex flex-wrap items-center gap-2.5">
              <ProfileBadge profile={activeAccount.profile} />
              <Badge tone={activeAccount.activated ? 'ok' : 'warn'}>
                {activeAccount.activated
                  ? 'Aktif di server'
                  : 'Belum diaktivasi'}
              </Badge>
            </div>
          </CardHeader>

          <CardBody className="flex flex-col gap-5">
            <DetailGrid>
              <DetailItem label="User ID" valueClassName="font-mono font-[650]">
                {activeAccount.user_id}
              </DetailItem>
              <DetailItem label="Profil CKKS">
                {PROFILE_HINTS[activeAccount.profile] ?? activeAccount.profile}
              </DetailItem>
              <DetailItem label="Format & Lattigo" valueClassName="font-mono">
                v{activeAccount.format_version} •{' '}
                {activeAccount.lattigo_version || '—'}
              </DetailItem>
              <DetailItem label="Server URL" valueClassName="font-mono">
                {activeAccount.server_url || health?.server_url || '—'}
              </DetailItem>
              <DetailItem
                label="Direktori Keystore"
                className="col-span-full"
                valueClassName="font-mono"
              >
                {activeAccount.path}
              </DetailItem>
            </DetailGrid>

            {!activeAccount.activated ? (
              <Alert
                tone="info"
                icon={<KeyIcon size={18} className="mt-0.5 shrink-0" />}
                bodyClassName="flex flex-wrap items-center justify-between gap-3"
              >
                <div>
                  <div className="mb-0.5 font-bold tracking-[-0.01em]">
                    Aktivasi ke server toko
                  </div>
                  <div>
                    Mengirim <code className="font-mono">params.bin</code>,{' '}
                    <code className="font-mono">public.key</code>,{' '}
                    <code className="font-mono">relin.key</code>, dan ciphertext
                    saldo awal <strong className="tabular-nums">Rp0,00</strong>.
                  </div>
                </div>
                <Button
                  variant="primary"
                  onClick={() => void handleActivate()}
                  disabled={activating || !health?.server_reachable}
                >
                  {activating ? (
                    <>
                      <Spinner />
                      <span>Mengaktivasi…</span>
                    </>
                  ) : (
                    <span>Aktivasi ({activeAccount.user_id})</span>
                  )}
                </Button>
              </Alert>
            ) : null}

            {activateError ? (
              <Alert
                tone="danger"
                role="alert"
                icon={<ShieldAlertIcon size={18} className="shrink-0" />}
                title="Aktivasi gagal"
              >
                {activateError}
              </Alert>
            ) : null}

            {activateResult &&
            activateResult.user_id === activeAccount.user_id ? (
              <div className="flex flex-col gap-2.5">
                <Alert
                  tone="ok"
                  role="status"
                  icon={<CheckCircleIcon size={17} className="shrink-0" />}
                >
                  Akun{' '}
                  <strong className="font-mono">
                    {activateResult.user_id}
                  </strong>{' '}
                  aktif ({activateResult.status}).
                </Alert>
                <CiphertextPreview
                  label="Ciphertext Saldo Awal"
                  wireBadge="POST /api/v1/activate • balance"
                  decrypted={activateResult.balance}
                  decryptedLabel="Saldo Awal Terdekripsi"
                />
                <RequestJsonPanel
                  data={activateResult.request_json}
                  title="Request JSON Aktivasi"
                />
              </div>
            ) : null}

            <div className="border-t border-line pt-4">
              <div className={cn(fieldLabelClass, 'mb-2.5')}>
                <span>Ekspor Berkas Kunci</span>
                <span className={hintClass}>
                  Cadangan untuk pemulihan akun lintas sesi
                </span>
              </div>

              <div className="grid grid-cols-1 border-t border-l border-line desk:grid-cols-4">
                {EXPORT_ITEMS.map(({ kind, filename, desc, sensitive }) => (
                  <div
                    key={kind}
                    className={cn(
                      'flex flex-col justify-between gap-3 border-r border-b border-line px-4 py-3.5',
                      sensitive ? 'bg-danger-soft' : 'bg-white',
                    )}
                  >
                    <div>
                      <div
                        className={cn(
                          'font-mono text-[13px] font-bold',
                          sensitive ? 'text-danger' : 'text-ink',
                        )}
                      >
                        {filename}
                      </div>
                      <div className="mt-1 text-[12px] leading-[1.45] text-ink-secondary">
                        {desc}
                      </div>
                    </div>
                    <Button
                      size="sm"
                      variant={sensitive ? 'dangerOutline' : 'default'}
                      onClick={() => handleExportClick(kind, filename)}
                    >
                      <DownloadIcon size={13} />
                      <span>Unduh</span>
                    </Button>
                  </div>
                ))}
              </div>
            </div>
          </CardBody>
        </Card>
      ) : null}

      <div className="grid grid-cols-1 gap-6 desk:grid-cols-2">
        <Card>
          <CardHeader title="Buat Akun Baru" />

          <CardBody>
            <form
              className="flex flex-col gap-4"
              onSubmit={(e) => void handleCreateAccount(e)}
              noValidate
            >
              <div className={fieldClass}>
                <label className={fieldLabelClass} htmlFor="create-user-id">
                  <span>User ID</span>
                  <span className={hintClass}>a-z, 0-9, _ (3–32)</span>
                </label>
                <input
                  id="create-user-id"
                  type="text"
                  className={cn(
                    controlClass(Boolean(userIdValidation)),
                    'font-mono',
                  )}
                  placeholder="mis. alice"
                  value={newUserId}
                  onChange={(e) => setNewUserId(e.target.value)}
                  disabled={creating}
                  autoComplete="off"
                />
                {userIdValidation ? (
                  <span className={fieldErrorClass}>{userIdValidation}</span>
                ) : null}
              </div>

              <div className={fieldClass}>
                <label className={fieldLabelClass} htmlFor="create-profile">
                  <span>Profil CKKS</span>
                </label>
                <select
                  id="create-profile"
                  className={controlClass()}
                  value={effectiveProfile}
                  onChange={(e) => setSelectedProfile(e.target.value)}
                  disabled={creating}
                >
                  {profiles.map((p) => (
                    <option key={p} value={p}>
                      {PROFILE_HINTS[p] ?? p}
                    </option>
                  ))}
                </select>
                <span className={hintClass}>
                  Pembuatan kunci profil P2 memerlukan beberapa detik.
                </span>
              </div>

              {createError ? (
                <Alert
                  tone="danger"
                  role="alert"
                  icon={<ShieldAlertIcon size={17} className="shrink-0" />}
                >
                  {createError}
                </Alert>
              ) : null}

              {createSuccess ? (
                <Alert
                  tone="ok"
                  role="status"
                  icon={<CheckCircleIcon size={17} className="shrink-0" />}
                >
                  {createSuccess}
                </Alert>
              ) : null}

              <div className="flex flex-wrap items-center gap-2.5">
                <Button
                  type="submit"
                  variant="primary"
                  disabled={creating || Boolean(userIdValidation)}
                >
                  {creating ? (
                    <>
                      <Spinner />
                      <span>Membuat kunci {effectiveProfile}…</span>
                    </>
                  ) : (
                    <>
                      <KeyIcon size={15} />
                      <span>Generate Keys</span>
                    </>
                  )}
                </Button>
              </div>
            </form>
          </CardBody>
        </Card>

        <Card>
          <CardHeader title="Impor Kunci Lokal" />

          <CardBody>
            <form
              className="flex flex-col gap-4"
              onSubmit={(e) => void handleImportAccount(e)}
              noValidate
            >
              <div className={fieldClass}>
                <label className={fieldLabelClass} htmlFor="import-user-id">
                  <span>User ID Tujuan</span>
                </label>
                <input
                  id="import-user-id"
                  type="text"
                  className={cn(controlClass(), 'font-mono')}
                  placeholder="mis. alice"
                  value={importUserId}
                  onChange={(e) => setImportUserId(e.target.value)}
                  disabled={importing}
                  autoComplete="off"
                />
              </div>

              <div className="grid grid-cols-2 gap-2.5" key={importInputKey}>
                {EXPORT_ITEMS.map(({ kind, filename }) => {
                  const chosen = importFiles[kind]
                  return (
                    <label
                      key={kind}
                      className={cn(
                        'relative flex cursor-pointer flex-col gap-1 border px-3 py-2.5 transition-colors',
                        chosen
                          ? 'border-accent bg-accent-soft'
                          : 'border-dashed border-line-mid bg-subtle hover:border-ink',
                      )}
                      title={
                        chosen
                          ? `${chosen.name} (${formatBytes(chosen.size)})`
                          : `Pilih ${filename}`
                      }
                    >
                      <span className="font-mono text-[11.5px] font-bold text-ink">
                        {filename}
                      </span>
                      <span
                        className={cn(
                          'truncate text-[11.5px]',
                          chosen ? 'font-mono text-accent' : 'text-ink-muted',
                        )}
                      >
                        {chosen
                          ? `${chosen.name} (${formatBytes(chosen.size)})`
                          : 'Pilih berkas…'}
                      </span>
                      <input
                        type="file"
                        className="sr-only"
                        disabled={importing}
                        onChange={(e) => {
                          const f = e.target.files?.[0]
                          setImportFiles((prev) => ({
                            ...prev,
                            [kind]: f,
                          }))
                        }}
                      />
                    </label>
                  )
                })}
              </div>

              <label className="flex cursor-pointer items-center gap-2 text-[13px] text-ink-secondary">
                <input
                  type="checkbox"
                  className="m-[3px_3px_3px_4px] size-[15px] accent-ink"
                  checked={importOverwrite}
                  onChange={(e) => setImportOverwrite(e.target.checked)}
                  disabled={importing}
                />
                <span>Timpa jika User ID sudah ada</span>
              </label>

              {importError ? (
                <Alert
                  tone="danger"
                  role="alert"
                  icon={<ShieldAlertIcon size={17} className="shrink-0" />}
                >
                  {importError}
                </Alert>
              ) : null}

              {importSuccess ? (
                <Alert
                  tone="ok"
                  role="status"
                  icon={<CheckCircleIcon size={17} className="shrink-0" />}
                >
                  {importSuccess}
                </Alert>
              ) : null}

              <div className="flex flex-wrap items-center gap-2.5">
                <Button type="submit" disabled={importing}>
                  {importing ? (
                    <>
                      <Spinner />
                      <span>Memvalidasi &amp; mengimpor…</span>
                    </>
                  ) : (
                    <>
                      <UploadIcon size={15} />
                      <span>Impor Kunci</span>
                    </>
                  )}
                </Button>
              </div>
            </form>
          </CardBody>
        </Card>
      </div>

      {accounts.length > 0 ? (
        <Card>
          <CardHeader
            title="Daftar Akun di Keystore Lokal"
            description={keysDir}
            descriptionClassName="font-mono"
          />
          <Table>
            <thead>
              <tr>
                <Th>User ID</Th>
                <Th>Profil</Th>
                <Th>Status</Th>
                <Th>Lattigo</Th>
                <Th numeric>Aksi</Th>
              </tr>
            </thead>
            <TableBody>
              {accounts.map((acc) => {
                const isCurrent = acc.user_id === activeAccount?.user_id
                return (
                  <Row key={acc.user_id}>
                    <Td className="font-mono font-[650]">{acc.user_id}</Td>
                    <Td>
                      <ProfileBadge profile={acc.profile} />
                    </Td>
                    <Td>
                      <Badge tone={acc.activated ? 'ok' : 'warn'}>
                        {acc.activated ? 'Aktif' : 'Belum aktivasi'}
                      </Badge>
                    </Td>
                    <Td className="font-mono text-[12px]">
                      {acc.lattigo_version || '—'}
                    </Td>
                    <Td numeric>
                      {isCurrent ? (
                        <Badge tone="accent">Dipilih</Badge>
                      ) : (
                        <Button
                          size="sm"
                          onClick={() => {
                            setActiveUserId(acc.user_id)
                            setActivateResult(null)
                            setActivateError(null)
                          }}
                        >
                          Pilih Akun
                        </Button>
                      )}
                    </Td>
                  </Row>
                )
              })}
            </TableBody>
          </Table>
        </Card>
      ) : null}

      {secretModalOpen && activeAccount ? (
        <Modal
          titleId="secret-modal-title"
          icon={<ShieldAlertIcon size={18} />}
          title="Peringatan Keamanan — Ekspor secret.key"
          actions={
            <>
              <Button onClick={() => setSecretModalOpen(false)}>Batal</Button>
              <Button variant="danger" onClick={confirmSecretDownload}>
                <DownloadIcon size={14} />
                <span>Saya Mengerti, Unduh secret.key</span>
              </Button>
            </>
          }
        >
          <div>
            Anda akan mengunduh berkas{' '}
            <strong className="font-mono">secret.key</strong> milik akun{' '}
            <strong className="font-mono">{activeAccount.user_id}</strong>.
          </div>
          <div>
            Siapa pun yang memiliki kunci ini dapat mendekripsi seluruh saldo
            dan riwayat transaksi akun ini.{' '}
            <strong>
              Jangan pernah membagikan berkas ini atau mengirimkannya ke server.
            </strong>
          </div>
        </Modal>
      ) : null}
    </div>
  )
}
