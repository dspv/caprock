/**
 * A Settings card's tiles (owner, 2026-12-16, translated: "big strokes,
 * pictures, little text"): one big tile per section the page draws, at the
 * top of the card's page, the sections folded below them (SettingsParts'
 * FoldByDefault). Each tile is the section's icon large in a box tinted with
 * the card's colour, its title, and one short status word where the page
 * knows one (lib/settingsTiles.ts). A click unfolds its section, scrolls to
 * it and lights it (openSettings), as any link into Settings does.
 *
 * Two columns where the page's own box is wide enough, one on a phone: a
 * container query, since in the app the box is narrower than the window.
 */
import type { CSSProperties } from 'react'
import { api, type Status } from '@/lib/api'
import type { SettingsCard } from '@/lib/router'
import type { SettingsContext } from '@/lib/settingsRegistry'
import { openSettings } from '@/lib/settingsOpen'
import { tileGroups, tileStatus } from '@/lib/settingsTiles'
import { themeRow } from '@/lib/themes'
import { useThemeMode } from '@/lib/theme'
import { useApi } from '@/lib/useApi'
import { CARD_HUE, Pill } from './SettingsHome'
import { SectionIcon, hasSectionIcon } from './SettingsIcons'

export function SettingsTiles({ card, s, ctx }: { card: SettingsCard; s: Status; ctx: SettingsContext }) {
  // The settings every section here reads anyway; asked again every few
  // seconds so a tile follows a change made in its section below. A paired
  // device may not read them: its tiles say only what the status says.
  const settings = useApi(() => (ctx.owner ? api.settings() : Promise.resolve(undefined)), [ctx.owner], { live: false, intervalMs: 5000, keepUnchanged: true })
  const { mode } = useThemeMode()
  const theme = themeRow(mode)?.name
  const groups = tileGroups(card, ctx)
  const hue = CARD_HUE[card]
  return (
    <div data-settings-keep="" data-settings-tiles={card} className="@container grid gap-4" style={{ '--tile-hue': hue } as CSSProperties}>
      {groups.map((g) => (
        <div key={g.name} data-settings-tile-group={g.name} className="grid gap-2.5">
          {g.name && <p className="px-1 text-[13px] font-semibold uppercase tracking-[0.06em] text-fg-faint">{g.name}</p>}
          <div className="grid grid-cols-1 gap-3 @[34rem]:grid-cols-2">
            {g.entries.map((e) => {
              const st = tileStatus(e.id, { s, settings: settings.data, theme })
              return (
                <button key={e.id} type="button" data-settings-tile={e.id} onClick={() => openSettings(e.id)}
                  className="group flex min-h-[84px] min-w-0 items-center gap-4 rounded-[18px] border border-border bg-panel p-4 text-left shadow-[var(--shadow-panel)] transition-[border-color,transform] duration-150 hover:-translate-y-0.5 hover:border-accent focus-visible:border-accent focus-visible:outline-none">
                  <span aria-hidden className="grid h-14 w-14 shrink-0 place-items-center rounded-[16px] bg-[color-mix(in_srgb,var(--tile-hue)_14%,transparent)] text-[var(--tile-hue)]">
                    {hasSectionIcon(e.title)
                      ? <SectionIcon title={e.title} size={28} className="text-[var(--tile-hue)]" />
                      : <span className="h-3 w-3 rounded-full bg-[var(--tile-hue)]" />}
                  </span>
                  <span className="grid min-w-0 flex-1 gap-1">
                    <span className="text-[16.5px] font-semibold leading-snug tracking-[-0.005em] text-fg break-words">{e.title}</span>
                    {st && <span data-settings-tile-status=""><Pill tone={st.tone}>{st.text}</Pill></span>}
                  </span>
                  <span aria-hidden className="shrink-0 text-[20px] leading-none text-fg-faint transition-colors group-hover:text-accent">›</span>
                </button>
              )
            })}
          </div>
        </div>
      ))}
    </div>
  )
}
