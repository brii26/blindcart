import type { ReactNode } from 'react'
import { cn } from '../../lib/cn'

const TONES = {
  neutral: 'border-line border-l-ink bg-subtle',
  info: 'border-accent-line border-l-accent bg-accent-soft text-ink',
  ok: 'border-ok-line border-l-ok bg-ok-soft text-ok-ink',
  warn: 'border-warn-line border-l-warn bg-warn-soft text-warn-ink',
  danger: 'border-danger-line border-l-danger bg-danger-soft text-danger-ink',
}

interface AlertProps {
  tone?: keyof typeof TONES
  icon?: ReactNode
  title?: ReactNode
  role?: 'alert' | 'status' | 'note'
  bodyClassName?: string
  children: ReactNode
}

export function Alert({
  tone = 'neutral',
  icon,
  title,
  role,
  bodyClassName,
  children,
}: AlertProps) {
  return (
    <div
      className={cn(
        'flex items-start gap-3 border border-l-4 px-4.5 py-3.5 text-[13.5px] leading-normal',
        TONES[tone],
      )}
      role={role}
    >
      {icon}
      <div className={cn('min-w-0 flex-1', bodyClassName)}>
        {title ? (
          <>
            <div className="mb-0.5 font-bold tracking-[-0.01em]">{title}</div>
            <div>{children}</div>
          </>
        ) : (
          children
        )}
      </div>
    </div>
  )
}
