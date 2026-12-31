import { Switch } from '../ui/Field'
import { SettingsForm, useSettingsDraft } from './SettingsForm'

const KEYS = ['passwordMinLength', 'passwordRequireSpecial'] as const

export function SecuritySettings() {
  const form = useSettingsDraft(KEYS)
  const { draft, update } = form

  return (
    <SettingsForm form={form}>
      <fieldset className="space-y-4">
        <legend className="float-left mb-4 w-full font-semibold">Password rules</legend>
        <div className="clear-both flex items-center justify-between gap-4">
          <label htmlFor="password-min">
            <span className="block font-medium">Minimum length</span>
            <span className="block text-[13px] text-muted">Applies when a password is set or changed.</span>
          </label>
          <input
            id="password-min"
            type="number"
            min={1}
            max={72}
            required
            className="field w-20!"
            value={draft.passwordMinLength || ''}
            onChange={(e) => update({ passwordMinLength: e.target.valueAsNumber || 0 })}
          />
        </div>
        <Switch
          label="Require a special character"
          hint="Such as ! ? # or -"
          checked={draft.passwordRequireSpecial}
          onChange={(passwordRequireSpecial) => update({ passwordRequireSpecial })}
        />
      </fieldset>
    </SettingsForm>
  )
}
