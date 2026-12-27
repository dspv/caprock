---
kind: Changed
---
- **perf(ui):** the window makes far less garbage while agents work. Every date
  and time on screen built its own formatter each time it was drawn, some 185 a
  second in a busy window; each shape is now built once and kept.
