---
kind: Fixed
---
- **ui:** *Take Caprock with you* no longer comes back after every restart
  once a phone is paired. A paired phone, the iOS app included and online or
  not, now ends the strip for good, whatever Telegram's state (Telegram stays
  in Settings → Telegram); before, an unset Telegram kept it up and *Later*
  ran out every three days. A linked computer no longer counts as a phone.
  The strip waits for the daemon's saved answers, the device list and
  Telegram's state, shows nothing when one fails to load, and appears only
  after real use, never on a first open. The daemon now keeps up to 256
  answers to the dashboard's cards: at 64 a full list refused every later
  *Later*, ×, or *Not needed*.
