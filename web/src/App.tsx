import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { Layout } from './components/Layout'
import { AppProvider } from './context/AppProvider'
import { AccountPage } from './pages/AccountPage'
import { PlaceholderPage } from './pages/PlaceholderPage'

export default function App() {
  return (
    <AppProvider>
      <BrowserRouter>
        <Routes>
          <Route element={<Layout />}>
            <Route index element={<Navigate to="/akun" replace />} />
            <Route path="/akun" element={<AccountPage />} />
            <Route
              path="/saldo"
              element={
                <PlaceholderPage
                  title="Saldo & Top-up"
                  description="Cek saldo terenkripsi dan tambah saldo dengan CKKS."
                />
              }
            />
            <Route
              path="/belanja"
              element={
                <PlaceholderPage
                  title="Belanja"
                  description="Pilih produk dan diskon untuk melakukan transaksi terenkripsi."
                />
              }
            />
            <Route
              path="/riwayat"
              element={
                <PlaceholderPage
                  title="Riwayat Transaksi"
                  description="Dekripsi lokal seluruh riwayat transaksi yang tersimpan di server."
                />
              }
            />
            <Route path="*" element={<Navigate to="/akun" replace />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </AppProvider>
  )
}
