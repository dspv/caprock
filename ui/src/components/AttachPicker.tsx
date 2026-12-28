import { useEffect, useRef, useState, type ReactNode } from 'react'
import { ATTACH_ACCEPT, FILES_ACCEPT, PHOTOS_ACCEPT } from '@/lib/attach'
import { machinePageId } from '@/lib/machinepage'
import { touchScreen } from '@/lib/phone'

/**
 * The attach button and its pickers, one for every place a phone attaches
 * (the phone's New chat and Save, the chat's Attach on the phone page and on
 * the Full dashboard).
 *
 * On a touch screen a tap opens a menu, *Photos* and *Files*, each
 * its own `<input type=file>`: Photos takes `image/*`, which iOS answers with
 * Photo Library and Take Photo; Files takes the document extensions alone,
 * and with no image type in it iOS skips its media sheet and opens the Files
 * browser. One input with both (until 2026-11-06) left every choice to iOS's
 * own sheet ("Photo Library", "Take Photo or Video", "Choose File"), where
 * the owner could not find the gallery and his files (owner, 2026-11-06).
 *
 * Above them, set off by a thin line, **Take photo** opens the camera straight
 * away (a third input, `capture`): through Photos it was two taps, Photos and
 * then iOS's Take Photo (owner, 2026-12-24, translated: "make Take photo its
 * own item, not emphasised but set apart, maybe with a divider").
 *
 * With a mouse the button opens the one picker that takes everything the
 * daemon keeps (ATTACH_ACCEPT): a desktop file dialog already shows both. In
 * another computer's session it takes any file: what the daemon there does not
 * keep goes into the session's folder (ChatView attachPhotos).
 */
export function AttachPicker({ onFiles, disabled, className, label = 'Attach a photo or file', title, testId, up = false, children }: {
  onFiles: (files: File[]) => void
  disabled?: boolean
  /** The button's classes: each place keeps its own look. */
  className: string
  label?: string
  title?: string
  /** The files input's test id; the photos input's is `${testId}-photos`. */
  testId: string
  /** Open the menu above the button (a bar at the bottom of the screen). */
  up?: boolean
  children: ReactNode
}) {
  const [menu, setMenu] = useState(false)
  // Read at the tap, not at render: a tablet with a keyboard case can switch.
  const [touch, setTouch] = useState(touchScreen)
  const pick = useAttachInputs(onFiles, testId, touch)

  useEffect(() => {
    if (!menu) return
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setMenu(false) }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [menu])

  const open = (which: AttachSource) => {
    setMenu(false)
    pick.open(which)
  }
  const tap = () => {
    const t = touchScreen()
    setTouch(t)
    if (t) setMenu((m) => !m)
    else pick.open('files')
  }

  return (
    <span className="relative inline-flex shrink-0">
      <button
        type="button"
        disabled={disabled}
        onClick={tap}
        aria-label={label}
        aria-haspopup={touch ? 'menu' : undefined}
        aria-expanded={touch ? menu : undefined}
        title={title}
        className={className}
      >
        {children}
      </button>
      {pick.inputs}
      {menu && (
        <>
          <div className="fixed inset-0 z-40" aria-hidden onClick={() => setMenu(false)} />
          <div
            role="menu"
            aria-label="Attach from"
            className={`absolute left-0 z-50 w-56 rounded-md border border-border-strong bg-panel py-1 shadow-lg ${up ? 'bottom-full mb-2' : 'top-full mt-2'}`}
          >
            <AttachMenuItems onPick={open} />
          </div>
        </>
      )}
    </span>
  )
}

/**
 * The two pickers as hidden inputs, for a menu of one's own (the phone
 * chat's **+**, components/TerminalKeys): `open('photos')` takes `image/*`,
 * which iOS answers with Photo Library and Take Photo; `open('files')` the
 * documents (everything the daemon keeps, with a mouse). The click on the
 * input stays inside the tap that chose it, which is what lets iOS open its
 * picker at all. `inputs` goes into the tree.
 */
export function useAttachInputs(onFiles: (files: File[]) => void, testId: string, touch: boolean = touchScreen()): { open: (which: AttachSource) => void; inputs: ReactNode } {
  const files = useRef<HTMLInputElement>(null)
  const photos = useRef<HTMLInputElement>(null)
  const camera = useRef<HTMLInputElement>(null)
  const picked = (el: HTMLInputElement) => {
    const list = [...(el.files ?? [])]
    el.value = ''
    if (list.length > 0) onFiles(list)
  }
  return {
    open: (which) => (which === 'photos' ? photos : which === 'camera' ? camera : files).current?.click(),
    inputs: (
      <>
        {/* Take photo: `capture` makes iOS and Android open the camera and nothing else. */}
        <input
          ref={camera}
          type="file"
          accept={PHOTOS_ACCEPT}
          capture="environment"
          hidden
          aria-hidden="true"
          tabIndex={-1}
          data-testid={`${testId}-camera`}
          onChange={(e) => picked(e.currentTarget)}
        />
        <input
          ref={photos}
          type="file"
          accept={PHOTOS_ACCEPT}
          multiple
          hidden
          aria-hidden="true"
          tabIndex={-1}
          data-testid={`${testId}-photos`}
          onChange={(e) => picked(e.currentTarget)}
        />
        {/* No `capture` on these two: with it iOS opens the camera and nothing else. */}
        <input
          ref={files}
          type="file"
          accept={touch ? FILES_ACCEPT : machinePageId() ? undefined : ATTACH_ACCEPT}
          multiple
          hidden
          aria-hidden="true"
          tabIndex={-1}
          data-testid={testId}
          onChange={(e) => picked(e.currentTarget)}
        />
      </>
    ),
  }
}

/** Which picker: the photo library, the camera, or files. */
export type AttachSource = 'photos' | 'camera' | 'files'

/** *Take photo*, a thin line, then *Photos* and *Files*, as menu items. */
export function AttachMenuItems({ onPick }: { onPick: (which: AttachSource) => void }) {
  return (
    <>
      <MenuItem onClick={() => onPick('camera')} icon={<CameraIcon />} title="Take photo" note="Camera" />
      <div role="separator" aria-hidden className="mx-3 my-1 h-px bg-border" />
      <MenuItem onClick={() => onPick('photos')} icon={<PhotoIcon />} title="Photos" note="Photo library" />
      <MenuItem onClick={() => onPick('files')} icon={<DocIcon />} title="Files" note="PDF, text, office, code" />
    </>
  )
}

export function MenuItem({ onClick, icon, title, note }: { onClick: () => void; icon: ReactNode; title: string; note: string }) {
  return (
    <button type="button" role="menuitem" onClick={onClick} className="flex min-h-[48px] w-full items-center gap-3 px-3 py-2 text-left hover:bg-panel-2">
      {icon}
      <span className="grid">
        <span className="text-[15px] text-fg">{title}</span>
        <span className="text-[12.5px] text-fg-muted">{note}</span>
      </span>
    </button>
  )
}

const ICON = { width: 22, height: 22, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 1.8, strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const, 'aria-hidden': true }

function PhotoIcon() {
  return <svg {...ICON} className="shrink-0 text-fg-muted"><rect x="3" y="5" width="18" height="14" rx="2" /><circle cx="9" cy="10" r="1.6" /><path d="M21 16l-5-5-8 8" /></svg>
}

function CameraIcon() {
  return <svg {...ICON} className="shrink-0 text-fg-muted"><path d="M4 8h3l2-3h6l2 3h3v11H4z" /><circle cx="12" cy="13" r="3.4" /></svg>
}

function DocIcon() {
  return <svg {...ICON} className="shrink-0 text-fg-muted"><path d="M6 3h8l4 4v14H6z" /><path d="M14 3v4h4M9 12h6M9 16h4" /></svg>
}
