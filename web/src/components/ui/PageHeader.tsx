import type { ReactNode } from 'react'

interface PageHeaderProps {
  title: ReactNode
  description: ReactNode
  children?: ReactNode
}

export function PageHeader({ title, description, children }: PageHeaderProps) {
  return (
    <div className="flex items-end justify-between gap-6 border-b-2 border-ink pb-5 [&>:not(:first-child)]:shrink-0">
      <div className="min-w-0 flex-1">
        <h1 className="text-[28px] leading-[1.1] font-bold tracking-[-0.03em] text-ink">
          {title}
        </h1>
        <p className="mt-2 max-w-[68ch] text-[13.5px] text-ink-secondary">
          {description}
        </p>
      </div>
      {children}
    </div>
  )
}
