---
kind: Added
---
- **machines:** add a computer with a short code, like pairing a TV. On the
  new computer, the first open asks *This is my first Caprock* or *I use
  Caprock on another computer*; the second shows a code like `K7Q·4MZ·8PX`
  (later: Settings → Computers → **Link this computer to another**). On the
  computer you work on, **+** beside *Computers* in the sidebar, or **+ Add
  a computer** atop Settings → Computers, takes the code, with *Set it up
  like this computer* folded under it, and then shows the new computer
  linking and each setup step. The two check the code between themselves
  with a password-based key exchange (CPace) through the relay, so the
  relay cannot use it; it works once, for 15 minutes, and three wrong tries
  end it. The key stays, folded under *Or use a key instead*, for a Caprock
  too old to show a code, and `caprock join <key>` is unchanged. The role
  cards moved under *More ways to link*.
