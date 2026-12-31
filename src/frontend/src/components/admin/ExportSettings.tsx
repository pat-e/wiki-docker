import { Download } from 'lucide-react'
import { exportUrl } from '@/lib/api'

export function ExportSettings() {
  return (
    <div className="space-y-4">
      <div>
        <h2 className="font-semibold">Full wiki export</h2>
        <p className="mt-1 max-w-prose text-muted">
          A ZIP archive with one folder per space. Pages are saved as Markdown in their page hierarchy, with attachments
          alongside.
        </p>
      </div>
      <a
        href={exportUrl.all}
        download
        className="inline-flex h-8 items-center gap-1.5 rounded-md bg-accent-solid px-3 font-medium text-white hover:bg-accent-solid-hover"
      >
        <Download size={14} /> Download ZIP
      </a>
    </div>
  )
}
