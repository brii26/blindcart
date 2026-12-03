import { cn } from '../../lib/cn'

const BUTTON_VARIANTS = {
  default: 'border-ink bg-white text-ink not-disabled:hover:bg-subtle',
  primary:
    'border-ink bg-ink text-white not-disabled:hover:border-accent not-disabled:hover:bg-accent',
  danger:
    'border-danger bg-danger text-white not-disabled:hover:border-danger-strong not-disabled:hover:bg-danger-strong',
  dangerOutline:
    'border-danger bg-white text-danger-ink not-disabled:hover:bg-danger not-disabled:hover:text-white',
  ghost:
    'border-transparent bg-transparent text-ink-secondary not-disabled:hover:bg-subtle not-disabled:hover:text-ink',
}

const BUTTON_SIZES = {
  md: 'px-4 py-2.25 text-[12.5px]',
  sm: 'px-2.75 py-1.5 text-[12px]',
}

export interface ButtonStyle {
  variant?: keyof typeof BUTTON_VARIANTS
  size?: keyof typeof BUTTON_SIZES
}

export function buttonClass({
  variant = 'default',
  size = 'md',
}: ButtonStyle = {}) {
  return cn(
    'inline-flex items-center justify-center gap-2 border font-semibold tracking-[0.02em] whitespace-nowrap transition-colors disabled:cursor-not-allowed disabled:opacity-42',
    BUTTON_VARIANTS[variant],
    BUTTON_SIZES[size],
  )
}

export function controlClass(invalid?: boolean) {
  return cn(
    'w-full border bg-white px-3 py-2.25 text-[13.5px] text-ink transition-colors outline-none focus:shadow-[inset_0_0_0_1px_var(--color-accent)]',
    invalid ? 'border-danger' : 'border-line-mid focus:border-accent',
  )
}

export const fieldClass = 'flex flex-col gap-1.5'

export const fieldLabelClass =
  'flex items-center justify-between gap-2 font-mono text-[11px] font-semibold tracking-[0.06em] text-ink uppercase'

export const hintClass =
  'font-sans text-[12px] font-normal tracking-normal text-ink-muted normal-case'

export const fieldErrorClass = 'text-[12px] font-medium text-danger-ink'
