import { useState } from 'react'
import { NavLink, Outlet } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { get } from '../api'
import { useAuth } from '../auth'

interface Item {
  to: string
  key: string
  label: string
  group: string
}

const ITEMS: Item[] = [
  { to: '/dashboard', key: 'dashboard', label: 'Jonli panel', group: 'Boshqaruv' },
  { to: '/plans', key: 'plans', label: 'Reja', group: 'Ishlab chiqarish' },
  { to: '/reports', key: 'reports', label: 'Hisobotlar', group: 'Hisobotlar' },
  { to: '/products', key: 'products', label: 'Modellar', group: "Ma'lumotnomalar" },
  { to: '/lines', key: 'lines', label: 'Liniyalar', group: "Ma'lumotnomalar" },
  { to: '/shifts', key: 'shifts', label: 'Smenalar', group: "Ma'lumotnomalar" },
  { to: '/downtime-reasons', key: 'downtime-reasons', label: "To'xtalish sabablari", group: "Ma'lumotnomalar" },
  { to: '/faults', key: 'downtime-reasons', label: 'Nosozliklar', group: "Ma'lumotnomalar" },
  { to: '/label-templates', key: 'label-templates', label: 'Label shablonlari', group: 'Label' },
  { to: '/printers', key: 'printers', label: 'Printerlar', group: 'Label' },
  { to: '/users', key: 'users', label: 'Foydalanuvchilar', group: 'Tizim' },
  { to: '/telegram', key: 'telegram', label: 'Telegram', group: 'Tizim' },
]

export default function Layout() {
  const { me, logout, can } = useAuth()
  const [dark, setDark] = useState(() => document.documentElement.classList.contains('dark'))
  const cfg = useQuery({ queryKey: ['config'], queryFn: () => get<{ org_name: string }>('/meta/config') })

  const toggleTheme = () => {
    const next = !dark
    document.documentElement.classList.toggle('dark', next)
    try {
      localStorage.setItem('mes_theme', next ? 'dark' : 'light')
    } catch {
      /* ignore */
    }
    setDark(next)
  }

  const visible = [...ITEMS.filter((i) => can(i.key)), ...(me?.is_superadmin ? [{ to: '/system', key: 'system', label: 'Tizim holati', group: 'Tizim' }] : [])]
  const groups = [...new Set(visible.map((i) => i.group))]

  return (
    <div className="flex h-full">
      <aside className="flex w-60 shrink-0 flex-col border-r border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900">
        <div className="border-b border-slate-200 px-4 py-4 dark:border-slate-800">
          <div className="text-lg font-bold">{cfg.data?.org_name || 'Premier Nazorat'}</div>
          <div className="text-xs text-slate-500">Ishlab chiqarish nazorati</div>
        </div>
        <nav className="flex-1 overflow-y-auto px-2 py-3">
          {groups.map((g) => (
            <div key={g} className="mb-3">
              <div className="px-2 pb-1 text-xs font-semibold uppercase text-slate-400">{g}</div>
              {visible
                .filter((i) => i.group === g)
                .map((i) => (
                  <NavLink
                    key={i.to}
                    to={i.to}
                    className={({ isActive }) =>
                      'block rounded-md px-3 py-1.5 text-sm ' +
                      (isActive
                        ? 'bg-blue-600 text-white'
                        : 'text-slate-700 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800')
                    }
                  >
                    {i.label}
                  </NavLink>
                ))}
            </div>
          ))}
        </nav>
        <div className="border-t border-slate-200 p-3 text-sm dark:border-slate-800">
          <div className="truncate font-medium">{me?.display_name}</div>
          <div className="mb-2 truncate text-xs text-slate-500">{me?.login}</div>
          <div className="flex gap-2">
            <button onClick={toggleTheme} className="rounded-md border border-slate-300 px-2 py-1 text-xs hover:bg-slate-100 dark:border-slate-600 dark:hover:bg-slate-800">
              {dark ? 'Yorug\' rejim' : 'Qorong\'i rejim'}
            </button>
            <button onClick={logout} className="rounded-md border border-slate-300 px-2 py-1 text-xs hover:bg-slate-100 dark:border-slate-600 dark:hover:bg-slate-800">
              Chiqish
            </button>
          </div>
        </div>
      </aside>
      <main className="min-w-0 flex-1 overflow-y-auto p-6">
        <Outlet />
      </main>
    </div>
  )
}
