import type { DecryptedValue } from '../api/local'
import { ShieldAlertIcon } from './Icons'
import { Alert } from './ui/Alert'

export function NegativeBalanceBanner({
  balance,
}: {
  balance: DecryptedValue
}) {
  if (!balance.negative) return null

  return (
    <Alert
      tone="danger"
      role="alert"
      icon={<ShieldAlertIcon size={20} className="mt-px shrink-0" />}
      title={<>Saldo negatif ({balance.display})</>}
    >
      Nilai mentah: <code className="font-mono">{balance.decrypted_raw}</code>.
      Server CKKS tidak membandingkan saldo terenkripsi sehingga transaksi
      melebihi saldo tetap diproses. Lakukan top-up untuk memulihkan saldo.
    </Alert>
  )
}
