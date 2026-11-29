---
kind: Fixed
---

- **agents:** a session resumed under its own id the moment its previous run ended no longer reads as exited: the old run's cleanup left the new one's entry, state and stored exit alone.
