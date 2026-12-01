---
kind: Fixed
---
- **talks:** stopping Caprock while the other side's message was still
  arriving could crash the stop ("WaitGroup is reused"): a turn could start
  after the stop had begun waiting. No turn starts once the stop begins; the
  Talk stays on this side's turn and resumes at the next start.
