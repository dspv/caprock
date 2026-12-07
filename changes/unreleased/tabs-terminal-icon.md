---
kind: Changed
---
- **ui:** a shell's tab shows a faint `>_` before its name, so terminals and
  agents tell apart at a glance; agent tabs are unchanged. A shell or agent
  you open yourself (⌘T / New shell, ⇧⌘N / New agent) now opens right after
  the tab in front instead of at the end of the strip, never among the page
  tabs. Closing the tab in front takes you back to the tab you were on
  before it, falling back to its neighbour when there is none.
