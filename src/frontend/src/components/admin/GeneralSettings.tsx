import { useApp } from '@/context/AppContext'
import type { Visibility } from '@/lib/types'
import { VISIBILITY, VISIBILITY_ORDER } from '@/lib/visibility'
import { Field, Switch } from '../ui/Field'
import { SettingsForm, useSettingsDraft } from './SettingsForm'

const RETENTION_DAYS = [30, 60, 90]

const KEYS = [
  'siteTitle',
  'allowAnonymousRead',
  'defaultVisibility',
  'trashRetentionDays',
  'openInternalLinksInNewTab',
  'openExternalLinksInNewTab',
] as const

export function GeneralSettings() {
  const { settings } = useApp()
  const form = useSettingsDraft(KEYS)
  const { draft, update } = form

  // The API accepts any number of days, so the current value may not be one of ours.
  const retentionOptions = [...new Set([...RETENTION_DAYS, settings.trashRetentionDays])]
    .filter((days) => days > 0)
    .sort((a, b) => a - b)

  return (
    <SettingsForm form={form}>
      <Field label="Site title" value={draft.siteTitle} onChange={(e) => update({ siteTitle: e.target.value })} required />
      <Switch
        label="Allow guests to read public pages"
        hint="When off, everyone must sign in before seeing anything."
        checked={draft.allowAnonymousRead}
        onChange={(allowAnonymousRead) => update({ allowAnonymousRead })}
      />
      <div>
        <label htmlFor="default-visibility" className="mb-1 block font-medium">
          Visibility of new pages
        </label>
        <select
          id="default-visibility"
          className="field"
          value={draft.defaultVisibility}
          onChange={(e) => update({ defaultVisibility: e.target.value as Visibility })}
        >
          {VISIBILITY_ORDER.map((v) => (
            <option key={v} value={v}>
              {VISIBILITY[v].label} – {VISIBILITY[v].hint}
            </option>
          ))}
        </select>
      </div>
      <div>
        <label htmlFor="trash-retention" className="mb-1 block font-medium">
          Recycle bin
        </label>
        <select
          id="trash-retention"
          className="field"
          aria-describedby="trash-retention-hint"
          value={draft.trashRetentionDays}
          onChange={(e) => update({ trashRetentionDays: Number(e.target.value) })}
        >
          <option value={0}>Keep deleted pages forever</option>
          {retentionOptions.map((days) => (
            <option key={days} value={days}>
              Auto-delete after {days} {days === 1 ? 'day' : 'days'}
            </option>
          ))}
        </select>
        <p id="trash-retention-hint" className="mt-1 text-[13px] text-muted">
          {draft.trashRetentionDays > 0
            ? 'Also applies to pages that are in the recycle bin already. They can’t be recovered afterwards.'
            : 'Pages stay in the recycle bin until someone deletes them permanently.'}
        </p>
      </div>
      <fieldset className="border-t pt-5">
        <legend className="float-left mb-4 w-full font-semibold">Links</legend>
        <div className="clear-both grid gap-4 sm:grid-cols-2">
          {([
            ['openInternalLinksInNewTab', 'Internal page links'],
            ['openExternalLinksInNewTab', 'External links'],
          ] as const).map(([key, label]) => (
            <label key={key}>
              <span className="mb-1 block font-medium">{label}</span>
              <select
                className="field"
                value={String(draft[key])}
                onChange={(e) => update({ [key]: e.target.value === 'true' })}
              >
                <option value="false">Same tab</option>
                <option value="true">New tab</option>
              </select>
            </label>
          ))}
        </div>
      </fieldset>
    </SettingsForm>
  )
}
