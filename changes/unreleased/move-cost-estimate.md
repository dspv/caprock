---
kind: Added
---
- **ui:** moving a conversation to another sign-in now says what its first
  reply there costs, since the prompt cache does not follow it: *First reply
  re-reads 262k tokens of context: about $1.64 at API prices (estimate).*
  The figure is the context at the model's cache-write rate from the pricing
  table (`context.cold_call_usd`, new in the session summary); no line when
  it is unknown, and no share of the plan, whose limits are not published
  in tokens.
