---
kind: Fixed
---
- **voice input on Windows:** speech is recognised about ten times faster: a
  phrase that took 9 seconds takes under one with *Fast*, and about 3 with
  *Accurate* (short recorded phrases on GitHub's 4-thread Windows machine).
  The recogniser was built for Windows without the compiler's optimisation.
  The voice model you downloaded stays.
- **voice input on Windows and Linux:** a dictation no longer fails by itself
  now and then, and a cancel stops the recognition under way instead of
  letting the phrase run to its end.
