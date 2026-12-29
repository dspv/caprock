/**
 * Settings → Apps & alerts → Teams (ADR-120): shown only on a computer that joined a Caprock
 * Teams server with `caprock team join` — the Settings screen renders it only
 * when /v1/status carries `teams`, so a solo install never sees it.
 *
 * Every switch is this computer's: the server cannot widen what leaves. Each
 * switch that sends something says what, always (rule 4), and the preview
 * shows the next report as it would go.
 */
import { useState } from 'react'
import { api, errText, type TeamMemory, type TeamPatch, type TeamPreview, type TeamView } from '@/lib/api'
import { extTitle } from '@/lib/externalLinks'
import { proposalWord } from '@/lib/teamProposal'
import { useApi } from '@/lib/useApi'
import { Details, Section, Toggle } from './SettingsParts'

const SMALL = 'h-8 rounded-[7px] border border-[var(--app-hairline-strong)] px-3 text-[13px] font-medium text-fg hover:border-accent hover:text-accent disabled:opacity-50'
const DANGER = 'h-8 rounded-[7px] border border-[var(--app-hairline-strong)] px-3 text-[13px] font-medium text-fg hover:border-danger hover:text-danger disabled:opacity-50'

export const SENT_LINE =
  'Per session and hour: agent, model, tokens, cost, re-reads, loops by tool name and commit hashes, with the repository, branch, folder name and Git email, and per repository the numbers of merged pull requests, which cloud agent opened one, and the tags that hold those commits — sent to your team’s server only, never to caprock.dev. Never prompts, replies, tool input or output, commands, files or commit messages.'

function when(ms?: number): string {
  if (!ms) return 'never'
  const d = Date.now() - ms
  if (d < 120_000) return 'just now'
  if (d < 3_600_000) return `${Math.round(d / 60_000)} min ago`
  if (d < 172_800_000) return `${Math.round(d / 3_600_000)} h ago`
  return new Date(ms).toLocaleDateString()
}

function usd(n: number): string {
  return `$${n.toFixed(2)}`
}

function Preview() {
  const [p, setP] = useState<TeamPreview | null>(null)
  const [error, setError] = useState('')
  const [raw, setRaw] = useState(false)
  const load = async () => {
    setError('')
    try {
      setP(await api.teamPreview())
    } catch (e) {
      setError(errText(e))
    }
  }
  const s = p?.summary
  return (
    <div className="grid gap-2 text-[13px]" data-team-preview>
      <div>
        <button type="button" className={SMALL} onClick={() => void load()}>
          {p ? 'Look again' : 'Show what the next report sends'}
        </button>
      </div>
      {error && <p className="text-danger">{error}</p>}
      {s && (
        <>
          {s.buckets === 0 ? (
            <p className="text-fg-muted">Nothing new to send.</p>
          ) : (
            <p>
              {s.buckets} hourly {s.buckets === 1 ? 'bucket' : 'buckets'} from {s.sessions} {s.sessions === 1 ? 'session' : 'sessions'} in{' '}
              {s.repos.length} {s.repos.length === 1 ? 'repository' : 'repositories'}, {usd(s.cost_usd)} at list price
              {s.commits > 0 && `, ${s.commits} commit ${s.commits === 1 ? 'hash' : 'hashes'}`}
              {s.loops > 0 && `, ${s.loops} ${s.loops === 1 ? 'loop' : 'loops'}`}.
            </p>
          )}
          {s.repos.length > 0 && (
            <ul className="grid gap-0.5 font-mono text-[12px] text-fg-muted">
              {s.repos.map((r) => <li key={r}>{r}</li>)}
            </ul>
          )}
          {(s.skipped.personal > 0 || s.skipped.excluded > 0) && (
            <p className="text-fg-muted">
              Left out: {s.skipped.personal > 0 && `${s.skipped.personal} in folders labelled Personal`}
              {s.skipped.personal > 0 && s.skipped.excluded > 0 && ', '}
              {s.skipped.excluded > 0 && `${s.skipped.excluded} in what you excluded`}.
            </p>
          )}
          <div>
            <button type="button" className={SMALL} onClick={() => setRaw(!raw)}>
              {raw ? 'Hide the exact report' : 'Show the exact report'}
            </button>
          </div>
          {raw && (
            <pre className="max-h-80 overflow-auto rounded-[8px] border border-[var(--app-hairline)] bg-[var(--app-bg)] p-3 font-mono text-[11.5px] leading-snug">
              {JSON.stringify(p?.pages ?? [], null, 2)}
            </pre>
          )}
        </>
      )}
    </div>
  )
}

/** A teammate's live link, opened as oneself, so they can let this person type (ADR-132). */
export function OpenLiveLink() {
  const [link, setLink] = useState('')
  const [busy, setBusy] = useState(false)
  const [url, setUrl] = useState('')
  const [error, setError] = useState('')
  const ask = async () => {
    setBusy(true)
    setError('')
    try {
      setUrl((await api.teamLivePass(link.trim())).url)
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="grid gap-2 text-[13px]" data-team-live-link>
      <p><b>Open a live link</b> a teammate sent you as yourself, so they can let you suggest or type. Your team’s server is asked to confirm who you are to that link’s owner; it is sent a code made from the link, and nothing about the session.</p>
      <div className="flex gap-2">
        <input aria-label="A teammate’s live link" className="input min-w-0 flex-1" placeholder="Paste the link" value={link} onChange={(e) => { setLink(e.target.value); setUrl('') }} />
        {url
          ? <a className={`${SMALL} inline-flex items-center`} href={url} target="_blank" rel="noopener noreferrer" title={extTitle('Good for 5 minutes, once')} onClick={() => { setLink(''); setUrl('') }}>Open it</a>
          : <button type="button" className={SMALL} disabled={busy || !link.trim()} onClick={() => void ask()}>{busy ? 'Asking…' : 'Confirm who I am'}</button>}
      </div>
      {error && <p role="alert" className="text-danger">{error}</p>}
    </div>
  )
}

const KIND: Record<TeamMemory['kind'], string> = { decision: 'Decision', convention: 'Convention', finding: 'Finding' }

/** What the team decided and found out, and what this user proposed. */
export function SharedMemories({ team }: { team: string }) {
  const { data } = useApi(() => api.teamShared(), [], { live: false })
  if (!data || (data.memories.length === 0 && data.proposals.length === 0)) {
    return (
      <p className="text-[12px] text-fg-muted" data-team-memories>
        <b className="font-medium text-fg">Team memories</b>: none yet. To propose one, open a memory in 2nd Brain and press <i>Propose to {team}…</i>
      </p>
    )
  }
  return (
    <div data-team-memories>
      <Details summary={`Team memories · ${data.memories.length}${data.proposals.length > 0 ? ` · you proposed ${data.proposals.length}` : ''}`}>
        <div className="grid gap-3 text-[13px]">
          {data.memories.map((m) => (
            <div key={m.id} className="grid gap-0.5">
              <p className="font-medium [overflow-wrap:anywhere]">{m.title}</p>
              <p className="whitespace-pre-wrap text-fg-muted [overflow-wrap:anywhere]">{m.text}</p>
              <p className="text-[12px] text-fg-faint [overflow-wrap:anywhere]">{KIND[m.kind]} · {m.repos?.length ? m.repos.join(', ') : 'every repository'}</p>
            </div>
          ))}
          {data.proposals.length > 0 && (
            <ul className="grid gap-1" aria-label="What you proposed">
              {data.proposals.map((p) => <li key={p.id} className="[overflow-wrap:anywhere]">{p.title} <span className="text-fg-muted">· {proposalWord(p)}</span></li>)}
            </ul>
          )}
        </div>
      </Details>
    </div>
  )
}

export function TeamsSetting() {
  const got = useApi(() => api.team(), [], { live: false })
  const [view, setView] = useState<TeamView | null>(null)
  const [error, setError] = useState('')
  const [adding, setAdding] = useState('')
  const [leaving, setLeaving] = useState(false)
  const [left, setLeft] = useState('')
  const v = view ?? got.data
  if (left) {
    return (
      <Section id="settings-teams" title="Teams">
        <p className="text-[13px]" data-team-left>{left}</p>
      </Section>
    )
  }
  if (!v) return null
  const save = async (patch: TeamPatch) => {
    setError('')
    try {
      setView(await api.saveTeam(patch))
    } catch (e) {
      setError(errText(e))
    }
  }
  const leave = async () => {
    setError('')
    try {
      const r = await api.leaveTeam(false)
      setLeft(
        r.server_deleted
          ? `This computer left ${v.team}, and the server deleted its data. Nothing of Teams runs here now.`
          : `This computer left ${v.team}. The server could not be asked to delete its data${r.server_error ? ` (${r.server_error})` : ''}; ask your team’s admin to remove it.`,
      )
    } catch (e) {
      setError(errText(e))
    }
  }
  const addExclude = () => {
    const x = adding.trim()
    if (!x) return
    setAdding('')
    void save({ exclude: [...v.exclude, x] })
  }
  return (
    <Section id="settings-teams" title="Teams">
      <p className="text-[13px]" data-team-head>
        This computer reports to <b>{v.team}</b> at <span className="font-mono text-[12px]">{v.server}</span>. Last report: {when(v.last_sent)}.
      </p>
      {v.last_error && <p className="text-[12px] text-danger">The last report failed: {v.last_error}</p>}
      {v.person && (
        <p className="text-[12px] text-fg-muted" data-team-person>
          Your person code is <span className="font-mono">{v.person}</span>: a random code your computers share, with no name or email in it. Join another
          of yours as you with <span className="font-mono">caprock team join --same-as {v.person} {v.server}</span>, or add{' '}
          <span className="font-mono">&amp;person={v.person}</span> to your team’s join link.
        </p>
      )}
      <Toggle checked={v.report} onChange={(on) => void save({ report: on })} label="Send usage reports" hint={SENT_LINE} keep />
      <Toggle
        checked={v.hide_branch}
        onChange={(on) => void save({ hide_branch: on })}
        label="Send branch names hashed"
        hint="The server sees a code instead of the name; the same branch always gets the same code from this computer."
      />
      <Toggle
        checked={v.hide_dir}
        onChange={(on) => void save({ hide_dir: on })}
        label="Send folder names hashed"
        hint="Only the folder’s own name is ever sent, never its path; this hides that too."
      />
      <Toggle checked={v.hide_email} onChange={(on) => void save({ hide_email: on })} label="Leave my Git email out" hint="Your team’s admin then matches this computer to you by hand, or not at all." />
      <Toggle
        checked={v.receive}
        onChange={(on) => void save({ receive: on })}
        label="Take team rules and memories"
        hint={
          v.receive
            ? v.rules > 0
              ? `${v.rules} team ${v.rules === 1 ? 'rule' : 'rules'} on this computer; agents are given them at session start, in the repositories each names. caprock team rules lists them. The team’s memories they find when they search 2nd Brain.`
              : 'Agents on this computer are given your team’s rules at session start, and find its memories when they search 2nd Brain. The server has sent no rules yet.'
            : 'Off: your team’s rules and memories are not taken, and the ones taken before are removed.'
        }
        keep
      />
      <div className="grid gap-2">
        <div className="text-[13px] font-medium">Never report</div>
        {v.exclude.length === 0 && <p className="text-[12px] text-fg-muted">Nothing excluded. Folders labelled Personal are never reported.</p>}
        {v.exclude.map((e) => (
          <div key={e} className="flex items-center gap-2">
            <span className="min-w-0 flex-1 truncate font-mono text-[12px]">{e}</span>
            <button type="button" className={SMALL} onClick={() => void save({ exclude: v.exclude.filter((x) => x !== e) })}>
              Report again
            </button>
          </div>
        ))}
        <div className="flex gap-2">
          <input
            className="input mono min-w-0 flex-1"
            placeholder="https://github.com/org/repo or a folder"
            value={adding}
            onChange={(e) => setAdding(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && addExclude()}
            aria-label="Repository or folder never to report"
          />
          <button type="button" className={SMALL} disabled={!adding.trim()} onClick={addExclude}>
            Exclude
          </button>
        </div>
      </div>
      <SharedMemories team={v.team} />
      <OpenLiveLink />
      <Details summary="What the next report sends">
        <Preview />
      </Details>
      <div className="flex flex-wrap items-center gap-2">
        {leaving ? (
          <>
            <span className="text-[13px]">Leave {v.team} and ask its server to delete this computer’s data?</span>
            <button type="button" className={DANGER} onClick={() => void leave()}>
              Leave
            </button>
            <button type="button" className={SMALL} onClick={() => setLeaving(false)}>
              Cancel
            </button>
          </>
        ) : (
          <button type="button" className={DANGER} onClick={() => setLeaving(true)}>
            Leave this team…
          </button>
        )}
      </div>
      {error && <p className="text-[12px] text-danger">{error}</p>}
    </Section>
  )
}
