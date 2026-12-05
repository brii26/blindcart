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

export interface ErrorBody {
  code: ErrorCode
  message: string
}

export interface ErrorResponse {
  error: ErrorBody
}
