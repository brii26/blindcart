import { Link } from 'react-router-dom'
import { useApp } from '../context/appContextDef'
import { KeyIcon, ShieldAlertIcon } from './Icons'
import { Alert } from './ui/Alert'
import { Spinner } from './ui/Spinner'
import { buttonClass } from './ui/styles'

const ACTION_BODY = 'flex flex-wrap items-center justify-between gap-3'

interface AccountGateProps {
  requireActivated?: boolean
}

export function AccountGate({ requireActivated = true }: AccountGateProps) {
  const { activeAccount, loading } = useApp()

  if (loading) {
    return (
      <Alert role="status" icon={<Spinner />}>
        Memuat akun lokal…
      </Alert>
    )
  }

  if (!activeAccount) {
    return (
      <Alert
        tone="warn"
        role="status"
        icon={<KeyIcon size={17} className="mt-0.5 shrink-0" />}
        bodyClassName={ACTION_BODY}
      >
        <div>
          <div className="mb-0.5 font-bold tracking-[-0.01em]">
            Belum ada akun lokal
          </div>
          <div>Buat atau impor akun terlebih dahulu di halaman Akun.</div>
        </div>
        <Link
          to="/akun"
          className={buttonClass({ variant: 'primary', size: 'sm' })}
        >
          Buka Halaman Akun
        </Link>
      </Alert>
    )
  }

  if (requireActivated && !activeAccount.activated) {
    return (
      <Alert
        tone="warn"
        role="status"
        icon={<ShieldAlertIcon size={17} className="mt-0.5 shrink-0" />}
        bodyClassName={ACTION_BODY}
      >
        <div>
          <div className="mb-0.5 font-bold tracking-[-0.01em]">
            Akun <code className="font-mono">{activeAccount.user_id}</code>{' '}
            belum diaktivasi
          </div>
          <div>
            Aktivasi akun di halaman Akun sebelum bertransaksi dengan server.
          </div>
        </div>
        <Link to="/akun" className={buttonClass({ size: 'sm' })}>
          Aktivasi Akun
        </Link>
      </Alert>
    )
  }

  return null
}
