---
kind: Added
---
- **computers:** Codex installs without Node.js or root: on Linux, and on a
  Mac with no npm, its Install runs `caprock setup install codex`, which
  downloads OpenAI's standalone Codex from its latest release on
  github.com/openai/codex on that click only, keeps it only when its SHA-256
  matches the one the release lists, and links `~/.local/bin/codex` to it.
  Signed in from your laptop's *Set up this computer*, Codex uses its
  sign-in by one-time code (`codex login --device-auth`): the code shows on
  the laptop as the GitHub CLI's does, with **Copy and open** for OpenAI's
  page; a Codex too old for it, or an account with it off, falls back to the
  browser sign-in and says why.
