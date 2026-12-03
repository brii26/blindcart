import type { ReactNode } from 'react'
import { cn } from '../../lib/cn'

interface EmptyStateProps {
  title?: ReactNode
  icon?: ReactNode
  compact?: boolean
  children: ReactNode
}

export function EmptyState({
  title,
  icon,
  compact,
  children,
}: EmptyStateProps) {
  return (
    <div
      className={cn(
        'flex flex-col items-center gap-2 text-center text-ink-muted',
        compact ? 'px-3 py-5' : 'px-6 py-9',
      )}
    >
      {icon}
      {title ? (
        <div className="text-[15px] font-bold text-ink">{title}</div>
      ) : null}
      {children}
    </div>
  )
}
