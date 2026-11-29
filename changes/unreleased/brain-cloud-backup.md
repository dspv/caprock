---
kind: Added
---
- **brain:** Back up 2nd Brain to the cloud, end-to-end encrypted, free and
  off until you turn it on in Settings → 2nd Brain. Turning it on makes a
  recovery key on your computer, shown once; it is kept in the Keychain and
  never sent. After a change, at most every 6 hours, the memories and links
  are encrypted (XChaCha20-Poly1305) and uploaded to caprock.dev, which
  keeps only ciphertext: the newest of each of the last 7 days and 4 weeks.
  Sessions, prose and Obsidian notes are never in it. *Restore 2nd Brain
  from the cloud* takes the key on another computer, lists the backups and
  merges one in or replaces the brain there, after saving a local copy
  first, and a restored memory stays the same memory to your other linked
  computers; *Delete from the cloud* removes every backup (ADR-119).
