import type { ReactNode } from 'react'
import { cn } from '../../lib/cn'

const TONES = {
  neutral: 'border-line bg-subtle text-ink-secondary',
  accent: 'border-accent bg-accent-soft text-accent',
  ok: 'border-ok bg-ok-soft text-ok-ink',
  warn: 'border-warn bg-warn-soft text-warn-ink',
  danger: 'border-danger bg-danger-soft text-danger-ink',
}

interface BadgeProps {
  tone: keyof typeof TONES
  title?: string
  children: ReactNode
}

export function Badge({ tone, title, children }: BadgeProps) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.25 border px-2 py-0.5 font-mono text-[11px] font-semibold tracking-[0.04em] whitespace-nowrap uppercase',
        TONES[tone],
      )}
      title={title}
    >
      {children}
    </span>
  )
}

interface ProfileBadgeProps {
  profile: string
  title?: string
  className?: string
}

export function ProfileBadge({ profile, title, className }: ProfileBadgeProps) {
  return (
    <span
      className={cn(
        'inline-flex items-center justify-center bg-ink px-1.75 py-0.5 font-mono text-[11px] font-bold tracking-[0.06em] text-white',
        className,
      )}
      title={title}
    >
      {profile}
    </span>
  )
}
