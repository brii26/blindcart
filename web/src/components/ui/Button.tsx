import type { ButtonHTMLAttributes } from 'react'
import { cn } from '../../lib/cn'
import { buttonClass, type ButtonStyle } from './styles'

type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & ButtonStyle

export function Button({
  variant,
  size,
  className,
  type = 'button',
  ...props
}: ButtonProps) {
  return (
    <button
      type={type}
      className={cn(buttonClass({ variant, size }), className)}
      {...props}
    />
  )
}
