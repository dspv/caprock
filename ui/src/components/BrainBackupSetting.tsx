/**
 * Settings → 2nd Brain → *Back up 2nd Brain to the cloud (encrypted)*
 * (ADR-119). Off until the user turns it on, and nothing is uploaded
 * without 2nd Brain Cloud, the paid subscription (ADR-119 as amended
 * 2026-11-30): its line heads the block — *2nd Brain Cloud · yearly ·
 * renews 30 Nov 2027* with *Manage billing* — or, when it is not active,
 * the offer takes the place of the backup's last upload and *Back up now*.
 *
 * Turning it on makes a recovery key on this computer and shows it here once,
 * with Copy and *I saved it*; nothing is uploaded before that click. The key
 * is kept in the system's secret store and never sent: what goes to the
 * server is ciphertext. Rule 4 lets an outbound call exist only when the user
 * turned it on and the place it is switched on says what it sends, so the
 * switch carries that line whatever the explanations setting says.
 *
 * Restore takes a typed key (or this computer's own), lists the backups it
 * opens, and writes the chosen one in, merged or replacing, after an in-page
 * confirm; the daemon copies the brain here aside first.
 */
import { useCallback, useEffect, useState } from 'react'
import { api, errText, type BrainBackupListing, type BrainBackupStatus } from '@/lib/api'
import { fmtAgo, fmtBytes } from '@/lib/format'
import { Toggle } from '@/components/SettingsParts'
import { BRAIN_BACKUP } from '@/components/Pairing'
import { BrainCloudDialog, BRAIN_CLOUD_PRICE } from '@/components/BrainCloudOffer'
import { extProps } from '@/lib/externalLinks'
import type { BrainCloudStatus } from '@/lib/api'
import { dateWords } from '../lib/dateformat'
import { href, useRoute, type SubscribePeriod } from '@/lib/router'

/** What turning it on sends, and where (rule 4). */
export function backupDisclosure(server: string, gapHours: number): string {
  const host = server || 'caprock.dev'
  return `When on, with 2nd Brain Cloud, 2nd Brain's memories and links are encrypted on this computer and uploaded to ${host}: after a change, at most once every ${gapHours || 6} hours, and it keeps the newest of each of the last 30 days; every few minutes the changes your other computers with this key made are taken in, and this one's sent, encrypted the same way. ${host} receives only ciphertext, its size and the time; the recovery key never leaves this computer, so nobody, Caprock included, can read a backup without it. Sessions, prose and Obsidian notes are never in it. Sync and cloud copies work while you're subscribed. If you cancel, your copies stay in the cloud for at least 30 days.`
}

/** 1827878400 as "30 Nov 2027", the same on every screen. */
export function cloudDate(unixSeconds: number): string {
  return dateWords(new Date(unixSeconds * 1000), 'en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })
}

/** "2nd Brain Cloud · yearly · renews 30 Nov 2027", or how it ends. */
export function cloudLine(c: BrainCloudStatus): string {
  const parts = ['2nd Brain Cloud']
  if (c.period === 'year') parts.push('yearly')
  if (c.period === 'month') parts.push('monthly')
  if (c.status === 'past_due' || c.status === 'unpaid') parts.push('payment failed, Stripe retries')
  else if (c.renews_at) parts.push(`${c.cancel_at_period_end ? 'ends' : 'renews'} ${cloudDate(c.renews_at)}`)
  return parts.join(' · ')
}

/** The subscription's block: active, awaited, ended, or the offer. */
function CloudBlock({ st, onChanged }: { st: BrainBackupStatus; onChanged: () => void }) {
  const [open, setOpen] = useState<SubscribePeriod | null>(null)
  const [busy, setBusy] = useState(false)
  const c = st.cloud
  // caprock.dev's Subscribe buttons (#/settings/brain/subscribe-year): the
  // dialog opens on that period, once — the address becomes #/settings/brain,
  // so a reload does not open it again. Nothing is sent before its button.
  const route = useRoute()
  const asked = route.name === 'settings' ? route.subscribe : undefined
  const canSubscribe = !!c && !c.active && !c.waiting
  useEffect(() => {
    if (!asked || !location.hash.includes('/subscribe-')) return
    history.replaceState(history.state, '', href({ name: 'settings', section: 'brain' }))
    if (canSubscribe) setOpen(asked)
  }, [route, asked, canSubscribe])
  if (!c) return null
  if (c.active) {
    return (
      <div className="grid gap-1" data-brain-cloud-sub>
        <p className="text-[13.5px] font-medium text-fg" data-brain-cloud-line>{cloudLine(c)}</p>
        {/* Billing is a fact, not an explanation: shown with explanations off. */}
        <p className="text-[12.5px] text-fg-muted" data-keep>
          {c.manage_url
            ? <a href={c.manage_url} target="_blank" rel="noreferrer" className="text-accent underline" data-brain-cloud-manage {...extProps('Stripe’s billing page')}>Manage billing</a>
            : <span data-brain-cloud-receipt>Manage billing from the link in Stripe’s receipt email.</span>}
          {st.on && c.sync_at ? <> · Synced through the cloud {fmtAgo(c.sync_at)}{c.sync_computers ? `, with ${c.sync_computers} other computer${c.sync_computers === 1 ? '' : 's'}` : ''}.</> : null}
        </p>
        {c.sync_error && st.on && <p className="text-[12.5px] text-warn" data-brain-cloud-sync-error>The last cloud sync failed: {c.sync_error}</p>}
        {!st.on && !st.pending && <p className="text-[12.5px] text-fg-muted" data-keep>Turn the backup on below to make your recovery key: copies and sync start once you saved it.</p>}
      </div>
    )
  }
  const check = () => { setBusy(true); api.brainCloudRefresh().then(onChanged, onChanged).finally(() => setBusy(false)) }
  return (
    <div className="grid gap-2 rounded-[9px] border border-accent/45 bg-accent/[0.05] p-3" data-brain-cloud-offer>
      {c.waiting ? (
        <p className="text-[13.5px] text-fg" role="status" data-brain-cloud-waiting>
          Waiting for the payment in your browser…{' '}
          <button type="button" className="text-accent underline" disabled={busy} onClick={check}>Check now</button>
        </p>
      ) : (
        <>
          <p className="text-[13.5px] text-fg">
            {c.ended_at
              ? <>2nd Brain Cloud ended. Sync stopped; your cloud copies stay {c.restore_promised_until ? <>until at least {cloudDate(c.restore_promised_until)}</> : 'for at least 30 days'}. Subscribe again to keep them. This computer keeps everything.</>
              : <>Copies of 2nd Brain for each of the last 30 days, and sync between your computers through the cloud: 2nd Brain Cloud, ${BRAIN_CLOUD_PRICE.month} a month or ${BRAIN_CLOUD_PRICE.year} a year. {st.on ? 'Nothing is uploaded until it is active.' : ''}</>}
          </p>
          <div><button type="button" className={primary} onClick={() => setOpen('year')} data-brain-cloud-open-settings>Subscribe…</button></div>
        </>
      )}
      {open && <BrainCloudDialog backupOn={st.on} startPeriod={open} onClose={() => { setOpen(null); onChanged() }} />}
    </div>
  )
}

/** 20261129T101500Z as a local date and time. */
export function backupWhen(id: string): string {
  const m = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})Z$/.exec(id)
  if (!m) return id
  const [y, mo, da, h, mi, se] = m.slice(1).map(Number) as [number, number, number, number, number, number]
  const d = new Date(Date.UTC(y, mo - 1, da, h, mi, se))
  return dateWords(d, undefined, { dateStyle: 'medium', timeStyle: 'short' })
}

const btn = 'inline-flex h-8 items-center rounded-[7px] border border-border px-3 text-[13.5px] text-fg hover:border-border-strong disabled:opacity-50'
const primary = 'inline-flex h-8 items-center rounded-[7px] bg-accent px-3 text-[13.5px] font-medium text-bg disabled:opacity-50'

function KeyBox({ value }: { value: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <div className="flex flex-wrap items-center gap-2">
      <code data-backup-key className="mono select-all break-all rounded-[7px] border border-border-strong bg-panel-2 px-2.5 py-1.5 text-[13.5px] text-fg">{value}</code>
      <button type="button" className={btn} onClick={() => {
        void navigator.clipboard?.writeText(value).then(() => { setCopied(true); window.setTimeout(() => setCopied(false), 1500) }, () => {})
      }}>{copied ? 'Copied' : 'Copy'}</button>
    </div>
  )
}

export function BrainBackupSetting() {
  const [st, setSt] = useState<BrainBackupStatus | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  // The new key, shown until "I saved it"; it is never read back on its own.
  const [fresh, setFresh] = useState('')
  const [shown, setShown] = useState('')
  const [askDelete, setAskDelete] = useState(false)
  const load = useCallback(() => { api.brainBackup().then(setSt, (e: unknown) => setErr(errText(e))) }, [])
  useEffect(load, [load])
  if (!st) return err ? <p className="text-[12.5px] text-danger">{err}</p> : null

  const run = <T,>(p: Promise<T>, then?: (v: T) => void) => {
    setErr('')
    setBusy(true)
    return p.then((v) => { then?.(v); load() }, (e: unknown) => { setErr(errText(e)); load() }).finally(() => setBusy(false))
  }
  const toggle = (on: boolean) => {
    if (on) void run(api.brainBackupOn(), (r) => setFresh(r.key ?? ''))
    else { setFresh(''); setShown(''); void run(api.brainBackupOff()) }
  }
  const checked = st.on || (st.pending && !!fresh)

  return (
    <div id={BRAIN_BACKUP} className="scroll-mt-[var(--settings-top,4rem)] grid gap-2.5 border-t border-[var(--app-hairline)] pt-3" data-brain-backup>
      <CloudBlock st={st} onChanged={load} />
      <Toggle
        checked={checked}
        onChange={toggle}
        keep
        label="Back up 2nd Brain to the cloud (encrypted)"
        hint={backupDisclosure(st.server, st.min_gap_hours)}
      />
      {fresh && st.pending && (
        <div className="grid gap-2 rounded-[9px] border border-border-strong p-3" data-backup-new-key>
          <p className="text-[13.5px] text-fg">Your recovery key. Save it somewhere that is not this computer: a password manager, or on paper.</p>
          <KeyBox value={fresh} />
          <p className="text-[12.5px] text-fg-muted">
            It is the only way to restore the backup on another computer, and it is shown once. It is also kept in this computer&rsquo;s {st.key_where.kind === 'keychain' ? 'Keychain' : 'secret store'}; Caprock never sends it anywhere. Nothing is uploaded until you confirm.
          </p>
          <div className="flex flex-wrap gap-2">
            <button type="button" className={primary} disabled={busy} onClick={() => void run(api.brainBackupConfirm(), () => setFresh(''))}>I saved it</button>
            <button type="button" className={btn} disabled={busy} onClick={() => toggle(false)}>Cancel</button>
          </div>
        </div>
      )}
      {st.pending && !fresh && (
        <p className="text-[12.5px] text-fg-muted">A recovery key was made but not confirmed as saved, so nothing was uploaded. Turn the backup on again for a new key.</p>
      )}
      {st.on && (!st.cloud || st.cloud.active) && (
        <div className="grid gap-2">
          <p className="text-[13px] text-fg-muted" data-backup-last>
            {st.last_at ? <>Last backup {fmtAgo(st.last_at)}, {fmtBytes(st.last_size)} encrypted.</> : 'No backup yet: the first is made within a few minutes.'}
            {st.checked_at && st.last_at && st.checked_at > st.last_at ? <> Checked {fmtAgo(st.checked_at)}; unchanged since.</> : null}
          </p>
          {st.error && <p className="text-[12.5px] text-warn" data-backup-error>The last try failed {fmtAgo(st.error_at)}: {st.error}</p>}
          <div className="flex flex-wrap gap-2">
            <button type="button" className={btn} disabled={busy} onClick={() => void run(api.brainBackupNow())}>Back up now</button>
            {shown
              ? <button type="button" className={btn} onClick={() => setShown('')}>Hide recovery key</button>
              : <button type="button" className={btn} disabled={busy} onClick={() => void run(api.brainBackupKey(), (r) => setShown(r.key))}>Show recovery key</button>}
          </div>
          {shown && <KeyBox value={shown} />}
        </div>
      )}
      {st.has_key && !st.pending && (
        askDelete ? (
          <div className="grid gap-2 rounded-[9px] border border-danger/50 p-3" data-backup-delete-confirm>
            <p className="text-[13.5px] text-fg">Delete every backup and sync copy of this key from {st.server}, and forget the key on this computer? The brain here stays, and so does the subscription. This cannot be undone.</p>
            <div className="flex flex-wrap gap-2">
              <button type="button" className={`${btn} border-danger text-danger`} disabled={busy}
                onClick={() => void run(api.brainBackupDelete(), () => { setAskDelete(false); setShown('') })}>Delete from the cloud</button>
              <button type="button" className={btn} onClick={() => setAskDelete(false)}>Cancel</button>
            </div>
          </div>
        ) : (
          <div><button type="button" className={`${btn} text-danger`} onClick={() => setAskDelete(true)}>Delete from the cloud…</button></div>
        )
      )}
      {err && <p className="text-[12.5px] text-danger" data-backup-err>{err}</p>}
      <BackupRestore st={st} onDone={load} />
    </div>
  )
}

/** *Restore 2nd Brain from the cloud*: key, list, pick, merge or replace, confirm. */
function BackupRestore({ st, onDone }: { st: BrainBackupStatus; onDone: () => void }) {
  const [open, setOpen] = useState(false)
  const [key, setKey] = useState('')
  const [list, setList] = useState<BrainBackupListing | null>(null)
  const [pick, setPick] = useState('')
  const [mode, setMode] = useState<'merge' | 'replace'>('merge')
  const [keep, setKeep] = useState(true)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [done, setDone] = useState('')
  if (!open) {
    return <div><button type="button" className={btn} onClick={() => setOpen(true)} data-backup-restore-open>Restore 2nd Brain from the cloud…</button></div>
  }
  const find = () => {
    setErr(''); setDone(''); setList(null); setPick(''); setConfirm(false); setBusy(true)
    api.brainBackupList(key.trim()).then((l) => { setList(l); setPick(l.backups[0]?.id ?? '') }, (e: unknown) => setErr(errText(e))).finally(() => setBusy(false))
  }
  const restore = () => {
    setErr(''); setBusy(true)
    api.brainBackupRestore({ key: key.trim(), id: pick, mode, keep: keep && !st.has_key && key.trim() !== '' })
      .then((r) => {
        setDone(`Restored: ${r.added} added, ${r.kept} already here${r.removed ? `, ${r.removed} replaced` : ''}, ${r.edges} links. The brain as it was is saved at ${r.before}.${r.kept_key ? ' This computer now backs up with that key too.' : ''}`)
        setConfirm(false); onDone()
      }, (e: unknown) => setErr(errText(e)))
      .finally(() => setBusy(false))
  }
  return (
    <div className="grid gap-2.5 rounded-[9px] border border-border p-3" data-backup-restore>
      <p className="text-[13.5px] font-medium text-fg">Restore 2nd Brain from the cloud</p>
      <label className="grid gap-1">
        <span className="text-[12.5px] text-fg-muted">Recovery key{st.has_key ? ' (leave empty for this computer’s own)' : ''}</span>
        <input value={key} onChange={(e) => setKey(e.target.value)} spellCheck={false} autoComplete="off"
          placeholder="XXXX-XXXX-…" className="mono h-8 rounded-[7px] border border-border bg-panel px-2 text-[13.5px] text-fg" />
      </label>
      <div className="flex flex-wrap gap-2">
        <button type="button" className={btn} disabled={busy || (!key.trim() && !st.has_key)} onClick={find}>Find backups</button>
        <button type="button" className={btn} onClick={() => setOpen(false)}>Close</button>
      </div>
      {list && list.backups.length === 0 && <p className="text-[12.5px] text-fg-muted">No backups for this key.</p>}
      {list && list.backups.length > 0 && (
        <div className="grid gap-2">
          <div role="radiogroup" aria-label="Backup" className="grid gap-1">
            {list.backups.map((b) => (
              <label key={b.id} className="flex items-center gap-2 text-[13.5px] text-fg">
                <input type="radio" name="backup" checked={pick === b.id} onChange={() => setPick(b.id)} className="accent-[var(--color-accent)]" />
                {backupWhen(b.id)} <span className="text-fg-muted">{fmtBytes(b.size)}</span>
              </label>
            ))}
          </div>
          <div role="radiogroup" aria-label="How" className="grid gap-1">
            <label className="flex items-start gap-2 text-[13.5px] text-fg">
              <input type="radio" name="mode" checked={mode === 'merge'} onChange={() => setMode('merge')} className="mt-[3px] accent-[var(--color-accent)]" />
              <span>Merge: add what is missing, keep everything here</span>
            </label>
            <label className="flex items-start gap-2 text-[13.5px] text-fg">
              <input type="radio" name="mode" checked={mode === 'replace'} onChange={() => setMode('replace')} className="mt-[3px] accent-[var(--color-accent)]" />
              <span>Replace: the brain here becomes the backup (Obsidian notes stay)</span>
            </label>
          </div>
          {!st.has_key && key.trim() && (
            <label className="flex items-center gap-2 text-[13px] text-fg-muted">
              <input type="checkbox" checked={keep} onChange={(e) => setKeep(e.target.checked)} className="accent-[var(--color-accent)]" />
              Keep backing up this computer with this key
            </label>
          )}
          {confirm ? (
            <div className="grid gap-2 rounded-[7px] border border-border-strong p-2.5" data-backup-restore-confirm>
              <p className="text-[13px] text-fg">
                {mode === 'replace'
                  ? `Replace this computer's 2nd Brain with the backup of ${backupWhen(pick)}? Memories made here since are removed.`
                  : `Merge the backup of ${backupWhen(pick)} into this computer's 2nd Brain?`}{' '}
                A copy of the brain as it is now is saved on this computer first.
              </p>
              <div className="flex flex-wrap gap-2">
                <button type="button" className={primary} disabled={busy} onClick={restore}>{mode === 'replace' ? 'Replace' : 'Merge'}</button>
                <button type="button" className={btn} onClick={() => setConfirm(false)}>Cancel</button>
              </div>
            </div>
          ) : (
            <div><button type="button" className={primary} disabled={busy || !pick} onClick={() => setConfirm(true)}>Restore…</button></div>
          )}
        </div>
      )}
      {err && <p className="text-[12.5px] text-danger">{err}</p>}
      {done && <p className="text-[12.5px] text-fg-muted" data-backup-restored>{done}</p>}
    </div>
  )
}
