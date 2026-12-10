---
kind: Added
---
- **ui:** a Connectors section in the Inspector lists a Claude Code session's
  MCP servers and claude.ai connectors with a dot and a word for each —
  connected, needs sign-in, pending, failed — sorted with the ones that need
  you first. It stays folded while all are connected and opens by itself when
  one is not. **Connect** opens claude.ai's connectors page for a claude.ai
  connector, or a shell tab on the session's computer with `claude mcp login
  "<name>" --no-browser` typed for any other server; **Why** shows what a
  failed one said; ↻ checks again. It takes part in Arrange sections, just
  above Recent tools (#1345).
