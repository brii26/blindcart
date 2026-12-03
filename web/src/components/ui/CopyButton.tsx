import { useState } from 'react'
import { cn } from '../../lib/cn'

interface CopyButtonProps {
  text: string
  label: string
  className?: string
}

export function CopyButton({ text, label, className }: CopyButtonProps) {
  const [copied, setCopied] = useState(false)

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(text)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1600)
    } catch {
      setCopied(false)
    }
  }

  return (
    <button
      type="button"
      className={cn(
        'border border-cipher-line bg-transparent px-2.5 py-1 font-mono text-[11px] tracking-[0.05em] text-cipher-ink uppercase hover:border-cipher-ink hover:bg-cipher-raised',
        className,
      )}
      onClick={() => void handleCopy()}
    >
      {copied ? 'Disalin' : label}
    </button>
  )
}
