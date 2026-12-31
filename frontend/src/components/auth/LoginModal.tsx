import { useApp } from '@/context/AppContext'
import { Modal } from '../ui/Modal'
import { LoginForm } from './LoginForm'

export function LoginModal() {
  const { user, setLoginOpen } = useApp()
  return (
    <Modal title="Sign in" onClose={() => setLoginOpen(false)} width="max-w-sm">
      {user && (
        <p className="mb-4 text-muted">Your session has expired. Sign in again to continue; open edits are still here.</p>
      )}
      <LoginForm />
    </Modal>
  )
}
