---
kind: Fixed
---
- **ui:** the Spend section's period and whose spend are now kept per session
  across a reload, a restart or an update, instead of going back to *start*
  each time. A session never picked still opens on its own spend since start.
