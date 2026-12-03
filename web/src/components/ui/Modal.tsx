import type { ReactNode } from 'react'

interface ModalProps {
  titleId: string
  icon: ReactNode
  title: ReactNode
  actions: ReactNode
  children: ReactNode
}

export function Modal({ titleId, icon, title, actions, children }: ModalProps) {
  return (
    <div
      className="fixed inset-0 z-60 grid place-items-center bg-[rgb(12_13_16/0.58)] p-5"
      role="dialog"
      aria-modal="true"
      aria-labelledby={titleId}
    >
      <div className="w-full max-w-115 border-2 border-ink bg-white">
        <div
          className="flex items-center gap-2.25 border-b border-danger bg-danger-soft px-5 py-3.5 font-mono text-[12.5px] font-bold tracking-[0.05em] text-danger uppercase"
          id={titleId}
        >
          {icon}
          <span>{title}</span>
        </div>
        <div className="flex flex-col gap-2.5 px-5 py-4.5 text-[13.5px] leading-[1.55] text-ink-secondary">
          {children}
        </div>
        <div className="flex justify-end gap-2.5 border-t border-line bg-subtle px-5 py-3.5">
          {actions}
        </div>
      </div>
    </div>
  )
}
