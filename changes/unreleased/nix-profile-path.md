---
kind: Fixed
---
- **Install:** a Caprock installed with Nix starts at login from your profile's
  link, not from the store path an update leaves behind, so it no longer stays
  on the old version. Run `caprock service install` once more to change an
  existing one.
