/**
 * To-dos from Omi (ADR-128, amended 2026-12-18): the action items Omi heard,
 * as Omi has them now, in one folded line on the 2nd Brain screen. Read only:
 * ticking one off is done in Omi. They are not memories and agents do not
 * see them. Nothing is drawn while there are none.
 *
 * *Make a GitHub issue* opens a small form: which repository, the title and
 * the text, all editable. Only *Create the issue* sends, and exactly what the
 * form shows; the to-do then carries a link to the issue, and makes no second.
 */
import { useCallback, useEffect, useState } from 'react'
import { api, errText, type OmiTask } from '@/lib/api'
import { useBrainFrames } from '@/lib/brain'
import { extTitle } from '@/lib/externalLinks'
import { fmtAgo } from '@/lib/format'
import { githubRepoOf } from '@/lib/fromGitHub'
import { projectsApi } from '@/lib/projects'

/** How many rows show at first, and are added per *Show more*. */
const PAGE = 20
/** GitHub's limit on an issue's title. */
const TITLE_MAX = 256
const QUIET = 'rounded-[6px] border border-border px-2 py-0.5 text-[12px] text-fg-muted hover:text-fg disabled:opacity-50'

export function OmiTasks({ now }: { now: number }) {
  const [tasks, setTasks] = useState<OmiTask[]>([])
  const [done, setDone] = useState(false)
  const [shown, setShown] = useState(PAGE)
  const [making, setMaking] = useState<number | undefined>()
  const load = useCallback(() => { api.omiTasks().then((r) => setTasks(r.tasks), () => { /* keep what is shown */ }) }, [])
  useEffect(load, [load])
  useBrainFrames((f) => { if (!f || (f.op as string) === 'omi') load() })
  if (tasks.length === 0) return null
  const open = tasks.filter((t) => !t.completed)
  const list = done ? tasks : open
  return (
    <details className="min-w-0 rounded-[12px] border border-border bg-panel px-4 py-3" data-omi-tasks>
      <summary className="cursor-pointer text-[14px] font-semibold text-fg">
        To-dos from Omi <span className="font-normal text-fg-muted">· {open.length.toLocaleString()} open</span>
      </summary>
      <div className="mt-2 grid min-w-0 grid-cols-1 gap-1">
        <ul className="grid min-w-0 grid-cols-1" aria-label="To-dos from Omi">
          {list.slice(0, shown).map((t) => (
            <li key={t.id} className="grid min-w-0 gap-2 border-t border-border py-2 first:border-t-0" data-omi-task={t.id}>
              <div className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1">
                <p className={`min-w-0 flex-1 basis-[220px] text-[13.5px] [overflow-wrap:anywhere] ${t.completed ? 'text-fg-muted line-through' : 'text-fg'}`}>{t.description}</p>
                <span className="shrink-0 text-[11.5px] text-fg-muted">
                  {t.completed ? 'done' : t.due_at ? `due ${new Date(t.due_at).toLocaleDateString()}` : t.created_at ? fmtAgo(t.created_at, now) : ''}
                </span>
                {t.issue
                  ? <a className="link shrink-0 text-[12px]" href={t.issue.url} target="_blank" rel="noreferrer" title={extTitle()}>{t.issue.repo} #{t.issue.number}</a>
                  : !t.completed && making !== t.id && <button type="button" className={QUIET} onClick={() => setMaking(t.id)}>Make a GitHub issue</button>}
              </div>
              {making === t.id && !t.issue && (
                <IssueForm task={t} onClose={() => setMaking(undefined)}
                  onMade={(m) => { setTasks((l) => l.map((x) => (x.id === m.id ? m : x))); setMaking(undefined) }} />
              )}
            </li>
          ))}
        </ul>
        {list.length === 0 && <p className="text-[13px] text-fg-muted">Nothing open.</p>}
        <div className="flex flex-wrap items-center gap-2">
          {list.length > shown && <button type="button" className={QUIET} onClick={() => setShown((n) => n + PAGE)}>Show {Math.min(PAGE, list.length - shown)} more</button>}
          {open.length < tasks.length && <button type="button" className={QUIET} onClick={() => setDone((d) => !d)}>{done ? 'Hide done' : `Show ${tasks.length - open.length} done`}</button>}
          <span className="text-[12px] text-fg-muted">Read from Omi; tick them off there.</span>
        </div>
      </div>
    </details>
  )
}

function IssueForm({ task, onClose, onMade }: { task: OmiTask; onClose: () => void; onMade: (t: OmiTask) => void }) {
  const [repos, setRepos] = useState<{ id: string; repo: string }[] | undefined>()
  const [project, setProject] = useState('')
  const [title, setTitle] = useState(() => [...task.description].slice(0, TITLE_MAX).join(''))
  // A to-do longer than a title is given whole as the text.
  const [body, setBody] = useState(() => ([...task.description].length > TITLE_MAX ? task.description : ''))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => {
    let live = true
    projectsApi.list().then((all) => {
      if (!live) return
      const seen = new Set<string>()
      setRepos(all.flatMap((p) => {
        const repo = githubRepoOf(p.remote_url)
        if (!repo || seen.has(repo)) return []
        seen.add(repo)
        return [{ id: p.id, repo }]
      }))
    }, (e: unknown) => { if (live) { setRepos([]); setError(errText(e)) } })
    return () => { live = false }
  }, [])
  const repo = repos?.find((r) => r.id === project)?.repo
  const create = async () => {
    setBusy(true)
    setError('')
    try {
      onMade(await api.omiTaskIssue(task.id, { project_id: Number(project), title, body }))
    } catch (e) {
      setError(errText(e))
      setBusy(false)
    }
  }
  return (
    <form className="grid gap-2 rounded-[8px] border border-border p-3" onSubmit={(e) => { e.preventDefault(); void create() }} data-omi-issue-form>
      {repos?.length === 0 && !error ? (
        <p className="text-[13px] text-fg-muted">None of your projects in Caprock has a repository on GitHub.</p>
      ) : (
        // No repository is picked for the user: the issue may be public.
        <select className="input w-full" value={project} onChange={(e) => setProject(e.target.value)} aria-label="Repository">
          <option value="">{repos ? 'Choose a repository…' : 'Loading…'}</option>
          {repos?.map((r) => <option key={r.id} value={r.id}>{r.repo}</option>)}
        </select>
      )}
      <input className="input w-full" value={title} maxLength={TITLE_MAX} onChange={(e) => setTitle(e.target.value)} aria-label="Issue title" />
      <textarea className="input min-h-[64px] w-full resize-y text-[13px]" value={body} onChange={(e) => setBody(e.target.value)} placeholder="Text (optional)" aria-label="Issue text" />
      <p className="text-[12px] text-fg-muted">This title and text go to {repo ? `github.com/${repo}` : 'the repository you choose'} as your issue, seen by everyone who can see the repository. Nothing else is sent.</p>
      {error && <p role="alert" className="text-[12.5px] text-danger [overflow-wrap:anywhere]">{error}</p>}
      <div className="flex gap-2">
        <button type="submit" disabled={busy || !repo || !title.trim()} className="rounded-[6px] bg-accent px-2.5 py-1 text-[12.5px] font-medium text-panel disabled:opacity-50">{busy ? 'Creating…' : 'Create the issue'}</button>
        <button type="button" className={QUIET} onClick={onClose}>Cancel</button>
      </div>
    </form>
  )
}
