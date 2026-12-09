import { useState, type ReactNode } from 'react'
import { upload } from '../api'
import { Button, ErrorMsg, Modal } from './ui'

interface Props<R> {
  title: string
  url: string // so'rov manzili; tekshirish uchun shu, qo'llash uchun &apply=1 / ?apply=1 qo'shiladi
  hint?: ReactNode
  render: (r: R) => ReactNode
  canApply: (r: R) => boolean
  onClose: () => void
  onApplied: () => void
}

export default function ImportDialog<R extends { applied: boolean }>({ title, url, hint, render, canApply, onClose, onApplied }: Props<R>) {
  const [file, setFile] = useState<File | null>(null)
  const [result, setResult] = useState<R | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const sep = url.includes('?') ? '&' : '?'

  const run = async (apply: boolean) => {
    if (!file) return
    setBusy(true)
    setError(null)
    try {
      const r = await upload<R>(url + (apply ? sep + 'apply=1' : ''), file)
      setResult(r)
      if (r.applied) onApplied()
    } catch (e: any) {
      setError(e.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title={title} onClose={onClose} wide>
      <div className="space-y-3">
        {hint && <div className="text-sm text-slate-500">{hint}</div>}
        {!result?.applied && (
          <div className="flex items-center gap-2">
            <input
              type="file"
              accept=".xlsx"
              onChange={(e) => {
                setFile(e.target.files?.[0] ?? null)
                setResult(null)
              }}
              className="text-sm"
            />
            <Button onClick={() => run(false)} disabled={!file || busy}>
              Tekshirish
            </Button>
          </div>
        )}
        <ErrorMsg error={error} />
        {result && <div className="max-h-96 overflow-y-auto text-sm">{render(result)}</div>}
        <div className="flex justify-end gap-2">
          {result?.applied ? (
            <Button onClick={onClose}>Yopish</Button>
          ) : (
            <>
              <Button variant="secondary" onClick={onClose}>
                Bekor qilish
              </Button>
              <Button onClick={() => run(true)} disabled={!result || !canApply(result) || busy}>
                Qo'llash
              </Button>
            </>
          )}
        </div>
      </div>
    </Modal>
  )
}
