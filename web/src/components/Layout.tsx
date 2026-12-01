import { NavLink, Outlet } from 'react-router-dom'
import { useApp } from '../context/appContextDef'
import { BrandVaultIcon, LockIcon, RefreshIcon, ShieldAlertIcon } from './Icons'

const NAV_ITEMS = [
  {
    num: '01',
    to: '/akun',
    label: 'Akun',
    sub: 'Kunci & aktivasi',
  },
  {
    num: '02',
    to: '/saldo',
    label: 'Saldo',
    sub: 'Cek saldo & top-up',
  },
  {
    num: '03',
    to: '/belanja',
    label: 'Belanja',
    sub: 'Katalog & transaksi',
  },
  {
    num: '04',
    to: '/riwayat',
    label: 'Riwayat',
    sub: 'Log terenkripsi',
  },
  {
    num: '05',
    to: '/batch',
    label: 'Batch (SIMD)',
    sub: 'Tagihan multi-slot',
  },
] as const

export function Layout() {
  const {
    health,
    healthError,
    accounts,
    activeUserId,
    activeAccount,
    setActiveUserId,
    refreshAll,
  } = useApp()

  const serverReachable = health?.server_reachable ?? false
  const serverUrl = health?.server_url ?? ''

  return (
    <div className="app-root">
      <header className="topbar">
        <div className="topbar-inner">
          <div className="brand">
            <div className="brand-mark">
              <BrandVaultIcon size={17} />
            </div>
            <span className="brand-name">blindcart</span>
            <span className="brand-tag">CKKS FHE</span>
          </div>

          <div className="topbar-controls">
            <label className="account-picker">
              <span className="account-picker-label">Akun</span>
              <select
                aria-label="Pilih akun aktif"
                value={activeUserId}
                onChange={(e) => setActiveUserId(e.target.value)}
                disabled={accounts.length === 0}
              >
                {accounts.length === 0 ? (
                  <option value="">Belum ada akun</option>
                ) : (
                  accounts.map((acc) => (
                    <option key={acc.user_id} value={acc.user_id}>
                      {acc.user_id} ({acc.profile}
                      {acc.activated ? '' : ' • belum aktif'})
                    </option>
                  ))
                )}
              </select>
            </label>

            {activeAccount ? (
              <span
                className="profile-badge"
                title={`Profil CKKS aktif: ${activeAccount.profile}`}
              >
                {activeAccount.profile}
              </span>
            ) : null}

            <span
              className={`status-pill ${serverReachable ? 'ok' : 'offline'}`}
              title={
                serverUrl
                  ? `Server: ${serverUrl}`
                  : 'Status koneksi server toko'
              }
            >
              <span className="status-dot" />
              <span>
                {healthError
                  ? 'Klien terputus'
                  : serverReachable
                    ? 'Server terhubung'
                    : 'Server terputus'}
              </span>
            </span>

            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={() => void refreshAll()}
              title="Muat ulang status client & server"
              aria-label="Muat ulang status"
            >
              <RefreshIcon size={14} />
            </button>
          </div>
        </div>
      </header>

      <div className="workspace">
        <aside className="sidebar">
          <nav className="nav-card" aria-label="Navigasi utama">
            <div className="nav-section-label">Menu</div>
            {NAV_ITEMS.map(({ num, to, label, sub }) => (
              <NavLink
                key={to}
                to={to}
                className={({ isActive }) =>
                  `nav-link${isActive ? ' active' : ''}`
                }
              >
                <span className="nav-num">{num}</span>
                <span className="nav-link-text">
                  <span className="nav-link-label">{label}</span>
                  <span className="nav-link-sub">{sub}</span>
                </span>
              </NavLink>
            ))}
          </nav>

          <div className="sidebar-meta">
            <div className="sidebar-meta-row">
              <span className="sidebar-meta-key">Akun aktif</span>
              <span className="sidebar-meta-val">
                {activeAccount ? activeAccount.user_id : '—'}
              </span>
            </div>
            <div className="sidebar-meta-row">
              <span className="sidebar-meta-key">Status</span>
              <span className="sidebar-meta-val">
                {!activeAccount
                  ? '—'
                  : activeAccount.activated
                    ? 'Aktif'
                    : 'Belum aktivasi'}
              </span>
            </div>
            <div className="sidebar-meta-row stacked">
              <span className="sidebar-meta-key">Server</span>
              <span className="sidebar-meta-val">{serverUrl || '—'}</span>
            </div>
            <div className="privacy-note">
              <LockIcon
                size={14}
                style={{ flexShrink: 0, marginTop: 2, color: 'var(--accent)' }}
              />
              <span>
                <code className="mono">secret.key</code> hanya disimpan dan
                dipakai lokal di perangkat ini.
              </span>
            </div>
          </div>
        </aside>

        <main className="main-content">
          {healthError ? (
            <div className="alert alert-danger" role="alert">
              <ShieldAlertIcon size={18} style={{ flexShrink: 0 }} />
              <div className="alert-body">
                <div className="alert-title">
                  Layanan klien lokal tidak dapat dijangkau
                </div>
                <div>{healthError}</div>
              </div>
            </div>
          ) : health && !health.server_reachable ? (
            <div className="alert alert-warn" role="status">
              <ShieldAlertIcon size={18} style={{ flexShrink: 0 }} />
              <div className="alert-body">
                <div className="alert-title">
                  Server toko tidak terhubung ({health.server_url})
                </div>
                <div>
                  Kelola kunci lokal tetap tersedia. Jalankan server untuk
                  aktivasi, cek saldo, top-up, dan transaksi.
                </div>
              </div>
            </div>
          ) : null}

          <Outlet />
        </main>
      </div>
    </div>
  )
}
