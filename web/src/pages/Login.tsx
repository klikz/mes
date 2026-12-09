import { useState, type FormEvent } from 'react'
import { useAuth } from '../auth'
import { Button, Card, ErrorMsg, Field, Input } from '../components/ui'

export default function Login() {
  const { login } = useAuth()
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await login(name, password)
    } catch (err: any) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex h-full items-center justify-center p-4">
      <Card className="w-full max-w-sm p-6">
        <h1 className="mb-1 text-xl font-bold">Tizimga kirish</h1>
        <p className="mb-4 text-sm text-slate-500">Login va parolingizni kiriting</p>
        <form onSubmit={submit} className="space-y-3">
          <Field label="Login">
            <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus autoComplete="username" />
          </Field>
          <Field label="Parol">
            <Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" />
          </Field>
          <ErrorMsg error={error} />
          <Button type="submit" className="w-full" disabled={busy || !name || !password}>
            {busy ? 'Kirilmoqda…' : 'Kirish'}
          </Button>
        </form>
      </Card>
    </div>
  )
}
