import { Navigate, Route, Routes } from 'react-router-dom'
import { useAuth } from './auth'
import { tvKey } from './api'
import Layout from './components/Layout'
import Login from './pages/Login'
import Home from './pages/Home'
import Lines from './pages/Lines'
import Shifts from './pages/Shifts'
import Products from './pages/Products'
import DowntimeReasons from './pages/DowntimeReasons'
import Faults from './pages/Faults'
import LabelTemplates from './pages/LabelTemplates'
import LabelEditor from './pages/LabelEditor'
import Printers from './pages/Printers'
import Dashboard from './pages/Dashboard'
import Tv from './pages/Tv'
import Reports from './pages/Reports'
import Telegram from './pages/Telegram'
import System from './pages/System'
import Plans from './pages/Plans'
import Users from './pages/Users'
import { Loading } from './components/ui'
import type { ReactNode } from 'react'

function Guard({ perm, children }: { perm: string; children: ReactNode }) {
  const { can } = useAuth()
  if (!can(perm)) return <div className="p-6 text-sm text-slate-500">Bu sahifaga kirish huquqingiz yo'q.</div>
  return <>{children}</>
}

export default function App() {
  const { me, loading } = useAuth()
  // TV kaliti bilan ochilgan /tv: kirish (login) talab qilinmaydi, faqat jonli panel ko'rsatiladi
  if (tvKey()) return <Tv />
  if (loading) return <Loading />
  if (!me) return <Login />
  return (
    <Routes>
      <Route path="tv" element={<Guard perm="dashboard"><Tv /></Guard>} />
      <Route element={<Layout />}>
        <Route index element={<Home />} />
        <Route path="dashboard" element={<Guard perm="dashboard"><Dashboard /></Guard>} />
        <Route path="plans" element={<Guard perm="plans"><Plans /></Guard>} />
        <Route path="reports" element={<Guard perm="reports"><Reports /></Guard>} />
        <Route path="products" element={<Guard perm="products"><Products /></Guard>} />
        <Route path="lines" element={<Guard perm="lines"><Lines /></Guard>} />
        <Route path="shifts" element={<Guard perm="shifts"><Shifts /></Guard>} />
        <Route path="downtime-reasons" element={<Guard perm="downtime-reasons"><DowntimeReasons /></Guard>} />
        <Route path="faults" element={<Guard perm="downtime-reasons"><Faults /></Guard>} />
        <Route path="label-templates" element={<Guard perm="label-templates"><LabelTemplates /></Guard>} />
        <Route path="label-templates/:id" element={<Guard perm="label-templates"><LabelEditor /></Guard>} />
        <Route path="printers" element={<Guard perm="printers"><Printers /></Guard>} />
        <Route path="users" element={<Guard perm="users"><Users /></Guard>} />
        <Route path="telegram" element={<Guard perm="telegram"><Telegram /></Guard>} />
        <Route path="system" element={<System />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}
