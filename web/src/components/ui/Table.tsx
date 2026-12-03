import type {
  HTMLAttributes,
  ReactNode,
  TdHTMLAttributes,
  ThHTMLAttributes,
} from 'react'
import { cn } from '../../lib/cn'

export function Table({ children }: { children: ReactNode }) {
  return (
    <div className="w-full overflow-x-auto">
      <table className="w-full border-collapse text-[13px] text-ink">
        {children}
      </table>
    </div>
  )
}

export function TableBody({ children }: { children: ReactNode }) {
  return <tbody className="[&>tr:last-child>td]:border-b-0">{children}</tbody>
}

type RowProps = HTMLAttributes<HTMLTableRowElement> & {
  selected?: boolean
  clickable?: boolean
}

export function Row({ selected, clickable, className, ...props }: RowProps) {
  return (
    <tr
      className={cn(
        selected
          ? 'bg-accent-soft [&>td:first-child]:shadow-[inset_3px_0_0_var(--color-accent)]'
          : 'hover:bg-hover',
        clickable && 'cursor-pointer',
        className,
      )}
      {...props}
    />
  )
}

type HeadCellProps = ThHTMLAttributes<HTMLTableCellElement> & {
  numeric?: boolean
}

export function Th({ numeric, className, ...props }: HeadCellProps) {
  return (
    <th
      className={cn(
        'border-b border-ink bg-subtle px-3.5 py-2.5 font-mono text-[10.5px] font-semibold tracking-[0.07em] whitespace-nowrap text-ink-muted uppercase',
        numeric ? 'text-right tabular-nums' : 'text-left',
        className,
      )}
      {...props}
    />
  )
}

type CellProps = TdHTMLAttributes<HTMLTableCellElement> & { numeric?: boolean }

export function Td({ numeric, className, ...props }: CellProps) {
  return (
    <td
      className={cn(
        'border-b border-line px-3.5 py-3 align-middle',
        numeric && 'text-right tabular-nums',
        className,
      )}
      {...props}
    />
  )
}
