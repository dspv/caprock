---
kind: Changed
---
- **cli:** `caprock cost` answers when Caprock is not running: it reads your
  agents' session files once and keeps nothing.
- **cli:** a Caprock installed with uv, pipx or pip names its own update
  command, and one run with `uvx` asks to be installed before it starts the
  service or writes a setting.
