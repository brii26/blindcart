export type ErrorCode =
  | 'INVALID_JSON'
  | 'INVALID_FIELD'
  | 'INVALID_BASE64'
  | 'INVALID_CIPHERTEXT'
  | 'INVALID_KEY'
  | 'UNSUPPORTED_PARAMS'
  | 'UNSUPPORTED_FORMAT_VERSION'
  | 'UNKNOWN_PRODUCT'
  | 'UNKNOWN_DISCOUNT'
  | 'ACCOUNT_NOT_FOUND'
  | 'ACCOUNT_EXISTS'
  | 'PAYLOAD_TOO_LARGE'
  | 'INTERNAL'

export interface ActivateRequest {
  format_version: 1
  user_id: string
  params: string
  public_key: string
  relin_key: string
  balance: string
}

export interface ActivateResponse {
  user_id: string
  status: 'ACTIVE'
  balance: string
}

export interface BalanceResponse {
  user_id: string
  balance: string
}

export interface TopupRequest {
  user_id: string
  amount: string
}

export interface TransactRequest {
  user_id: string
  product_code: string
  discount_code: string
  quantity: string
  metadata: string
}

export interface TransactResponse {
  transaction_id: string
  bill: string
  balance: string
}

export interface Transaction {
  transaction_id: string
  created_at: string
  metadata: string
  bill: string
}

export interface TransactionsResponse {
  user_id: string
  transactions: Transaction[]
}

export interface Product {
  id: number
  code: string
  name: string
  price: number
}

export interface Discount {
  id: number
  code: string
  name: string
  percent: number
  fixed: number
}

export interface CatalogResponse {
  products: Product[]
  discounts: Discount[]
}

export interface HealthResponse {
  status: 'ok'
}

export interface ErrorBody {
  code: ErrorCode
  message: string
}

export interface ErrorResponse {
  error: ErrorBody
}
