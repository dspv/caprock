/**
 * A Settings card's page as tiles (owner, 2026-12-16, translated: "big
 * strokes, pictures, little text"). Each section on the page is drawn as its
 * own big tile — SettingsParts' Section under FoldByDefault — and opens in
 * place, under that tile; there is no second list of the same titles.
 *
 * This is the frame around them: the card's colour for the tiles' icon boxes,
 * the status word each tile shows (lib/settingsTiles.ts, from what the page
 * already reads), and a grid of two columns where the page's own box is wide
 * enough and one on a phone. While any section in a run is open, that run is
 * one column (tokens.css § Settings tiles), so the open one reads full width
 * under its own title and nothing jumps beside it.
 */
import { useCallback, type CSSProperties, type ReactNode } from 'react'
import { api, type Status } from '@/lib/api'
import type { SettingsCard } from '@/lib/router'
import type { SettingsContext } from '@/lib/settingsRegistry'
import { tileStatus } from '@/lib/settingsTiles'
import { themeRow } from '@/lib/themes'
import { useThemeMode } from '@/lib/theme'
import { useApi } from '@/lib/useApi'
import { CARD_HUE } from './SettingsHome'
import { FoldByDefault, TileStatusContext } from './SettingsParts'

export function SettingsTiles({ card, s, ctx, children }: { card: SettingsCard; s: Status; ctx: SettingsContext; children: ReactNode }) {
  // The settings every section here reads anyway; asked again every few
  // seconds so a tile follows a change made in its section. A paired device
  // may not read them: its tiles say only what the status says.
  const settings = useApi(() => (ctx.owner ? api.settings() : Promise.resolve(undefined)), [ctx.owner], { live: false, intervalMs: 5000, keepUnchanged: true })
  const { mode } = useThemeMode()
  const theme = themeRow(mode)?.name
  const data = settings.data
  const statusOf = useCallback((id: string) => tileStatus(id, { s, settings: data, theme }), [s, data, theme])
  return (
    <FoldByDefault.Provider value={true}>
      <TileStatusContext.Provider value={statusOf}>
        <div data-settings-tiles={card} className="grid gap-4" style={{ '--tile-hue': CARD_HUE[card] } as CSSProperties}>
          {children}
        </div>
      </TileStatusContext.Provider>
    </FoldByDefault.Provider>
  )
}

/** One run of tiles: a card's sections, or one of Agents' three groups. */
export function TileGrid({ children }: { children: ReactNode }) {
  return <div data-settings-tile-grid="">{children}</div>
}
