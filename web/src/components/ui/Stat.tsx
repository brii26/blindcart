import type { ReactNode } from 'react'
import { cn } from '../../lib/cn'

const GRID = 'grid border-t border-l border-line'
const CELL = 'flex flex-col border-r border-b border-line'

interface GridProps {
  children: ReactNode
}

interface ItemProps {
  label: ReactNode
  valueClassName?: string
  children: ReactNode
}

export function DetailGrid({ children }: GridProps) {
  return <div className={cn(GRID, 'grid-cols-2')}>{children}</div>
}

export function DetailItem({
  label,
  valueClassName,
  className,
  children,
}: ItemProps & { className?: string }) {
  return (
    <div className={cn(CELL, 'min-w-0 gap-0.75 px-3.5 py-3', className)}>
      <span className="font-mono text-[10.5px] font-semibold tracking-[0.08em] text-ink-muted uppercase">
        {label}
      </span>
      <span
        className={cn(
          'text-[13.5px] [word-break:break-word] text-ink',
          valueClassName,
        )}
      >
        {children}
      </span>
    </div>
  )
}

export function MetricStrip({ children }: GridProps) {
  return (
    <div className={cn(GRID, 'grid-cols-1 border-t-ink desk:grid-cols-3')}>
      {children}
    </div>
  )
}

export function Metric({ label, valueClassName, children }: ItemProps) {
  return (
    <div className={cn(CELL, 'gap-1 bg-white px-4 py-3.5')}>
      <span className="font-mono text-[10.5px] font-semibold tracking-[0.06em] text-ink-muted uppercase">
        {label}
      </span>
      <span
        className={cn(
          'text-[17px] font-bold tracking-[-0.02em] text-ink tabular-nums',
          valueClassName,
        )}
      >
        {children}
      </span>
    </div>
  )
}

export function SlotGrid({
  columns,
  children,
}: GridProps & { columns: 3 | 4 }) {
  return (
    <div
      className={cn(
        GRID,
        'grid-cols-1',
        columns === 3 ? 'desk:grid-cols-3' : 'desk:grid-cols-4',
      )}
    >
      {children}
    </div>
  )
}

export function Slot({
  label,
  raw,
  valueClassName,
  children,
}: ItemProps & { raw?: ReactNode }) {
  return (
    <div className={cn(CELL, 'gap-0.75 bg-white px-3 py-2.5')}>
      <span className="font-mono text-[10.5px] tracking-[0.05em] text-ink-muted uppercase">
        {label}
      </span>
      <span className={cn('text-[13px] font-[650] text-ink', valueClassName)}>
        {children}
      </span>
      {raw ? (
        <span className="font-mono text-[11px] text-ink-secondary">{raw}</span>
      ) : null}
    </div>
  )
}
