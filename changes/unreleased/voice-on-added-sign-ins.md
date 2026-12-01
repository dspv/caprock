---
kind: Fixed
---
- **macos:** voice, language and your other personal settings follow you to
  every added sign-in (Settings → Subscriptions), so holding Space to dictate
  works in a session there as on your own. That sign-in's folder never had
  your *voice* setting, so Claude Code started there with voice off and Space
  only typed a space; the microphone was never asked for. Now your voice,
  reply language, fullscreen or inline view, theme, push notifications and
  commit attribution are copied there, unless that sign-in has a choice of
  its own; your model, permissions, plugins and environment are not. A
  session already running on it picks them up when it is restarted, or turn
  voice on in it with `/voice`.
