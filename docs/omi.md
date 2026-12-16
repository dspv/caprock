# Bring your Omi memories into 2nd Brain

[Omi](https://omi.me) is a wearable and app that listens to your
conversations and keeps memories about you. Connected, Caprock reads those
memories into 2nd Brain, so your agents know what Omi knows: a new session
finds them with `search_memories` like any other memory ([MCP](mcp.md)).

## Connect

Settings → **Omi** → **Connect Omi**. Your browser opens Omi's own page,
where you sign in to Omi if needed and allow Caprock to read your memories.
Omi then sends the browser back to Caprock on this computer, the tab says
*Omi is connected*, and Settings says **Connected**. The first read starts at
once; the count of Omi memories in 2nd Brain grows as it goes.

Connect on the computer Caprock runs on: Omi sends the browser back to
`127.0.0.1` there, which a phone or another computer cannot reach.

**Sign-in not working? Paste a key instead.** In the Omi app: Settings →
Developer → MCP → create a key (it starts with `omi_mcp_`), then paste it
there. Caprock checks it with one small read before keeping it.

## What Caprock sends, and where

Only to `api.omi.me`, only once you connect:

- **Reading:** your sign-in (or key), and which page of memories to read —
  how many (at most 100) and where the last page ended. Every 30 minutes,
  on **Read now**, and right after connecting. Caprock asks only for the
  `memories.read` permission and never writes, edits or deletes anything in
  Omi.
- **Signing in:** the sign-in itself (OAuth 2.1 with PKCE): Omi's page in
  your browser, then the one-time code and, every hour, the renewal of the
  sign-in.

The sign-in or key is kept in your macOS login keychain, or a file only your
user can read in Caprock's data directory elsewhere — never in Caprock's
database, `config.json` or a log.

## What arrives

Each Omi memory becomes one 2nd Brain memory marked **Omi**: its first line
is the title, the whole text its summary. A memory you edit in Omi is updated
at the next read. One you delete in Caprock stays deleted. Memories Omi
locks (shows only in part) are skipped. A memory deleted in Omi stays in
2nd Brain until you remove it there: Omi offers no list of deleted memories.

Omi memories stay on this computer. They are not passed to your other
computers ([One 2nd Brain across my computers](machines.md)) nor uploaded to
2nd Brain Cloud; a computer of yours connected to Omi reads them itself.

## Disconnect

Settings → Omi → **Disconnect** stops the reads and deletes the stored
sign-in or key, then asks whether to keep the Omi memories already in 2nd
Brain or remove them. To take Caprock's access back at Omi too, remove it in
the Omi app.

## For the site: Caprock's client document

Omi learns who Caprock is from a Client ID Metadata Document at
`https://caprock.dev/oauth/omi-client.json`, which Omi fetches over https
when it shows its consent page. It must be served with
`Content-Type: application/json`, without a redirect, under 16 KiB:

```json
{
  "client_id": "https://caprock.dev/oauth/omi-client.json",
  "client_name": "Caprock",
  "client_uri": "https://caprock.dev",
  "redirect_uris": ["http://127.0.0.1/v1/omi/oauth/callback"],
  "grant_types": ["authorization_code", "refresh_token"],
  "response_types": ["code"],
  "token_endpoint_auth_method": "none",
  "scope": "memories.read"
}
```

Omi matches a loopback redirect on any port (RFC 8252), so the one URI
covers every port Caprock's daemon runs on. `internal/omi.ClientMetadata`
holds the same document, and a test pins it.
