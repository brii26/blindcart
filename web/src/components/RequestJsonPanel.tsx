import { useMemo, useState } from 'react'
import { ChevronIcon, LockIcon } from './Icons'

interface RequestJsonPanelProps {
  data: unknown
  title?: string
  defaultOpen?: boolean
}

export function RequestJsonPanel({
  data,
  title = 'Lihat Request JSON ke Server',
  defaultOpen = false,
}: RequestJsonPanelProps) {
  const [open, setOpen] = useState(defaultOpen)
  const [copied, setCopied] = useState(false)

  const formatted = useMemo(() => {
    try {
      return JSON.stringify(data, null, 2)
    } catch {
      return String(data)
    }
  }, [data])

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(formatted)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1600)
    } catch {
      // Ignore clipboard failures in non-secure contexts.
    }
  }

  return (
    <div className="json-panel">
      <button
        type="button"
        className="json-toggle"
        onClick={() => setOpen((prev) => !prev)}
        aria-expanded={open}
      >
        <span className="json-toggle-meta">
          <LockIcon size={14} style={{ color: 'var(--accent)' }} />
          <span>{title}</span>
          <span className="badge badge-neutral">Base64 dipotong</span>
        </span>
        <ChevronIcon open={open} size={16} />
      </button>

      {open ? (
        <div className="json-body">
          <div
            className="row-between"
            style={{
              marginBottom: 10,
              paddingBottom: 8,
              borderBottom: '1px solid var(--cipher-border)',
            }}
          >
            <span
              className="mono"
              style={{ fontSize: 11, color: 'var(--cipher-muted)' }}
            >
              JSON dikirim ke server (tanpa plaintext sensitif atau secret.key)
            </span>
            <button type="button" className="ct-copy-btn" onClick={handleCopy}>
              {copied ? 'Disalin' : 'Salin JSON'}
            </button>
          </div>
          <pre>{formatted}</pre>
        </div>
      ) : null}
    </div>
  )
}
