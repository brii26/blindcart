import { Link } from 'react-router-dom'
import { useApp } from '../context/appContextDef'
import { KeyIcon, ShieldAlertIcon } from './Icons'

interface AccountGateProps {
  requireActivated?: boolean
}

export function AccountGate({ requireActivated = true }: AccountGateProps) {
  const { activeAccount, loading } = useApp()

  if (loading) {
    return (
      <div className="alert" role="status">
        <span className="spinner" />
        <div className="alert-body">Memuat akun lokal…</div>
      </div>
    )
  }

  if (!activeAccount) {
    return (
      <div className="alert alert-warn" role="status">
        <KeyIcon size={17} style={{ flexShrink: 0, marginTop: 2 }} />
        <div className="alert-body row-between">
          <div>
            <div className="alert-title">Belum ada akun lokal</div>
            <div>Buat atau impor akun terlebih dahulu di halaman Akun.</div>
          </div>
          <Link to="/akun" className="btn btn-primary btn-sm">
            Buka Halaman Akun
          </Link>
        </div>
      </div>
    )
  }

  if (requireActivated && !activeAccount.activated) {
    return (
      <div className="alert alert-warn" role="status">
        <ShieldAlertIcon size={17} style={{ flexShrink: 0, marginTop: 2 }} />
        <div className="alert-body row-between">
          <div>
            <div className="alert-title">
              Akun <code className="mono">{activeAccount.user_id}</code> belum
              diaktivasi
            </div>
            <div>
              Aktivasi akun di halaman Akun sebelum bertransaksi dengan server.
            </div>
          </div>
          <Link to="/akun" className="btn btn-sm">
            Aktivasi Akun
          </Link>
        </div>
      </div>
    )
  }

  return null
}
