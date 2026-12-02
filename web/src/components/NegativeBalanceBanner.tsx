import type { DecryptedValue } from '../api/local'
import { ShieldAlertIcon } from './Icons'

export function NegativeBalanceBanner({
  balance,
}: {
  balance: DecryptedValue
}) {
  if (!balance.negative) return null

  return (
    <div className="alert alert-danger" role="alert">
      <ShieldAlertIcon size={20} style={{ flexShrink: 0, marginTop: 1 }} />
      <div className="alert-body">
        <div className="alert-title">Saldo negatif ({balance.display})</div>
        <div>
          Nilai mentah: <code className="mono">{balance.decrypted_raw}</code>.
          Server CKKS tidak membandingkan saldo terenkripsi sehingga transaksi
          melebihi saldo tetap diproses. Lakukan top-up untuk memulihkan saldo.
        </div>
      </div>
    </div>
  )
}
