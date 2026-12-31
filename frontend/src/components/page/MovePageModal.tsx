import { useState } from 'react'
import { useWiki } from '@/context/WikiContext'
import { api, errorMessage } from '@/lib/api'
import type { Page } from '@/lib/types'
import { Button } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { FormError } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { ParentSelect } from './ParentSelect'

/** Works without a mouse and across spaces, unlike dragging in the sidebar. */
export function MovePageModal({ page, onClose }: { page: Page; onClose: () => void }) {
  const { spaces, refresh } = useWiki()
  const { toast } = useFeedback()
  const [target, setTarget] = useState({ spaceId: page.spaceId, parentId: page.parentId })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const unchanged = target.spaceId === page.spaceId && target.parentId === page.parentId

  const move = async () => {
    setBusy(true)
    setError('')
    try {
      await api.movePage(page.id, { ...target, setParent: true })
      refresh()
      onClose()
      toast('Page moved')
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <Modal
      title={`Move “${page.title}”`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" loading={busy} disabled={unchanged} onClick={() => void move()}>
            Move page
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <ParentSelect
          spaces={spaces ?? []}
          spaceId={target.spaceId}
          parentId={target.parentId}
          excludeId={page.id}
          onChange={(spaceId, parentId) => setTarget({ spaceId, parentId })}
        />
        <p className="text-[13px] text-muted">Subpages move along with the page.</p>
        <FormError>{error}</FormError>
      </div>
    </Modal>
  )
}
