/**
 * Settings → Devices → Servers (ADR-108 amended 2026-12-16): machines the user brings —
 * a VM, a rented server, a box over SSH — and ready servers from Caprock
 * (ADR-114), apart from the user's own computers (owner, translated: "I'd
 * separate Computers and Servers").
 *
 * - **The servers**, one large row each, as Computers draws them
 *   (`ComputerRow`): the computers this one reaches listed as servers (`server`
 *   in `GET /v1/machines`: joined with a server's key, or moved here with
 *   *Move to Servers*), then each ready server order on its way
 *   (`ServerOrderRows`).
 * - **Get a ready server** (ReadyServer.tsx) and **New server**
 *   (NewServer.tsx, with *I already have a server* over SSH), unchanged.
 */
import { useEffect, useState } from 'react'
import { orderApi, preparing } from '@/lib/machines'
import { useApi } from '@/lib/useApi'
import { useNow } from '@/lib/useNow'
import { SERVERS_SECTION } from './Pairing'
import { Section } from './SettingsParts'
import { ComputerRow, useServerMachines } from './Computers'
import { NewServer } from './NewServer'
import { ReadyServer, ServerOrderRows, orderRows, orderStops, useOrdersEvent } from './ReadyServer'

export function Servers() {
  const now = useNow(30_000)
  const { servers, refresh } = useServerMachines()
  // Ready servers bought here (ADR-114): read every few seconds while one is
  // on its way, so its row moves on and the server shows the moment it joins.
  const [ordering, setOrdering] = useState(false)
  const orders = useApi(() => orderApi.list(), [], { live: false, intervalMs: ordering ? 4000 : 60_000 })
  const list = orders.data?.orders ?? []
  const anyPreparing = list.some(preparing)
  useEffect(() => { setOrdering(anyPreparing) }, [anyPreparing])
  const refreshOrders = orders.refresh
  useOrdersEvent(refreshOrders)
  const joinedCount = list.filter((o) => o.status === 'joined').length
  useEffect(() => { if (joinedCount > 0) refresh() }, [joinedCount, refresh])
  const rows = orderRows(list).length

  return (
    <Section id={SERVERS_SECTION} title="Servers" aside={servers.length > 0 ? <span className="num text-[12px] text-fg-faint">{servers.length}</span> : undefined}>
      <div className="grid min-w-0 gap-4 text-[13px]" data-servers>
        {servers.length + rows > 0
          ? (
            <ul className="grid min-w-0 gap-2" data-server-list>
              {servers.map((m) => <ComputerRow key={m.id} m={m} now={now} onChanged={refresh} stops={orderStops(list, m.id)} />)}
              <ServerOrderRows orders={list} onChanged={() => { refreshOrders(); refresh() }} />
            </ul>
          )
          : <span className="text-[13.5px] text-fg-muted" data-servers-none>Run agents on a server: one from Caprock, or your own.</span>}
        <div className="grid min-w-0 gap-3" data-server-actions>
          {orders.data && orders.data.sizes.length > 0 && <ReadyServer sizes={orders.data.sizes} onOrdered={() => { setOrdering(true); refreshOrders() }} />}
          <NewServer />
        </div>
      </div>
    </Section>
  )
}
