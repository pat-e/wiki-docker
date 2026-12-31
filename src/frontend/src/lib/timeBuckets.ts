const BUCKETS = ['Today', 'Yesterday', 'Past 7 days', 'Past 30 days', 'Older'] as const

export type TimeBucket = (typeof BUCKETS)[number]

/** Counts calendar days in the viewer's time zone, so "Yesterday" ends at midnight rather than 24 hours ago. */
function bucketOf(iso: string | undefined, now: Date): TimeBucket {
  if (!iso) return 'Older'
  const at = new Date(iso)
  const days = Math.round(
    (Date.UTC(now.getFullYear(), now.getMonth(), now.getDate()) -
      Date.UTC(at.getFullYear(), at.getMonth(), at.getDate())) /
      86_400_000,
  )
  if (days <= 0) return 'Today'
  if (days === 1) return 'Yesterday'
  if (days <= 7) return 'Past 7 days'
  if (days <= 30) return 'Past 30 days'
  return 'Older'
}

/** Groups items by age and leaves out empty groups. Items keep their order within a group. */
export function groupByTime<T>(items: T[], time: (item: T) => string | undefined): { label: TimeBucket; items: T[] }[] {
  const now = new Date()
  const groups = new Map<TimeBucket, T[]>(BUCKETS.map((label) => [label, []]))
  for (const item of items) groups.get(bucketOf(time(item), now))!.push(item)
  return [...groups].filter(([, list]) => list.length > 0).map(([label, list]) => ({ label, items: list }))
}
