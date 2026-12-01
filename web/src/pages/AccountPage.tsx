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
import { useApp } from '../context/appContextDef'
import { formatBytes, formatError, validateUserId } from '../lib/format'

const PROFILE_HINTS: Record<string, string> = {
  P1: 'P1 — LogN=13 (ringan, cepat)',
  P2: 'P2 — LogN=14 (keamanan 128-bit)',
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
    <div className="stack-md">
      <div className="page-header">
        <div>
          <h1 className="page-title">Akun &amp; Kunci CKKS</h1>
          <p className="page-subtitle">
            Buat akun, aktivasi ke server, serta ekspor dan impor berkas kunci
            lokal.
          </p>
        </div>
        {keysDir ? (
          <span
            className="badge badge-neutral mono"
            title={`Direktori keystore: ${keysDir}`}
          >
            {accounts.length} akun lokal
          </span>
        ) : null}
      </div>

      {/* Active account card (only shown when an account exists) */}
      {activeAccount ? (
        <section className="card">
          <div className="card-header">
            <div>
              <h2 className="card-title">Akun Aktif</h2>
            </div>
            <div className="row">
              <span className="profile-badge">{activeAccount.profile}</span>
              <span
                className={`badge ${
                  activeAccount.activated ? 'badge-ok' : 'badge-warn'
                }`}
              >
                {activeAccount.activated
                  ? 'Aktif di server'
                  : 'Belum diaktivasi'}
              </span>
            </div>
          </div>

          <div className="card-body stack-md">
            <div className="kv-grid">
              <div className="kv-item">
                <span className="kv-label">User ID</span>
                <span className="kv-value mono" style={{ fontWeight: 650 }}>
                  {activeAccount.user_id}
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Profil CKKS</span>
                <span className="kv-value">
                  {PROFILE_HINTS[activeAccount.profile] ??
                    activeAccount.profile}
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Format &amp; Lattigo</span>
                <span className="kv-value mono">
                  v{activeAccount.format_version} •{' '}
                  {activeAccount.lattigo_version || '—'}
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Server URL</span>
                <span className="kv-value mono">
                  {activeAccount.server_url || health?.server_url || '—'}
                </span>
              </div>
              <div className="kv-item" style={{ gridColumn: '1 / -1' }}>
                <span className="kv-label">Direktori Keystore</span>
                <span className="kv-value mono">{activeAccount.path}</span>
              </div>
            </div>

            {!activeAccount.activated ? (
              <div className="alert alert-info">
                <KeyIcon size={18} style={{ flexShrink: 0, marginTop: 2 }} />
                <div className="alert-body row-between">
                  <div>
                    <div className="alert-title">Aktivasi ke server toko</div>
                    <div>
                      Mengirim <code className="mono">params.bin</code>,{' '}
                      <code className="mono">public.key</code>,{' '}
                      <code className="mono">relin.key</code>, dan ciphertext
                      saldo awal <strong className="tabular">Rp0,00</strong>.
                    </div>
                  </div>
                  <button
                    type="button"
                    className="btn btn-primary"
                    onClick={() => void handleActivate()}
                    disabled={activating || !health?.server_reachable}
                  >
                    {activating ? (
                      <>
                        <span className="spinner" />
                        <span>Mengaktivasi…</span>
                      </>
                    ) : (
                      <span>Aktivasi ({activeAccount.user_id})</span>
                    )}
                  </button>
                </div>
              </div>
            ) : null}

            {activateError ? (
              <div className="alert alert-danger" role="alert">
                <ShieldAlertIcon size={18} style={{ flexShrink: 0 }} />
                <div className="alert-body">
                  <div className="alert-title">Aktivasi gagal</div>
                  <div>{activateError}</div>
                </div>
              </div>
            ) : null}

            {activateResult &&
            activateResult.user_id === activeAccount.user_id ? (
              <div className="stack-sm">
                <div className="alert alert-ok" role="status">
                  <CheckCircleIcon size={17} style={{ flexShrink: 0 }} />
                  <div className="alert-body">
                    Akun{' '}
                    <strong className="mono">{activateResult.user_id}</strong>{' '}
                    aktif ({activateResult.status}).
                  </div>
                </div>
                <CiphertextPreview
                  label="Ciphertext Saldo Awal"
                  wireBadge="POST /api/v1/accounts/activate • balance"
                  decrypted={activateResult.balance}
                  decryptedLabel="Saldo Awal Terdekripsi"
                />
                <RequestJsonPanel
                  data={activateResult.request_json}
                  title="Request JSON Aktivasi"
                />
              </div>
            ) : null}

            {/* Export keys */}
            <div
              style={{
                borderTop: '1px solid var(--border-subtle)',
                paddingTop: 16,
              }}
            >
              <div className="field-label" style={{ marginBottom: 10 }}>
                <span>Ekspor Berkas Kunci</span>
                <span className="field-hint">
                  Cadangan untuk pemulihan akun lintas sesi
                </span>
              </div>

              <div className="key-export-grid">
                {EXPORT_ITEMS.map(({ kind, filename, desc, sensitive }) => (
                  <div
                    key={kind}
                    className={`key-tile${sensitive ? ' secret' : ''}`}
                  >
                    <div>
                      <div className="key-tile-name">{filename}</div>
                      <div className="key-tile-desc">{desc}</div>
                    </div>
                    <button
                      type="button"
                      className={`btn btn-sm ${
                        sensitive ? 'btn-danger-outline' : ''
                      }`}
                      onClick={() => handleExportClick(kind, filename)}
                    >
                      <DownloadIcon size={13} />
                      <span>Unduh</span>
                    </button>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </section>
      ) : null}

      {/* Create + Import side by side */}
      <div className="grid-2">
        <section className="card">
          <div className="card-header">
            <div>
              <h2 className="card-title">Buat Akun Baru</h2>
            </div>
          </div>

          <div className="card-body">
            <form
              className="form-stack"
              onSubmit={(e) => void handleCreateAccount(e)}
              noValidate
            >
              <div className="field">
                <label className="field-label" htmlFor="create-user-id">
                  <span>User ID</span>
                  <span className="field-hint mono">a-z, 0-9, _ (3–32)</span>
                </label>
                <input
                  id="create-user-id"
                  type="text"
                  className={`input mono${userIdValidation ? ' invalid' : ''}`}
                  placeholder="mis. alice"
                  value={newUserId}
                  onChange={(e) => setNewUserId(e.target.value)}
                  disabled={creating}
                  autoComplete="off"
                />
                {userIdValidation ? (
                  <span className="field-error">{userIdValidation}</span>
                ) : null}
              </div>

              <div className="field">
                <label className="field-label" htmlFor="create-profile">
                  <span>Profil CKKS</span>
                </label>
                <select
                  id="create-profile"
                  className="select"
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
                <span className="field-hint">
                  Pembuatan kunci profil P2 memerlukan beberapa detik.
                </span>
              </div>

              {createError ? (
                <div className="alert alert-danger" role="alert">
                  <ShieldAlertIcon size={17} style={{ flexShrink: 0 }} />
                  <div className="alert-body">{createError}</div>
                </div>
              ) : null}

              {createSuccess ? (
                <div className="alert alert-ok" role="status">
                  <CheckCircleIcon size={17} style={{ flexShrink: 0 }} />
                  <div className="alert-body">{createSuccess}</div>
                </div>
              ) : null}

              <div className="row">
                <button
                  type="submit"
                  className="btn btn-primary"
                  disabled={creating || Boolean(userIdValidation)}
                >
                  {creating ? (
                    <>
                      <span className="spinner" />
                      <span>Membuat kunci {effectiveProfile}…</span>
                    </>
                  ) : (
                    <>
                      <KeyIcon size={15} />
                      <span>Generate Keys</span>
                    </>
                  )}
                </button>
              </div>
            </form>
          </div>
        </section>

        <section className="card">
          <div className="card-header">
            <div>
              <h2 className="card-title">Impor Kunci Lokal</h2>
            </div>
          </div>

          <div className="card-body">
            <form
              className="form-stack"
              onSubmit={(e) => void handleImportAccount(e)}
              noValidate
            >
              <div className="field">
                <label className="field-label" htmlFor="import-user-id">
                  <span>User ID Tujuan</span>
                </label>
                <input
                  id="import-user-id"
                  type="text"
                  className="input mono"
                  placeholder="mis. alice"
                  value={importUserId}
                  onChange={(e) => setImportUserId(e.target.value)}
                  disabled={importing}
                  autoComplete="off"
                />
              </div>

              <div className="file-grid" key={importInputKey}>
                {EXPORT_ITEMS.map(({ kind, filename }) => {
                  const chosen = importFiles[kind]
                  return (
                    <label
                      key={kind}
                      className={`file-slot${chosen ? ' selected' : ''}`}
                      title={
                        chosen
                          ? `${chosen.name} (${formatBytes(chosen.size)})`
                          : `Pilih ${filename}`
                      }
                    >
                      <span className="file-slot-label">{filename}</span>
                      <span className="file-slot-status">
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

              <label className="checkbox-row">
                <input
                  type="checkbox"
                  checked={importOverwrite}
                  onChange={(e) => setImportOverwrite(e.target.checked)}
                  disabled={importing}
                />
                <span>Timpa jika User ID sudah ada</span>
              </label>

              {importError ? (
                <div className="alert alert-danger" role="alert">
                  <ShieldAlertIcon size={17} style={{ flexShrink: 0 }} />
                  <div className="alert-body">{importError}</div>
                </div>
              ) : null}

              {importSuccess ? (
                <div className="alert alert-ok" role="status">
                  <CheckCircleIcon size={17} style={{ flexShrink: 0 }} />
                  <div className="alert-body">{importSuccess}</div>
                </div>
              ) : null}

              <div className="row">
                <button type="submit" className="btn" disabled={importing}>
                  {importing ? (
                    <>
                      <span className="spinner" />
                      <span>Memvalidasi &amp; mengimpor…</span>
                    </>
                  ) : (
                    <>
                      <UploadIcon size={15} />
                      <span>Impor Kunci</span>
                    </>
                  )}
                </button>
              </div>
            </form>
          </div>
        </section>
      </div>

      {/* Local accounts table when > 1 */}
      {accounts.length > 0 ? (
        <section className="card">
          <div className="card-header">
            <div>
              <h2 className="card-title">Daftar Akun di Keystore Lokal</h2>
              <p className="card-desc mono">{keysDir}</p>
            </div>
          </div>
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>User ID</th>
                  <th>Profil</th>
                  <th>Status</th>
                  <th>Lattigo</th>
                  <th className="num">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {accounts.map((acc) => {
                  const isCurrent = acc.user_id === activeAccount?.user_id
                  return (
                    <tr key={acc.user_id}>
                      <td className="mono" style={{ fontWeight: 650 }}>
                        {acc.user_id}
                      </td>
                      <td>
                        <span className="profile-badge">{acc.profile}</span>
                      </td>
                      <td>
                        <span
                          className={`badge ${
                            acc.activated ? 'badge-ok' : 'badge-warn'
                          }`}
                        >
                          {acc.activated ? 'Aktif' : 'Belum aktivasi'}
                        </span>
                      </td>
                      <td className="mono" style={{ fontSize: 12 }}>
                        {acc.lattigo_version || '—'}
                      </td>
                      <td className="num">
                        {isCurrent ? (
                          <span className="badge badge-accent">Dipilih</span>
                        ) : (
                          <button
                            type="button"
                            className="btn btn-sm"
                            onClick={() => {
                              setActiveUserId(acc.user_id)
                              setActivateResult(null)
                              setActivateError(null)
                            }}
                          >
                            Pilih Akun
                          </button>
                        )}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </section>
      ) : null}

      {/* Secret key export confirmation modal */}
      {secretModalOpen && activeAccount ? (
        <div
          className="modal-backdrop"
          role="dialog"
          aria-modal="true"
          aria-labelledby="secret-modal-title"
        >
          <div className="modal-card">
            <div className="modal-head" id="secret-modal-title">
              <ShieldAlertIcon size={18} />
              <span>Peringatan Keamanan — Ekspor secret.key</span>
            </div>
            <div className="modal-body stack-sm">
              <div>
                Anda akan mengunduh berkas{' '}
                <strong className="mono">secret.key</strong> milik akun{' '}
                <strong className="mono">{activeAccount.user_id}</strong>.
              </div>
              <div>
                Siapa pun yang memiliki kunci ini dapat mendekripsi seluruh
                saldo dan riwayat transaksi akun ini.{' '}
                <strong>
                  Jangan pernah membagikan berkas ini atau mengirimkannya ke
                  server.
                </strong>
              </div>
            </div>
            <div className="modal-actions">
              <button
                type="button"
                className="btn"
                onClick={() => setSecretModalOpen(false)}
              >
                Batal
              </button>
              <button
                type="button"
                className="btn btn-danger"
                onClick={confirmSecretDownload}
              >
                <DownloadIcon size={14} />
                <span>Saya Mengerti, Unduh secret.key</span>
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  )
}
