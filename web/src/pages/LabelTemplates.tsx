import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post, type LabelTemplate } from '../api'
import { useAuth } from '../auth'
import { Badge, Button, Loading, PageHeader, Table, Td } from '../components/ui'

export default function LabelTemplates() {
  const { can } = useAuth()
  const manage = can('label-templates', 'manage')
  const nav = useNavigate()
  const qc = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const q = useQuery({ queryKey: ['label-templates'], queryFn: () => get<LabelTemplate[]>('/label-templates') })
  const refresh = () => qc.invalidateQueries({ queryKey: ['label-templates'] })
  const copy = useMutation({
    mutationFn: (id: number) => post<{ id: number }>(`/label-templates/${id}/copy`),
    onSuccess: (r) => nav(`/label-templates/${r.id}`),
    onError: (e: any) => setError(e.message),
  })
  const remove = useMutation({
    mutationFn: (id: number) => del(`/label-templates/${id}`),
    onSuccess: refresh,
    onError: (e: any) => setError(e.message),
  })

  if (q.isLoading) return <Loading />
  return (
    <div>
      <PageHeader title="Label shablonlari" actions={manage && <Button onClick={() => nav('/label-templates/new')}>+ Shablon yaratish</Button>} />
      {error && <div className="mb-3 rounded-md bg-red-50 px-3 py-2 text-sm text-red-700 dark:bg-red-900/30 dark:text-red-300">{error}</div>}
      <Table head={['Nomi', "O'lcham", 'DPI', 'Versiya', 'Printerlar', '']}>
        {q.data?.map((t) => (
          <tr key={t.id}>
            <Td className="font-medium">{t.name}</Td>
            <Td>
              {t.width_mm} × {t.height_mm} mm
            </Td>
            <Td>{t.dpi}</Td>
            <Td>v{t.version}</Td>
            <Td>{t.bindings ? <Badge tone="green">{t.bindings} ta bog'lama</Badge> : <Badge>Ulanmagan</Badge>}</Td>
            <Td className="text-right">
              <div className="flex justify-end gap-2">
                <Button variant="secondary" onClick={() => nav(`/label-templates/${t.id}`)}>
                  {manage ? 'Tahrirlash' : "Ko'rish"}
                </Button>
                {manage && (
                  <>
                    <Button variant="ghost" onClick={() => copy.mutate(t.id!)}>
                      Nusxa
                    </Button>
                    <Button variant="ghost" onClick={() => confirm(`"${t.name}" shablonini o'chirasizmi?`) && remove.mutate(t.id!)}>
                      O'chirish
                    </Button>
                  </>
                )}
              </div>
            </Td>
          </tr>
        ))}
        {q.data?.length === 0 && (
          <tr>
            <Td className="text-slate-500">Shablonlar yo'q</Td>
          </tr>
        )}
      </Table>
    </div>
  )
}
