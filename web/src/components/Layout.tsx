import { NavLink, Outlet } from 'react-router-dom'
import { useApp } from '../context/appContextDef'
import { cn } from '../lib/cn'
import { BrandVaultIcon, LockIcon, RefreshIcon, ShieldAlertIcon } from './Icons'
import { Alert } from './ui/Alert'
import { ProfileBadge } from './ui/Badge'
import { Button } from './ui/Button'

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

const SHELL_GRID =
  'mx-auto grid max-w-340 grid-cols-1 desk:grid-cols-[240px_minmax(0,1fr)]'
const META_ROW = 'flex items-baseline justify-between gap-2'
const META_KEY =
  'font-mono text-[10.5px] tracking-[0.06em] text-ink-muted uppercase'
const META_VALUE = 'font-mono text-[11px] wrap-anywhere text-ink'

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
    <div className="flex min-h-screen flex-col bg-white">
      <header className="sticky top-0 z-30 h-14 border-b border-ink bg-white">
        <div className={cn(SHELL_GRID, 'h-full')}>
          <div className="flex min-w-0 items-center gap-2.5 border-line px-6 desk:border-r">
            <div className="grid size-6 shrink-0 place-items-center bg-ink text-white">
              <BrandVaultIcon size={17} />
            </div>
            <span className="text-[15px] font-bold tracking-[-0.02em] text-ink lowercase">
              blindcart
            </span>
            <span className="border-l border-line pl-2.5 font-mono text-[10px] font-semibold tracking-[0.08em] text-ink-muted uppercase">
              CKKS FHE
            </span>
          </div>

          <div className="flex min-w-0 items-center justify-end px-6">
            <label className="flex h-full items-center gap-2 border-l border-line px-4">
              <span className="font-mono text-[10.5px] font-semibold tracking-[0.08em] text-ink-muted uppercase">
                Akun
              </span>
              <select
                className="min-w-28 cursor-pointer bg-transparent px-0.5 py-1 font-mono text-[12.5px] font-semibold text-ink outline-none"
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
              <ProfileBadge
                className="mx-3.5"
                profile={activeAccount.profile}
                title={`Profil CKKS aktif: ${activeAccount.profile}`}
              />
            ) : null}

            <span
              className={cn(
                'inline-flex h-full items-center gap-1.75 border-l border-line px-4 font-mono text-[11px] font-semibold tracking-[0.05em] whitespace-nowrap uppercase',
                serverReachable ? 'text-ok-ink' : 'text-danger-ink',
              )}
              title={
                serverUrl
                  ? `Server: ${serverUrl}`
                  : 'Status koneksi server toko'
              }
            >
              <span className="size-1.5 shrink-0 bg-current" />
              <span>
                {healthError
                  ? 'Klien terputus'
                  : serverReachable
                    ? 'Server terhubung'
                    : 'Server terputus'}
              </span>
            </span>

            <Button
              variant="ghost"
              size="sm"
              onClick={() => void refreshAll()}
              title="Muat ulang status client & server"
              aria-label="Muat ulang status"
            >
              <RefreshIcon size={14} />
            </Button>
          </div>
        </div>
      </header>

      <div className={cn(SHELL_GRID, 'w-full flex-1 items-stretch')}>
        <aside className="flex flex-col justify-between border-b border-line bg-white desk:sticky desk:top-14 desk:h-[calc(100vh-56px)] desk:overflow-y-auto desk:border-r desk:border-b-0">
          <nav
            className="flex flex-row overflow-x-auto desk:flex-col desk:overflow-x-visible desk:pt-5"
            aria-label="Navigasi utama"
          >
            <div className="hidden border-b border-line px-6 pb-3 font-mono text-[10px] font-semibold tracking-[0.12em] text-ink-muted uppercase desk:block">
              Menu
            </div>
            {NAV_ITEMS.map(({ num, to, label, sub }) => (
              <NavLink
                key={to}
                to={to}
                className={({ isActive }) =>
                  cn(
                    'grid grid-cols-[24px_minmax(0,1fr)] items-baseline gap-2.5 border-b-2 px-4 py-3 transition-colors hover:bg-subtle hover:text-ink desk:border-b desk:border-l-[3px] desk:border-b-line desk:px-6 desk:py-3.5',
                    isActive
                      ? 'border-b-accent bg-subtle text-ink desk:border-l-accent'
                      : 'border-b-transparent text-ink-secondary desk:border-l-transparent',
                  )
                }
              >
                {({ isActive }) => (
                  <>
                    <span
                      className={cn(
                        'font-mono text-[11px] font-semibold',
                        isActive ? 'text-accent' : 'text-ink-muted',
                      )}
                    >
                      {num}
                    </span>
                    <span className="flex min-w-0 flex-col">
                      <span className="text-[13.5px] font-semibold tracking-[-0.01em]">
                        {label}
                      </span>
                      <span className="mt-px hidden text-[11.5px] text-ink-muted desk:block">
                        {sub}
                      </span>
                    </span>
                  </>
                )}
              </NavLink>
            ))}
          </nav>

          <div className="hidden flex-col gap-2 border-t border-line px-6 pt-4.5 pb-6 text-[12px] text-ink-secondary desk:flex">
            <div className={META_ROW}>
              <span className={META_KEY}>Akun aktif</span>
              <span className={cn(META_VALUE, 'text-right')}>
                {activeAccount ? activeAccount.user_id : '—'}
              </span>
            </div>
            <div className={META_ROW}>
              <span className={META_KEY}>Status</span>
              <span className={cn(META_VALUE, 'text-right')}>
                {!activeAccount
                  ? '—'
                  : activeAccount.activated
                    ? 'Aktif'
                    : 'Belum aktivasi'}
              </span>
            </div>
            <div className="flex flex-col items-baseline gap-0.5">
              <span className={META_KEY}>Server</span>
              <span className={cn(META_VALUE, 'text-left')}>
                {serverUrl || '—'}
              </span>
            </div>
            <div className="mt-2.5 flex items-start gap-2 border-t border-line pt-3 text-[11.5px] leading-[1.45] text-ink-muted">
              <LockIcon size={14} className="mt-0.5 shrink-0 text-accent" />
              <span>
                <code className="font-mono">secret.key</code> hanya disimpan dan
                dipakai lokal di perangkat ini.
              </span>
            </div>
          </div>
        </aside>

        <main className="flex min-w-0 flex-col gap-7 px-4 pt-5 pb-10 desk:px-10 desk:pt-8 desk:pb-16">
          {healthError ? (
            <Alert
              tone="danger"
              role="alert"
              icon={<ShieldAlertIcon size={18} className="shrink-0" />}
              title="Layanan klien lokal tidak dapat dijangkau"
            >
              {healthError}
            </Alert>
          ) : health && !health.server_reachable ? (
            <Alert
              tone="warn"
              role="status"
              icon={<ShieldAlertIcon size={18} className="shrink-0" />}
              title={<>Server toko tidak terhubung ({health.server_url})</>}
            >
              Kelola kunci lokal tetap tersedia. Jalankan server untuk aktivasi,
              cek saldo, top-up, dan transaksi.
            </Alert>
          ) : null}

          <Outlet />
        </main>
      </div>
    </div>
  )
}
