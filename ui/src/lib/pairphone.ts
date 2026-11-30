/**
 * *Pair your phone with this computer too* (OQ-33, .ai/26-server.md P3): a
 * linked computer's phone code, asked from this one through the end-to-end
 * link (`/v1/m/<id>/v1/pair/phones…`, internal/api/pairphone.go). The code
 * is an ordinary phone code with a phone's role; the computer refuses it to
 * anything but a computer the owner allowed there.
 */
import { ApiError, type PairedDevice, type RemoteState } from './api'
import { machineBase } from './machinepage'

/** `GET /v1/pair/phones` there: its phones, and the phone code still live. */
export interface PhonesThere {
  devices: PairedDevice[]
  code?: string
  code_role?: PairedDevice['role']
  expires_in_sec?: number
  /** Its access from anywhere; `link` carries the live code: the QR. */
  remote?: RemoteState
}

/** `POST /v1/pair/phones/code` there. */
export interface PhoneCodeThere {
  code: string
  role: PairedDevice['role']
  expires_in_sec: number
  remote: RemoteState
}

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const write = !!init?.method && init.method !== 'GET'
  const res = await fetch(path, { ...init, headers: { Accept: 'application/json', ...(write ? { 'Content-Type': 'application/json' } : {}) } })
  if (!res.ok) {
    let body: unknown
    try { body = await res.json() } catch { /* not JSON */ }
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, body)
  }
  return (await res.json()) as T
}

export const pairPhoneApi = {
  /** Its phones, and a live phone code. */
  phones: (id: string) => call<PhonesThere>(`${machineBase(id)}/v1/pair/phones`).then((r) => ({ ...r, devices: r.devices ?? [] })),
  /** A new phone code there, with the role the tick says. */
  code: (id: string, role: PairedDevice['role']) =>
    call<PhoneCodeThere>(`${machineBase(id)}/v1/pair/phones/code`, { method: 'POST', body: JSON.stringify({ role }) }),
  /** Cancel: the code stops working there, not just on this screen. */
  cancel: (id: string) => call<{ cleared: boolean }>(`${machineBase(id)}/v1/pair/phones/code`, { method: 'DELETE', body: '{}' }),
}

/** A Caprock there from before this route: 404 (or 405). */
export function tooOld(e: unknown): boolean {
  return e instanceof ApiError && (e.status === 404 || e.status === 405)
}

/** What a failed ask means, for a person. */
export function pairPhoneError(e: unknown, name: string): string {
  if (tooOld(e)) return `${name} runs a Caprock from before this: update Caprock there first.`
  if (e instanceof ApiError) {
    const msg = (e.body as { error?: string } | undefined)?.error ?? e.message
    if (e.status === 503 || e.status === 504) return `${name} did not answer: is it online, with Caprock running?`
    return `${name} said: ${msg}`
  }
  return e instanceof Error ? e.message : String(e)
}
