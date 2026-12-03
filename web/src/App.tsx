import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { Layout } from './components/Layout'
import { AppProvider } from './context/AppProvider'
import { AccountPage } from './pages/AccountPage'
import { BalancePage } from './pages/BalancePage'
import { BatchPage } from './pages/BatchPage'
import { HistoryPage } from './pages/HistoryPage'
import { ShopPage } from './pages/ShopPage'

export default function App() {
  return (
    <AppProvider>
      <BrowserRouter>
        <Routes>
          <Route element={<Layout />}>
            <Route index element={<Navigate to="/akun" replace />} />
            <Route path="/akun" element={<AccountPage />} />
            <Route path="/saldo" element={<BalancePage />} />
            <Route path="/belanja" element={<ShopPage />} />
            <Route path="/riwayat" element={<HistoryPage />} />
            <Route path="/batch" element={<BatchPage />} />
            <Route path="*" element={<Navigate to="/akun" replace />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </AppProvider>
  )
}
