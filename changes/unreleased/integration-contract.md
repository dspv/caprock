---
kind: Added
---
- **mcp:** Caprock is a stable base for other products:
  `docs/building-on-caprock.md` documents the
  MCP tools with every answer key (generated from the contract test, so it
  cannot drift), the pricing table's fields and units, the relay, and the
  Go packages worth vendoring. The promise: additions in any release,
  nothing renamed or removed without being marked deprecated for at least
  two minor releases and 60 days. `caprock mcp` now says which contract it
  speaks (`contract_version` in its `initialize` answer), and
  `pricing/pricing.json` carries its format version (`schema`).
- **relay:** run your own copy of the relay on your own Cloudflare account
  with `npx wrangler deploy --env selfhost`, which names no Caprock
  hostname or account. `relay/README.md` now covers the deploy, pointing a
  Caprock at it, and the full protocol, with known-answer test vectors
  (`testdata/remote/relay-vector.json`) for another implementation to
  check itself against.
