import { useState } from 'react'
import type {
  CiphertextPreview as CiphertextPreviewData,
  DecryptedValue,
} from '../api/local'
import { formatBytes } from '../lib/format'
import { LockIcon, UnlockIcon } from './Icons'

interface CiphertextPreviewProps {
  label?: string
  ciphertext?: CiphertextPreviewData
  rawPreview?: string
  decrypted?: DecryptedValue
  decryptedLabel?: string
  wireBadge?: string
}

export function CiphertextPreview({
  label = 'Ciphertext CKKS',
  ciphertext,
  rawPreview,
  decrypted,
  decryptedLabel = 'Hasil Dekripsi Lokal',
  wireBadge,
}: CiphertextPreviewProps) {
  const [copied, setCopied] = useState(false)

  const ct = decrypted?.ciphertext ?? ciphertext
  const previewText = ct?.preview ?? rawPreview ?? ''

  async function handleCopy() {
    if (!previewText) return
    try {
      await navigator.clipboard.writeText(previewText)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1600)
    } catch {
      // Clipboard unavailable in restricted contexts.
    }
  }

  return (
    <div className="ct-panel">
      <div className={`ct-split${decrypted ? '' : ' single'}`}>
        <div className="ct-wire">
          <div className="ct-wire-head">
            <div className="stack-sm" style={{ gap: 4, minWidth: 0 }}>
              <span className="ct-kicker">
                <LockIcon size={13} style={{ flexShrink: 0 }} />
                <span>{label}</span>
              </span>
              {wireBadge ? (
                <span
                  className="mono"
                  style={{
                    fontSize: 11,
                    color: 'var(--cipher-muted)',
                    wordBreak: 'break-all',
                  }}
                >
                  {wireBadge}
                </span>
              ) : null}
            </div>
            {previewText ? (
              <button
                type="button"
                className="ct-copy-btn"
                style={{ flexShrink: 0 }}
                onClick={handleCopy}
              >
                {copied ? 'Disalin' : 'Salin'}
              </button>
            ) : null}
          </div>

          <div className="ct-b64">{previewText || '—'}</div>

          {ct ? (
            <div className="ct-stats tabular">
              <span className="ct-stat">
                <span>Base64</span>
                <strong>{ct.b64_length.toLocaleString('id-ID')} kar</strong>
              </span>
              <span
                className="ct-stat"
                title={`${ct.binary_bytes.toLocaleString('id-ID')} byte`}
              >
                <span>Biner</span>
                <strong>{formatBytes(ct.binary_bytes)}</strong>
              </span>
              <span className="ct-stat">
                <span>Level</span>
                <strong>{ct.level}</strong>
              </span>
              <span className="ct-stat">
                <span>log₂(Δ)</span>
                <strong>{ct.log_scale.toFixed(1)}</strong>
              </span>
            </div>
          ) : null}
        </div>

        {decrypted ? (
          <div className={`ct-plain${decrypted.negative ? ' negative' : ''}`}>
            <div className="ct-plain-kicker">
              <span className="row" style={{ gap: 6 }}>
                <UnlockIcon size={13} />
                <span>{decryptedLabel}</span>
              </span>
              {decrypted.negative ? (
                <span className="badge badge-danger">Saldo negatif</span>
              ) : null}
            </div>

            <div className="ct-plain-value">{decrypted.display}</div>

            <div className="ct-plain-raw">
              <span>Nilai mentah</span>
              <code>{decrypted.decrypted_raw}</code>
            </div>
          </div>
        ) : null}
      </div>
    </div>
  )
}
