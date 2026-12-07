---
kind: Added
---
- **mcp:** coding agents can read what a Caprock module publishes to them.
  A module names the store collections agents may read in its
  `module.json` (`"agents": {"collections": [...], "about": "..."}`);
  `module_docs` lists those modules and a collection's ids, newest first,
  and `module_doc` reads one document as JSON, cut at 32 KB. Nothing a
  module does not name is readable, a module the admin key does not open on
  this computer is answered as unknown, and nothing is written.
