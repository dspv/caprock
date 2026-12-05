---
kind: Added
---
- **agents:** the OpenRouter key saved for Claude Code now starts Codex and
  OpenCode too: pick *OpenRouter* under Subscription in New agent. Both start
  on Claude; OpenCode's model list picks other OpenRouter models. The key goes
  only into that session's environment, never into a config file. On
  OpenRouter, OpenCode's own cost figure is replaced by Caprock's price for
  Claude models and by no price for models Caprock does not price (ADR-125).
