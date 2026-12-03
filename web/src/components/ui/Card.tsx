import type { ReactNode } from 'react'
import { cn } from '../../lib/cn'

export function Card({ children }: { children: ReactNode }) {
  return (
    <section className="border border-line border-t-ink bg-white">
      {children}
    </section>
  )
}

interface CardHeaderProps {
  title: ReactNode
  description?: ReactNode
  descriptionClassName?: string
  children?: ReactNode
}

export function CardHeader({
  title,
  description,
  descriptionClassName,
  children,
}: CardHeaderProps) {
  return (
    <div className="flex items-start justify-between gap-4 border-b border-line bg-subtle px-5 py-3.5 [&>:not(:first-child)]:shrink-0">
      <div className="min-w-0 flex-1">
        <h2 className="text-[13px] font-bold tracking-[0.06em] text-ink uppercase">
          {title}
        </h2>
        {description ? (
          <p
            className={cn(
              'mt-0.75 text-[12.5px] text-ink-muted',
              descriptionClassName,
            )}
          >
            {description}
          </p>
        ) : null}
      </div>
      {children}
    </div>
  )
}

interface CardBodyProps {
  className?: string
  children: ReactNode
}

export function CardBody({ className, children }: CardBodyProps) {
  return <div className={cn('p-5', className)}>{children}</div>
}
