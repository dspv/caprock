/**
 * Settings → Apps & alerts → Caprock Mail: the one way from Caprock to Mail since Mail became
 * an app of its own (owner, 2026-12-10; ADR-057). No tab, key, sidebar row or
 * offer any more — this button opens Mail outside Caprock's window
 * (lib/mailwindow.ts): the installed Caprock Mail app, else the app's Mail
 * window, else Mail alone in a browser window. The accounts and mail are the
 * same as before: they live in the daemon's `mail.db`, untouched.
 */
import { Section } from './SettingsParts'
import { openCaprockMail } from '@/lib/mailwindow'

const BUTTON = 'h-[30px] justify-self-start rounded-[7px] border border-border-strong px-3 text-[12.5px] text-fg hover:bg-panel-2'

export function CaprockMailSetting() {
  return (
    <Section title="Caprock Mail">
      <p className="text-[13px] text-fg-muted">
        A separate app on this computer: every inbox you added, in one place. Your accounts and mail stay as they are.
      </p>
      <button type="button" data-open-caprock-mail className={BUTTON} onClick={() => void openCaprockMail()}>
        Open Caprock Mail
      </button>
    </Section>
  )
}
