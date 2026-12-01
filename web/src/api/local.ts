import type { CatalogResponse, ErrorCode, ErrorResponse } from './types'

export type KeyKind = 'params' | 'secret' | 'public' | 'relin'

export interface HealthLocalResponse {
  status: string
  server_url: string
  server_reachable: boolean
  profiles: string[]
  default_profile: string
}

export interface AccountItem {
  user_id: string
  profile: string
  server_url: string
  activated: boolean
  format_version: number
  lattigo_version: string
  path: string
}

export interface AccountsResponse {
  keys_dir: string
  accounts: AccountItem[]
}

export interface CreateAccountRequest {
  user_id: string
  profile: string
}

export interface ImportLocalResponse {
  account: AccountItem
}

export interface CiphertextPreview {
  preview: string
  b64_length: number
  binary_bytes: number
  level: number
  log_scale: number
}

export interface DecryptedValue {
  ciphertext: CiphertextPreview
  decrypted_raw: string
  display: string
  negative: boolean
}

export interface ActivateLocalResponse {
  user_id: string
  status: string
  balance: DecryptedValue
  request_json: unknown
}

export interface BalanceLocalResponse {
  user_id: string
  balance: DecryptedValue
}

export interface TopupLocalResponse {
  user_id: string
  balance: DecryptedValue
  request_json: unknown
}

export interface TransactLocalRequest {
  product_code: string
  discount_code: string
  quantity: number
}

export interface TransactLocalResponse {
  transaction_id: string
  product_code: string
  discount_code: string
  quantity: number
  bill: DecryptedValue
  balance: DecryptedValue
  reference_bill: number
  reference_display: string
  abs_error: number
  request_json: unknown
}

export interface TransactionItem {
  transaction_id: string
  created_at: string
  product_id: number
  product_id_raw: string
  product_id_valid: boolean
  product_code: string
  product_name: string
  quantity: number
  quantity_raw: string
  quantity_valid: boolean
  discount_id: number
  discount_id_raw: string
  discount_id_valid: boolean
  discount_code: string
  discount_name: string
  metadata_raw: string[]
  metadata_preview: CiphertextPreview
  bill: DecryptedValue
}

export interface TransactionsLocalResponse {
  user_id: string
  transactions: TransactionItem[]
}

export interface BatchBillLocalItem {
  product_code: string
  discount_code: string
  quantity: number
}

export interface BatchBillSlotResult {
  slot: number
  product_code: string
  product_name: string
  discount_code: string
  discount_name: string
  quantity: number
  bill_raw: string
  bill_display: string
  reference_bill: number
  reference_display: string
  abs_error: number
}

export interface BatchPaddingSlot {
  slot: number
  decrypted_raw: string
}

export interface BatchBillsLocalResponse {
  user_id: string
  n: number
  quantities_ciphertext: CiphertextPreview
  bills_ciphertext: CiphertextPreview
  slots: BatchBillSlotResult[]
  padding_slots: BatchPaddingSlot[]
  request_json: unknown
}

export class LocalAPIError extends Error {
  status: number
  code: ErrorCode | string

  constructor(status: number, code: ErrorCode | string, message: string) {
    super(message)
    this.name = 'LocalAPIError'
    this.status = status
    this.code = code
  }
}

async function requestJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init)
  const text = await res.text()
  let parsed: unknown = null
  if (text) {
    try {
      parsed = JSON.parse(text)
    } catch {
      parsed = null
    }
  }
  if (!res.ok) {
    const errBody = parsed as Partial<ErrorResponse> | null
    if (errBody?.error?.code && errBody.error.message) {
      throw new LocalAPIError(
        res.status,
        errBody.error.code,
        errBody.error.message,
      )
    }
    throw new LocalAPIError(
      res.status,
      'INTERNAL',
      text || `HTTP ${res.status}`,
    )
  }
  return parsed as T
}

function jsonPost(body: unknown): RequestInit {
  return {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  }
}

export const localApi = {
  health: () => requestJSON<HealthLocalResponse>('/local/health'),

  listAccounts: () => requestJSON<AccountsResponse>('/local/accounts'),

  createAccount: (req: CreateAccountRequest) =>
    requestJSON<AccountItem>('/local/accounts', jsonPost(req)),

  activateAccount: (userId: string) =>
    requestJSON<ActivateLocalResponse>(
      `/local/accounts/${encodeURIComponent(userId)}/activate`,
      {
        method: 'POST',
      },
    ),

  exportKeyUrl: (userId: string, kind: KeyKind) =>
    `/local/accounts/${encodeURIComponent(userId)}/export/${encodeURIComponent(kind)}`,

  importAccount: (formData: FormData) =>
    requestJSON<ImportLocalResponse>('/local/accounts/import', {
      method: 'POST',
      body: formData,
    }),

  getBalance: (userId: string) =>
    requestJSON<BalanceLocalResponse>(
      `/local/accounts/${encodeURIComponent(userId)}/balance`,
    ),

  topup: (userId: string, amount: number) =>
    requestJSON<TopupLocalResponse>(
      `/local/accounts/${encodeURIComponent(userId)}/topup`,
      jsonPost({ amount }),
    ),

  getCatalog: () => requestJSON<CatalogResponse>('/local/catalog'),

  transact: (userId: string, req: TransactLocalRequest) =>
    requestJSON<TransactLocalResponse>(
      `/local/accounts/${encodeURIComponent(userId)}/transact`,
      jsonPost(req),
    ),

  getTransactions: (userId: string) =>
    requestJSON<TransactionsLocalResponse>(
      `/local/accounts/${encodeURIComponent(userId)}/transactions`,
    ),

  batchBills: (userId: string, items: BatchBillLocalItem[]) =>
    requestJSON<BatchBillsLocalResponse>(
      `/local/accounts/${encodeURIComponent(userId)}/bills/batch`,
      jsonPost({ items }),
    ),
}
