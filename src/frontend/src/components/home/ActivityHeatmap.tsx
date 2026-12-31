import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { useWiki } from '@/context/WikiContext'
import { api, errorMessage } from '@/lib/api'
import type { EditActivity } from '@/lib/types'
import { cx, pageHref } from '@/lib/utils'
import { Skeleton } from '../ui/Bits'
import { FormError } from '../ui/Field'

const shades = [
  'bg-sunken',
  'bg-[#a4e5be] dark:bg-[#164b37]',
  'bg-[#5bc28a] dark:bg-[#1b7950]',
  'bg-[#25995e] dark:bg-[#30ae6c]',
  'bg-[#10673f] dark:bg-[#65db9a]',
]
const dayLength = 86_400_000
const month = new Intl.DateTimeFormat('en', { month: 'short', timeZone: 'UTC' })
const day = new Intl.DateTimeFormat('en', { month: 'short', day: 'numeric', timeZone: 'UTC' })
const number = new Intl.NumberFormat()
const edits = (count: number) => `${number.format(count)} ${count === 1 ? 'edit' : 'edits'}`

export function ActivityHeatmap() {
  const { revision } = useWiki()
  const [scope, setScope] = useState<EditActivity['scope']>('all')
  const [year, setYear] = useState('rolling')
  const [data, setData] = useState<EditActivity | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    const ctrl = new AbortController()
    setError('')
    api.activity(year, scope, ctrl.signal).then(
      (result) => !ctrl.signal.aborted && setData(result),
      (err) => !ctrl.signal.aborted && setError(errorMessage(err)),
    )
    return () => ctrl.abort()
  }, [scope, year, revision])

  const years = new Set(data?.years)
  if (year !== 'rolling') years.add(Number(year))

  return (
    <div className="@container">
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2 text-[13px]">
        <div role="group" aria-label="Edits by" className="flex rounded-md bg-sunken p-0.5">
          {(['all', 'mine'] as const).map((value) => (
            <button
              key={value}
              aria-pressed={scope === value}
              onClick={() => setScope(value)}
              className={cx(
                'h-6 rounded px-3 font-medium',
                scope === value ? 'bg-raised shadow-xs' : 'text-muted hover:text-ink',
              )}
            >
              {value === 'all' ? 'All' : 'Mine'}
            </button>
          ))}
        </div>
        <select
          aria-label="Activity year"
          className="h-7 rounded-md border border-line-strong bg-canvas px-2"
          value={year}
          onChange={(event) => setYear(event.target.value)}
        >
          <option value="rolling">Last 12 months</option>
          {[...years].sort((a, b) => b - a).map((y) => <option key={y}>{y}</option>)}
        </select>
      </div>
      {error ? (
        <FormError>{error}</FormError>
      ) : !data || data.scope !== scope || data.year !== year ? (
        <Skeleton className="h-28" />
      ) : (
        <>
          <Calendar data={data} />
          <div className="mt-3 flex items-center justify-between gap-2 text-xs text-muted">
            <span className="font-medium text-ink">{edits(data.total)}</span>
            <div className="flex items-center gap-1">
              Less
              {shades.map((shade, level) => (
                <span key={shade} title={['0', '1', '2–3', '4–7', '8+'][level]} className={cx('size-2.5 rounded-xs', shade)} />
              ))}
              More
            </div>
          </div>
          {data.recent.length > 0 && (
            <ul aria-label="Recent edits" className="mt-3 divide-y border-t">
              {data.recent.map(({ date, count, pages }) => (
                <li key={date} className="grid grid-cols-[3.5rem_minmax(0,1fr)_auto] items-baseline gap-2 py-2 text-[13px]">
                  <time className="text-xs font-medium text-muted" dateTime={date} title={date}>
                    {day.format(Date.parse(date))}
                  </time>
                  <div className="flex min-w-0 flex-wrap items-baseline gap-x-1">
                    {pages.map((page, i) => (
                      <Link
                        key={page.id}
                        to={pageHref(page.spaceSlug, page.slug)}
                        title={page.spaceSlug + ' / ' + page.title}
                        className="max-w-full truncate hover:text-accent hover:underline"
                      >
                        {page.title}{i < pages.length - 1 && ','}
                      </Link>
                    ))}
                  </div>
                  <span className="text-xs whitespace-nowrap text-muted">{edits(count)}</span>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </div>
  )
}

// Date-only values come from the server. Use whole calendar days, independent of DST or the browser's zone.
function Calendar({ data }: { data: EditActivity }) {
  const [active, setActive] = useState<number | null>(null)
  const rolling = data.year === 'rolling'
  const end = Date.parse(rolling ? data.today : data.year + '-12-31')
  const start = rolling ? end - 364 * dayLength : Date.parse(data.year + '-01-01')
  const offset = (new Date(start).getUTCDay() + 6) % 7
  const length = (end - start) / dayLength + 1
  const weeks = Math.ceil((offset + length) / 7)
  const counts = new Map(data.days.map(({ date, count }) => [date, count]))
  const dates = Array.from({ length }, (_, i) => new Date(start + i * dayLength).toISOString().slice(0, 10))
  const week = (i: number) => Math.floor((i + offset) / 7)
  const describe = (date: string) => `${date} · ${edits(counts.get(date) ?? 0)}`

  return (
    <div
      className="relative grid gap-px text-[11px] leading-none text-muted @[540px]:gap-0.5 @[600px]:text-xs"
      style={{ gridTemplateColumns: `1.75rem repeat(${weeks}, minmax(0, 1fr))`, gridTemplateRows: '1rem repeat(7, auto)' }}
      role="group"
      aria-label="Daily edit counts"
      tabIndex={0}
      onFocus={() => setActive(length - 1)}
      onBlur={() => setActive(null)}
      onPointerLeave={() => setActive(null)}
      onKeyDown={(e) => {
        const step = { ArrowRight: 7, ArrowLeft: -7, ArrowUp: -1, ArrowDown: 1 }[e.key]
        if (step) {
          e.preventDefault()
          setActive((i) => Math.min(length - 1, Math.max(0, (i ?? length - 1) + step)))
        }
      }}
    >
      {['Mon', 'Wed', 'Fri'].map((name, i) => (
        <span key={name} className="self-center" style={{ gridColumn: 1, gridRow: 2 + i * 2 }}>{name}</span>
      ))}
      {dates.map((iso, i) => {
        if (!iso.endsWith('-01') || weeks - week(i) < 4) return null
        return (
          <span
            key={iso}
            className={Number(iso.slice(5, 7)) % 2 === 0 ? '@max-[400px]:hidden' : undefined}
            style={{ gridRow: 1, gridColumn: week(i) + 2 }}
          >
            {month.format(Date.parse(iso))}
          </span>
        )
      })}
      {dates.map((iso, i) => {
        const n = counts.get(iso) ?? 0
        const level = n >= 8 ? 4 : n >= 4 ? 3 : n >= 2 ? 2 : n
        return (
          <span
            key={iso}
            role="img"
            aria-label={describe(iso)}
            className={cx('aspect-square w-full rounded-[1px] @[600px]:rounded-xs', shades[level], active === i && 'ring-1 ring-ink')}
            style={{ gridColumn: week(i) + 2, gridRow: ((offset + i) % 7) + 2 }}
            onPointerEnter={() => setActive(i)}
          />
        )
      })}
      {active !== null && (
        <span
          role="tooltip"
          className="pointer-events-none absolute z-10 -translate-x-1/2 -translate-y-full rounded bg-ink px-2 py-1 text-xs whitespace-nowrap text-canvas shadow-pop"
          style={{
            left: `clamp(4.5rem, calc(1.75rem + (100% - 1.75rem) * ${(week(active) + 0.5) / weeks}), 100% - 4.5rem)`,
            top: `calc(0.75rem + (100% - 1rem) * ${((offset + active) % 7) / 7})`,
          }}
        >
          {describe(dates[active])}
        </span>
      )}
    </div>
  )
}
