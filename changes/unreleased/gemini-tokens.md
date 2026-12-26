---
kind: Fixed
---
- **gemini:** tokens read from the cache were counted twice, once at the full
  input price, so Gemini CLI and Gemini screen figures were too high; and Gemini
  CLI's thinking tokens, which Google bills as output, were not counted. Both are
  right now, and sessions already stored are recounted at the first start.
