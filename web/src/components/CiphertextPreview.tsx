import type {
  CiphertextPreview as CiphertextPreviewData,
  DecryptedValue,
} from '../api/local'
import { cn } from '../lib/cn'
import { formatBytes } from '../lib/format'
import { LockIcon, UnlockIcon } from './Icons'
import { Badge } from './ui/Badge'
import { CopyButton } from './ui/CopyButton'

const STAT =
  'mr-3 inline-flex items-baseline gap-1.25 border-r border-cipher-line pr-3 font-mono text-[11px] whitespace-nowrap text-cipher-muted last:mr-0 last:border-r-0 last:pr-0'
const STAT_VALUE = 'font-semibold text-cipher-ink'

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
  const ct = decrypted?.ciphertext ?? ciphertext
  const previewText = ct?.preview ?? rawPreview ?? ''

  return (
    <div className="border border-ink bg-white">
      <div
        className={cn(
          'grid grid-cols-1',
          decrypted && 'desk:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]',
        )}
      >
        <div className="flex min-w-0 flex-col gap-3.5 bg-cipher px-5 py-4.5 text-cipher-ink">
          <div className="flex items-start justify-between gap-3">
            <div className="flex min-w-0 flex-col gap-1">
              <span className="inline-flex items-center gap-1.75 font-mono text-[11px] font-semibold tracking-[0.08em] text-cipher-accent uppercase">
                <LockIcon size={13} className="shrink-0" />
                <span>{label}</span>
              </span>
              {wireBadge ? (
                <span className="font-mono text-[11px] break-all text-cipher-muted">
                  {wireBadge}
                </span>
              ) : null}
            </div>
            {previewText ? (
              <CopyButton
                className="shrink-0"
                text={previewText}
                label="Salin"
              />
            ) : null}
          </div>

          <div className="border-l-2 border-cipher-accent bg-cipher-raised px-3 py-2.5 font-mono text-[11.5px] leading-normal break-all text-cipher-code">
            {previewText || '—'}
          </div>

          {ct ? (
            <div className="flex flex-wrap gap-y-1.5 border-t border-cipher-line pt-2.5 tabular-nums">
              <span className={STAT}>
                <span>Base64</span>
                <strong className={STAT_VALUE}>
                  {ct.b64_length.toLocaleString('id-ID')} kar
                </strong>
              </span>
              <span
                className={STAT}
                title={`${ct.binary_bytes.toLocaleString('id-ID')} byte`}
              >
                <span>Biner</span>
                <strong className={STAT_VALUE}>
                  {formatBytes(ct.binary_bytes)}
                </strong>
              </span>
              <span className={STAT}>
                <span>Level</span>
                <strong className={STAT_VALUE}>{ct.level}</strong>
              </span>
              <span className={STAT}>
                <span>log₂(Δ)</span>
                <strong className={STAT_VALUE}>
                  {ct.log_scale.toFixed(1)}
                </strong>
              </span>
            </div>
          ) : null}
        </div>

        {decrypted ? (
          <div
            className={cn(
              'flex flex-col justify-between gap-3.5 border-t border-ink px-5.5 py-4.5 desk:border-t-0 desk:border-l',
              decrypted.negative ? 'bg-danger-soft' : 'bg-white',
            )}
          >
            <div
              className={cn(
                'flex items-center justify-between gap-2 font-mono text-[11px] font-semibold tracking-[0.08em] uppercase',
                decrypted.negative ? 'text-danger-ink' : 'text-ink-muted',
              )}
            >
              <span className="flex flex-wrap items-center gap-1.5">
                <UnlockIcon size={13} />
                <span>{decryptedLabel}</span>
              </span>
              {decrypted.negative ? (
                <Badge tone="danger">Saldo negatif</Badge>
              ) : null}
            </div>

            <div
              className={cn(
                'text-[34px] leading-[1.05] font-bold tracking-[-0.035em] tabular-nums',
                decrypted.negative ? 'text-danger' : 'text-ink',
              )}
            >
              {decrypted.display}
            </div>

            <div className="flex flex-wrap items-baseline justify-between gap-2 border-t border-line pt-2.5 font-mono text-[11.5px] text-ink-muted">
              <span>Nilai mentah</span>
              <code className="font-[monospace] font-medium text-ink">
                {decrypted.decrypted_raw}
              </code>
            </div>
          </div>
        ) : null}
      </div>
    </div>
  )
}
