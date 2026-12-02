import { LocalAPIError } from '../api/local'

const USER_ID_RE = /^[a-z0-9_]{3,32}$/
const AMOUNT_RE = /^[0-9]+(\.[0-9]{1,2})?$/

export const MAX_ABS_VALUE = 8_000_000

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

export function validateTopupAmount(
  raw: string,
): { value: number; error: null } | { value: null; error: string } {
  const trimmed = raw.trim()
  if (!trimmed) {
    return { value: null, error: 'Nominal top-up wajib diisi.' }
  }
  if (trimmed.startsWith('-')) {
    return { value: null, error: 'Nominal top-up harus lebih besar dari 0.' }
  }
  if (!/^[0-9]+(\.[0-9]+)?$/.test(trimmed)) {
    return {
      value: null,
      error:
        'Masukkan angka valid menggunakan titik untuk desimal (contoh: 25000.75).',
    }
  }
  if (!AMOUNT_RE.test(trimmed)) {
    return {
      value: null,
      error: 'Nominal top-up maksimal memiliki 2 angka di belakang koma.',
    }
  }
  const num = Number(trimmed)
  if (!Number.isFinite(num) || num <= 0) {
    return { value: null, error: 'Nominal top-up harus lebih besar dari 0.' }
  }
  if (num > MAX_ABS_VALUE) {
    return {
      value: null,
      error: `Nominal top-up melebihi batas maksimum profil (${formatIDR(MAX_ABS_VALUE)}).`,
    }
  }
  return { value: num, error: null }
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
