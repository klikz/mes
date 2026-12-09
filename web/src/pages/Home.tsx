import { useQuery } from '@tanstack/react-query'
import { get } from '../api'
import { useAuth } from '../auth'
import { Card, PageHeader } from '../components/ui'

export default function Home() {
  const { me } = useAuth()
  const shift = useQuery({
    queryKey: ['shift-current'],
    queryFn: () => get<{ current: { name: string; plan_date: string; start: string; end: string } | null }>('/shifts/current'),
    refetchInterval: 30000,
  })
  const cur = shift.data?.current
  return (
    <div>
      <PageHeader title={`Xush kelibsiz, ${me?.display_name}`} />
      <Card className="max-w-md p-4 text-sm">
        <div className="text-xs uppercase text-slate-500">Joriy smena</div>
        {cur ? (
          <div className="mt-1">
            <div className="text-lg font-semibold">{cur.name}</div>
            <div className="text-slate-500">Reja sanasi: {cur.plan_date}</div>
          </div>
        ) : (
          <div className="mt-1 text-slate-500">Aniqlanmadi</div>
        )}
      </Card>
    </div>
  )
}
