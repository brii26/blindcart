import { useMemo, useState } from 'react'
import { ChevronIcon, LockIcon } from './Icons'
import { Badge } from './ui/Badge'
import { CopyButton } from './ui/CopyButton'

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

  const formatted = useMemo(() => {
    try {
      return JSON.stringify(data, null, 2)
    } catch {
      return String(data)
    }
  }, [data])

  return (
    <div className="border border-line bg-white">
      <button
        type="button"
        className="flex w-full items-center justify-between gap-3 bg-subtle px-4 py-2.75 text-left font-mono text-[12px] font-semibold tracking-[0.03em] text-ink hover:bg-subtle-strong"
        onClick={() => setOpen((prev) => !prev)}
        aria-expanded={open}
      >
        <span className="flex items-center gap-2.5">
          <LockIcon size={14} className="text-accent" />
          <span>{title}</span>
          <Badge tone="neutral">Base64 dipotong</Badge>
        </span>
        <ChevronIcon open={open} size={16} />
      </button>

      {open ? (
        <div className="border-t border-cipher-line bg-cipher p-4">
          <div className="mb-2.5 flex flex-wrap items-center justify-between gap-3 border-b border-cipher-line pb-2">
            <span className="font-mono text-[11px] text-cipher-muted">
              JSON dikirim ke server (tanpa plaintext sensitif atau secret.key)
            </span>
            <CopyButton text={formatted} label="Salin JSON" />
          </div>
          <pre className="overflow-x-auto font-mono text-[12px] leading-[1.55] break-all whitespace-pre-wrap text-cipher-ink">
            {formatted}
          </pre>
        </div>
      ) : null}
    </div>
  )
}
