import { Link } from 'react-router-dom'

interface PlaceholderPageProps {
  title: string
  description: string
}

export function PlaceholderPage({ title, description }: PlaceholderPageProps) {
  return (
    <div className="stack-md">
      <div className="page-header">
        <div>
          <h1 className="page-title">{title}</h1>
          <p className="page-subtitle">{description}</p>
        </div>
      </div>

      <div className="card">
        <div className="empty-state">
          <div className="empty-state-title">Halaman {title}</div>
          <div style={{ maxWidth: 440 }}>
            Shell navigasi dan manajemen akun sudah aktif. Fungsionalitas
            halaman ini diselesaikan pada tahap implementasi berikutnya.
          </div>
          <Link to="/akun" className="btn" style={{ marginTop: 8 }}>
            Kembali ke Akun
          </Link>
        </div>
      </div>
    </div>
  )
}
