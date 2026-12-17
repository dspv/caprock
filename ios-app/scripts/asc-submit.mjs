#!/usr/bin/env node
// Sends an uploaded build to App Review through the App Store Connect API, so
// a release needs no sign-in to App Store Connect (owner, 2026-12-17; ADR-083
// amended). ios-release.yml runs it after the upload; README § Release.
//
// Steps, each skipped when already done, so a second run picks up where the
// first stopped:
//   1. wait until the build has processed (VALID);
//   2. export compliance, as answered by hand on earlier builds (README §
//      Export compliance): the app's newest approved encryption declaration,
//      or, with none, the newest answered build's usesNonExemptEncryption; a
//      build already answered is left alone;
//   3. find or create the App Store version MARKETING_VERSION;
//   4. choose the build for it;
//   5. fill an empty "What's New" in each of its languages with WHATS_NEW;
//   6. unless SUBMIT=prepare, add the version to a review submission and
//      submit it.
//
// SUBMIT=check does none of it: it says whether another version is with
// Apple (in review, waiting for it, approved and not yet out) or rejected or
// unsent and waiting for a person, when a new one cannot be created and
// building would be wasted. It writes busy=yes|no
// to $GITHUB_OUTPUT and needs no BUILD_NUMBER or WHATS_NEW.
//
// Env: APPSTORE_API_KEY_ID, APPSTORE_API_ISSUER_ID, APPSTORE_API_KEY_P8 (the
// .p8 text or its base64), MARKETING_VERSION, BUILD_NUMBER, WHATS_NEW;
// optional BUNDLE_ID (dev.caprock.ios), SUBMIT (review | prepare),
// WAIT_MINUTES (60). Node 22, no packages.
import { createPrivateKey, sign } from 'node:crypto'
import { appendFileSync } from 'node:fs'

const API = 'https://api.appstoreconnect.apple.com'
const env = (k, d) => {
  const v = process.env[k]?.trim()
  if (v) return v
  if (d !== undefined) return d
  die(`${k} is not set`)
}
function die(msg) {
  console.error(`asc-submit: ${msg}`)
  process.exit(1)
}
const fail = (msg) => {
  throw new Error(msg)
}
const log = (msg) => console.log(`asc-submit: ${msg}`)
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

const KEY_ID = env('APPSTORE_API_KEY_ID')
const ISSUER = env('APPSTORE_API_ISSUER_ID')
const P8RAW = env('APPSTORE_API_KEY_P8')
const VERSION = env('MARKETING_VERSION')
const SUBMIT = env('SUBMIT', 'review')
if (!['review', 'prepare', 'check'].includes(SUBMIT)) die(`SUBMIT must be review, prepare or check, not ${SUBMIT}`)
const BUILD = SUBMIT === 'check' ? '' : env('BUILD_NUMBER')
const WHATS_NEW = SUBMIT === 'check' ? '' : env('WHATS_NEW')
const BUNDLE = env('BUNDLE_ID', 'dev.caprock.ios')
const WAIT_MIN = Number(env('WAIT_MINUTES', '60'))
if (WHATS_NEW.length > 4000) die("WHATS_NEW is longer than Apple's 4000 characters")

const pem = P8RAW.includes('BEGIN PRIVATE KEY') ? P8RAW : Buffer.from(P8RAW, 'base64').toString('utf8')
if (!pem.includes('BEGIN PRIVATE KEY')) die('APPSTORE_API_KEY_P8 is not a .p8 private key')
const key = createPrivateKey(pem)

// A token lives at most 20 minutes; make one a request, it is cheap.
function token() {
  const b64 = (o) => Buffer.from(JSON.stringify(o)).toString('base64url')
  const now = Math.floor(Date.now() / 1000)
  const head = b64({ alg: 'ES256', kid: KEY_ID, typ: 'JWT' })
  const body = b64({ iss: ISSUER, iat: now, exp: now + 15 * 60, aud: 'appstoreconnect-v1' })
  const sig = sign('sha256', Buffer.from(`${head}.${body}`), { key, dsaEncoding: 'ieee-p1363' })
  return `${head}.${body}.${sig.toString('base64url')}`
}

async function call(method, path, body, { ok = [] } = {}) {
  const res = await fetch(API + path, {
    method,
    headers: { Authorization: `Bearer ${token()}`, 'Content-Type': 'application/json' },
    body: body ? JSON.stringify(body) : undefined,
  })
  const text = await res.text()
  const json = text ? JSON.parse(text) : {}
  if (!res.ok && !ok.includes(res.status)) {
    const why = (json.errors ?? []).map((e) => `${e.title}: ${e.detail}`).join('; ') || text
    throw new Error(`${method} ${path} → ${res.status} ${why}`)
  }
  return { status: res.status, json }
}
const get = (path) => call('GET', path).then((r) => r.json)
const q = (o) => new URLSearchParams(o).toString()

const summary = []
const note = (line) => {
  log(line)
  summary.push(`- ${line}`)
}

async function main() {
  const apps = await get(`/v1/apps?${q({ 'filter[bundleId]': BUNDLE })}`)
  const app = apps.data?.[0]
  if (!app) fail(`no app with bundle id ${BUNDLE} for this key`)

  if (SUBMIT === 'check') {
    const all = await get(`/v1/apps/${app.id}/appStoreVersions?${q({ 'filter[platform]': 'IOS', limit: '20' })}`)
    // With Apple, or rejected and waiting for a person: either way App Store
    // Connect makes no other version until it is out or removed.
    const inFlight = ['WAITING_FOR_REVIEW', 'IN_REVIEW', 'PENDING_DEVELOPER_RELEASE', 'PENDING_APPLE_RELEASE', 'PROCESSING_FOR_DISTRIBUTION', 'ACCEPTED',
      'PREPARE_FOR_SUBMISSION', 'DEVELOPER_REJECTED', 'REJECTED', 'METADATA_REJECTED', 'INVALID_BINARY']
    const busy = (all.data ?? []).find((v) => v.attributes.versionString !== VERSION && inFlight.includes(v.attributes.appVersionState ?? v.attributes.appStoreState))
    if (busy) note(`version ${busy.attributes.versionString} is with Apple (${busy.attributes.appVersionState ?? busy.attributes.appStoreState}): ${VERSION} waits`)
    else note(`no other version with Apple: ${VERSION} can go`)
    const f = process.env.GITHUB_OUTPUT
    if (f) appendFileSync(f, `busy=${busy ? 'yes' : 'no'}\n`)
    return
  }

  // 1. The build, processed.
  const deadline = Date.now() + WAIT_MIN * 60_000
  let build
  for (;;) {
    const r = await get(`/v1/builds?${q({ 'filter[app]': app.id, 'filter[version]': BUILD, 'filter[preReleaseVersion.version]': VERSION, limit: '1' })}`)
    build = r.data?.[0]
    const st = build?.attributes?.processingState
    if (st === 'VALID') break
    if (st === 'FAILED' || st === 'INVALID') fail(`build ${VERSION} (${BUILD}) is ${st} in App Store Connect`)
    if (Date.now() > deadline) fail(`build ${VERSION} (${BUILD}) did not finish processing in ${WAIT_MIN} minutes (state: ${st ?? 'not listed yet'}); run again with submit_build=${BUILD}`)
    log(`build ${VERSION} (${BUILD}): ${st ?? 'not listed yet'}, waiting`)
    await sleep(60_000)
  }
  note(`build ${VERSION} (${BUILD}) processed`)

  // 2. Export compliance, as answered by hand before.
  if (build.attributes.usesNonExemptEncryption == null) {
    const decl = await get(`/v1/appEncryptionDeclarations?${q({ 'filter[app]': app.id, limit: '200' })}`)
    log(`encryption declarations on the app: ${(decl.data ?? []).map((d) => `${d.id} ${d.attributes?.appEncryptionDeclarationState}`).join(', ') || 'none'}`)
    const approved = (decl.data ?? [])
      .filter((d) => d.attributes?.appEncryptionDeclarationState === 'APPROVED')
      .sort((a, b) => String(b.attributes?.createdDate ?? b.attributes?.uploadedDate ?? '').localeCompare(String(a.attributes?.createdDate ?? a.attributes?.uploadedDate ?? '')))
    if (approved.length) {
      const d = approved[0]
      const r = await call('PATCH', `/v1/builds/${build.id}/relationships/appEncryptionDeclaration`, { data: { type: 'appEncryptionDeclarations', id: d.id } }, { ok: [403, 404, 405, 409] })
      if (r.status >= 400) await call('POST', `/v1/appEncryptionDeclarations/${d.id}/relationships/builds`, { data: [{ type: 'builds', id: build.id }] })
      note(`export compliance: the app's approved declaration ${d.id} given to the build`)
    } else {
      // No declaration: the answers given by hand live on each build. Give
      // this one the same answer as the newest build that has one.
      const prev = await get(`/v1/builds?${q({ 'filter[app]': app.id, sort: '-uploadedDate', limit: '30', 'fields[builds]': 'version,usesNonExemptEncryption' })}`)
      const answered = (prev.data ?? []).find((b) => b.id !== build.id && b.attributes?.usesNonExemptEncryption != null)
      if (!answered) fail('no earlier build has export compliance answered and no approved declaration: answer it on this build by hand once (README § Export compliance), then run again')
      const v = answered.attributes.usesNonExemptEncryption
      await call('PATCH', `/v1/builds/${build.id}`, { data: { type: 'builds', id: build.id, attributes: { usesNonExemptEncryption: v } } })
      note(`export compliance: usesNonExemptEncryption ${v}, as answered on build ${answered.attributes.version}`)
    }
  } else {
    note('export compliance: already answered on the build')
  }

  // 3. The version.
  const vs = await get(`/v1/apps/${app.id}/appStoreVersions?${q({ 'filter[platform]': 'IOS', 'filter[versionString]': VERSION, limit: '1' })}`)
  let ver = vs.data?.[0]
  if (!ver) {
    const r = await call('POST', '/v1/appStoreVersions', {
      data: {
        type: 'appStoreVersions',
        attributes: { platform: 'IOS', versionString: VERSION, releaseType: 'AFTER_APPROVAL' },
        relationships: { app: { data: { type: 'apps', id: app.id } } },
      },
    })
    ver = r.json.data
    note(`version ${VERSION} created (released as soon as Apple approves it)`)
  } else {
    note(`version ${VERSION} exists (${ver.attributes.appStoreState ?? ver.attributes.appVersionState})`)
  }
  const state = ver.attributes.appVersionState ?? ver.attributes.appStoreState
  const editable = ['PREPARE_FOR_SUBMISSION', 'DEVELOPER_REJECTED', 'REJECTED', 'METADATA_REJECTED', 'INVALID_BINARY']
  if (['WAITING_FOR_REVIEW', 'IN_REVIEW'].includes(state)) {
    note(`version ${VERSION} is already ${state}: nothing to do`)
    return
  }
  if (state && !editable.includes(state)) fail(`version ${VERSION} is ${state} and cannot take a new build; use a higher version`)

  // 4. Its build.
  await call('PATCH', `/v1/appStoreVersions/${ver.id}/relationships/build`, { data: { type: 'builds', id: build.id } })
  note(`build ${BUILD} chosen for ${VERSION}`)

  // 5. What's New, where empty.
  const locs = await get(`/v1/appStoreVersions/${ver.id}/appStoreVersionLocalizations?limit=50`)
  for (const l of locs.data ?? []) {
    if (l.attributes.whatsNew?.trim()) continue
    await call('PATCH', `/v1/appStoreVersionLocalizations/${l.id}`, { data: { type: 'appStoreVersionLocalizations', id: l.id, attributes: { whatsNew: WHATS_NEW } } })
    note(`What's New filled for ${l.attributes.locale}`)
  }

  if (SUBMIT === 'prepare') {
    note('prepared, not submitted (submit: prepare)')
    return
  }

  // 6. Submit: one open submission per platform; reuse it when there is one.
  const open = await get(`/v1/reviewSubmissions?${q({ 'filter[app]': app.id, 'filter[platform]': 'IOS', 'filter[state]': 'READY_FOR_REVIEW', limit: '1' })}`)
  let sub = open.data?.[0]
  if (!sub) {
    const r = await call('POST', '/v1/reviewSubmissions', {
      data: { type: 'reviewSubmissions', attributes: { platform: 'IOS' }, relationships: { app: { data: { type: 'apps', id: app.id } } } },
    })
    sub = r.json.data
  }
  await call('POST', '/v1/reviewSubmissionItems', {
    data: {
      type: 'reviewSubmissionItems',
      relationships: {
        reviewSubmission: { data: { type: 'reviewSubmissions', id: sub.id } },
        appStoreVersion: { data: { type: 'appStoreVersions', id: ver.id } },
      },
    },
  }, { ok: [409] })
  await call('PATCH', `/v1/reviewSubmissions/${sub.id}`, { data: { type: 'reviewSubmissions', id: sub.id, attributes: { submitted: true } } })
  note(`version ${VERSION} (${BUILD}) submitted for App Review`)
}

main()
  .catch((e) => {
    console.error(`asc-submit: ${e.message}`)
    summary.push(`- **failed:** ${e.message}`)
    process.exitCode = 1
  })
  .finally(() => {
    const f = process.env.GITHUB_STEP_SUMMARY
    if (f && summary.length) appendFileSync(f, `### App Review\n\n${summary.join('\n')}\n`)
  })
