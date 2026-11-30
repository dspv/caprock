/**
 * The backup line (ADR-119) on the 2nd Brain screen's header: *2nd Brain
 * Cloud…* without the subscription, *Back up…* while it is off, *Backed up
 * 2 h ago* while it is on — one quiet link to Settings → 2nd Brain, at the
 * backup (#/settings/brain). It lived on the sidebar's card until 2026-11-30,
 * where it was cut off by the row under it (owner, translated: "look how
 * crooked this renders"); the card now says only how many memories there
 * are. Read when the screen opens and again when the count of memories
 * changes (a change is what a backup follows); no poll. Nothing while the
 * status is unknown, or from a daemon without it.
 */
import { useEffect, useState } from 'react'
import { api, type BrainBackupStatus } from '@/lib/api'
import { brainBackupLine } from '@/lib/brain'
import { href } from '@/lib/router'

export function BrainBackupLine({ now, count }: { now: number; count: number }) {
  const [st, setSt] = useState<BrainBackupStatus | null>(null)
  useEffect(() => {
    let live = true
    Promise.resolve()
      .then(() => api.brainBackup())
      .then((v) => { if (live) setSt(v) }, () => { /* an older daemon: no line */ })
    return () => { live = false }
  }, [count])
  if (!st) return null
  const line = brainBackupLine(st, now)
  const tone = line.tone === 'warn' ? 'text-warn' : line.tone === 'ok' ? 'text-fg-muted' : 'text-fg-faint'
  return (
    <p className="text-[12px]" data-brain-backup-line={st.on && (!st.cloud || st.cloud.active) ? 'on' : 'off'}>
      <a
        href={href({ name: 'settings', section: 'brain' })}
        title={st.cloud && !st.cloud.active
          ? '2nd Brain Cloud: daily encrypted copies and sync between your computers. Open its settings'
          : st.on ? 'Encrypted cloud backup of 2nd Brain: open its settings' : 'Back up 2nd Brain to the cloud, encrypted: open its settings'}
        className={`hover:text-fg hover:underline ${tone}`}
      >
        {line.text}
      </a>
    </p>
  )
}
