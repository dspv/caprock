---
kind: Added
---
- **machines:** **Terminal like this one** — a tick in *Set it up like this
  computer* and a row on a linked computer's page — brings your terminal to a
  Mac or Linux computer you linked: Oh My Zsh (cloned from its official
  repository), each custom plugin and theme (cloned from its own git address
  at the same commit, or copied when it is plain files), `.zshrc`,
  `.zprofile`, `.zshenv`, `.p10k.zsh` and `.aliases`, your Nerd Fonts from
  the Nerd Fonts release, and iTerm2 from iterm2.com with its settings and
  dynamic profiles. iTerm2 and the fonts are kept only when their SHA-256 is
  the one their maker publishes. Paths under your old home folder follow to
  the new one, so `export ZSH="/Users/<you>/.oh-my-zsh"` works on a Mac with
  another user name.
- **machines:** dotfile lines that look like keys (`export *_TOKEN=…`,
  `*_KEY`, `*_SECRET`, `*PASSWORD*`, or a value shaped like a key) stay on
  this computer by default: one quiet line says how many, and *show* lists
  them masked, each with *include anyway*. A file already there is kept as
  `<name>.caprock-backup`, and **Remove from <name>** puts it back.
- **machines:** **Cloud CLI profiles** — one tick — brings your AWS
  (`~/.aws/config` and `credentials`; a profile that signs in with SSO brings
  its config only, then `aws sso login` there), Hetzner Cloud (`hcloud`) and
  Cloudflare Wrangler profile files, written 0600. *What goes* names the
  profiles, never their values; Google Cloud and Azure CLIs are listed as
  *sign in there*. `caprock machines key` takes `--terminal` and `--cloud`.
