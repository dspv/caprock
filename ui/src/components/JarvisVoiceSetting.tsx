/**
 * Settings → How Jarvis speaks to you (ADR-128): the language Jarvis writes
 * in, the informal or formal "you", and the grammatical gender it addresses
 * you in. Until it is set, Jarvis infers it on this computer from the
 * prompts you typed yourself — the script most are written in, and for
 * Russian the endings you use of yourself after "I" — and nothing leaves it.
 * The labels name each language in its own words where it matters.
 */
import { useState } from 'react'
import { api, errText, type JarvisVoice, type JarvisVoiceView } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { Choice, Section } from './SettingsParts'

/** "Russian" in Russian, from escapes: the repository holds no Cyrillic (rule 5). */
const RUSSIAN_NATIVE = '\u0420\u0443\u0441\u0441\u043a\u0438\u0439'

export function JarvisVoiceSetting() {
  const st = useApi<JarvisVoiceView>(() => api.jarvisVoice(), [], { live: false })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const v = st.data
  const save = async (next: JarvisVoice | { inferred: true }) => {
    setBusy(true); setError('')
    try { await api.setJarvisVoice(next); st.refresh?.() } catch (e) { setError(errText(e)) } finally { setBusy(false) }
  }
  const set = (patch: Partial<JarvisVoice>) => { if (v) void save({ ...v.voice, ...patch }) }
  const inf = v?.inferred
  return (
    <Section id="jarvis-voice" title="How Jarvis speaks to you">
      <p className="text-[12px] leading-relaxed text-fg-muted">
        The language Jarvis writes in, and how it addresses you. Until you choose, it is read on this computer from the prompts you typed yourself; nothing is sent anywhere.
      </p>
      {v && (
        <div className={`grid gap-2 ${busy ? 'opacity-60' : ''}`}>
          <Choice label="Language" value={v.voice.lang} onChange={(lang) => set({ lang })}
            options={[{ value: 'en', label: 'English' }, { value: 'ru', label: `Russian · ${RUSSIAN_NATIVE}` }]} />
          <Choice label="You" value={v.voice.formal ? 'formal' : 'informal'} onChange={(r) => set({ formal: r === 'formal' })}
            options={[{ value: 'informal', label: 'Informal' }, { value: 'formal', label: 'Formal' }]} />
          <Choice label="Address me as" value={v.voice.gender} onChange={(gender) => set({ gender })}
            options={[{ value: 'm', label: 'Masculine' }, { value: 'f', label: 'Feminine' }, { value: 'n', label: 'Neutral' }]} />
          <p data-jarvis-voice-source className="text-[12px] text-fg-muted">
            {v.set ? (
              <>Chosen by you. <button type="button" onClick={() => void save({ inferred: true })} className="text-accent hover:underline">Go back to what your prompts say</button></>
            ) : inf && inf.prompts > 0 ? (
              <>Inferred from {inf.prompts} of your prompts: {inf.lang === 'ru' ? 'Russian' : 'English'} ({Math.round(inf.lang_confidence * 100)}%), {inf.gender === 'n' ? `no clear gender (${inf.gender_evidence} forms)` : `${inf.gender === 'm' ? 'masculine' : 'feminine'} (${Math.round(inf.gender_confidence * 100)}% of ${inf.gender_evidence} forms)`}.</>
            ) : 'No prompts of yours yet: English, neutral.'}
          </p>
        </div>
      )}
      {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
    </Section>
  )
}
