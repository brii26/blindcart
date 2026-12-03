import { LocalAPIError } from '../api/local'

const USER_ID_RE = /^[a-z0-9_]{3,32}$/

export function validateUserId(value: string): string | null {
  const trimmed = value.trim()
  if (!trimmed) {
    return 'User ID wajib diisi.'
  }
  if (!USER_ID_RE.test(trimmed)) {
    return 'Gunakan 3–32 karakter huruf kecil (a-z), angka (0-9), atau garis bawah (_).'
  }
  return null
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  const kb = bytes / 1024
  if (kb < 1024) return `${kb.toFixed(1).replace('.', ',')} KB`
  const mb = kb / 1024
  return `${mb.toFixed(2).replace('.', ',')} MB`
}

export function formatIDR(value: number): string {
  if (!Number.isFinite(value)) return 'RpNaN'
  const cents = Math.round(Math.abs(value) * 100)
  if (cents === 0) return 'Rp0,00'
  const whole = Math.floor(cents / 100)
  const frac = cents % 100
  const grouped = whole.toString().replace(/\B(?=(\d{3})+(?!\d))/g, '.')
  const sign = value < 0 ? '-Rp' : 'Rp'
  return `${sign}${grouped},${frac.toString().padStart(2, '0')}`
}

export function formatTimestamp(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return new Intl.DateTimeFormat('id-ID', {
    dateStyle: 'medium',
    timeStyle: 'medium',
  }).format(date)
}

export function formatError(err: unknown): string {
  if (err instanceof LocalAPIError) {
    return `[${err.code}] ${err.message}`
  }
  if (err instanceof TypeError) {
    return 'Tidak dapat menghubungi daemon client lokal. Pastikan proses client sedang berjalan.'
  }
  if (err instanceof Error) {
    return err.message
  }
  return 'Terjadi kesalahan yang tidak terduga.'
}

export function formatScientificError(absErr: number): string {
  if (!Number.isFinite(absErr)) return '—'
  if (absErr === 0) return '0'
  if (absErr < 1e-3) return absErr.toExponential(2)
  return absErr.toFixed(6)
}
