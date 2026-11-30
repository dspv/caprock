/**
 * Private modules in the app sidebar (ADR-076): one small square button per
 * installed module the admin key opens, in the footer's bottom row beside
 * Settings (and in the folded footer's row of icons) — its initial on an
 * accent tile, its name and key in the tooltip (*Ops · ⇧⌘1*, spelled for
 * this OS by `keys()`; on a Mac the third to fifth name macOS's screenshot
 * keys instead, appkeys macTakenModuleKey). Without a key there are none and
 * nothing is drawn.
 *
 * Until 2026-11-30 each module was a full-width row of its own under 2nd
 * Brain, and the brain card's lines ran onto it (owner, 2026-11-30,
 * translated: "look how crooked this renders … Ops should move somewhere").
 *
 * What waits on the owner in a module (PUT /v1/x/<id>/attention, amended
 * 2026-10-22: "inside the Ops chip, a microscopic informer, and from there I
 * can jump in. Nothing more.") is a small warn badge with the count on the
 * button's corner, and the count in its tooltip. With items named, a click
 * opens a small menu above the button — *Open Ops*, then the items (up to
 * eight), each opening the module at its own route; with none named, the
 * click opens the module as always.
 */
import { useState } from 'react'
import { useRoute, href } from '@/lib/router'
import { useModules } from '@/lib/modules'
import { keys, macTakenModuleKey, moduleKey } from '@/lib/appkeys'
import { isMacPlatform } from '@/lib/appmode'
import type { ModuleAttention, ModuleInfo } from '@/lib/api'
import { MenuBox, MenuItem, MenuSeparator, type MenuAt } from './RowMenu'

/** What waits in a module now: its attention while the count is above 0 and the report is under a day old. */
export function waiting(m: ModuleInfo, now = Date.now()): ModuleAttention | undefined {
  const a = m.attention
  return a && a.count > 0 && now - a.updated_at <= 24 * 3600_000 ? a : undefined
}

/** The module's key as this OS spells it, or '' when there is none to press (macOS takes ⇧⌘3–5). */
export function moduleKeyLabel(index: number, isMac = isMacPlatform()): string {
  const mac = moduleKey(index)
  return mac && !macTakenModuleKey(index, isMac) ? keys(mac, isMac) : ''
}

/** The button's tooltip: *Ops · ⇧⌘1*, and what waits in it. */
export function moduleTitle(m: ModuleInfo, index: number, a?: ModuleAttention, isMac = isMacPlatform()): string {
  const mac = moduleKey(index)
  const label = moduleKeyLabel(index, isMac)
  const key = label ? ` · ${label}` : mac ? ` (${mac} is taken by macOS screenshots; it opens this when those shortcuts are off in System Settings → Keyboard → Keyboard Shortcuts)` : ''
  return `${m.name}${key}${a ? ` · ${a.count} waiting` : ''}`
}

/** The installed modules and which one is in front, for the footer. */
export function useModuleList(dashboardActive: boolean): { mods: ModuleInfo[]; activeId?: string } {
  const mods = useModules()
  const route = useRoute()
  return { mods, activeId: dashboardActive && route.name === 'module' ? route.id : undefined }
}

/** One module's square button. `className` sizes it: 32px in the open footer, a column in the folded one. */
export function ModuleButton({ m, index, active, onOpen, className }: { m: ModuleInfo; index: number; active: boolean; onOpen: (hash: string) => void; className: string }) {
  const a = waiting(m)
  const [menu, setMenu] = useState<MenuAt | null>(null)
  const label = moduleKeyLabel(index)
  const title = moduleTitle(m, index, a)
  const open = () => onOpen(`#/x/${m.id}`)
  return (
    <>
      <button
        type="button"
        data-module-button={m.id}
        aria-current={active ? 'true' : undefined}
        aria-label={a ? `${m.name}, ${a.count} waiting` : m.name}
        aria-haspopup={a && a.items.length > 0 ? 'menu' : undefined}
        aria-keyshortcuts={label ? (isMacPlatform() ? `Shift+Meta+${index + 1}` : `Control+Alt+Shift+${index + 1}`) : undefined}
        title={title}
        onClick={(e) => {
          if (a && a.items.length > 0) {
            const r = e.currentTarget.getBoundingClientRect()
            setMenu({ x: r.left, y: r.top - 4 })
          } else open()
        }}
        className={`app-row relative ${className}`}
      >
        <span aria-hidden className="flex h-[16px] w-[16px] shrink-0 items-center justify-center rounded-[4px] bg-accent text-[10px] font-semibold uppercase text-panel">{m.name.slice(0, 1)}</span>
        {a && (
          <span aria-hidden data-module-attention className="num absolute -right-[3px] -top-[3px] flex h-[14px] min-w-[14px] items-center justify-center rounded-full bg-warn px-[3px] text-[9.5px] font-semibold leading-none text-panel">
            {a.count > 99 ? '99+' : a.count}
          </span>
        )}
      </button>
      {menu && a && (
        <MenuBox at={menu} label={`${a.count} waiting in ${m.name}`} width={240} onClose={() => setMenu(null)}>
          <MenuItem icon={<Initial name={m.name} />} label={`Open ${m.name}`} hint={label || undefined} onClick={() => { setMenu(null); open() }} />
          <MenuSeparator />
          {a.items.slice(0, 8).map((it, i) => (
            <MenuItem key={i} icon={<span aria-hidden className="block h-[5px] w-[5px] rounded-full bg-warn" />} label={it.label}
              onClick={() => { setMenu(null); onOpen(href({ name: 'module', id: m.id, to: it.href })) }} />
          ))}
        </MenuBox>
      )}
    </>
  )
}

function Initial({ name }: { name: string }) {
  return <span aria-hidden className="flex h-[14px] w-[14px] items-center justify-center rounded-[3px] bg-accent text-[9px] font-semibold uppercase text-panel">{name.slice(0, 1)}</span>
}
