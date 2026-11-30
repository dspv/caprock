---
kind: Added
---
- **brain:** 2nd Brain Cloud: 30 days of daily encrypted copies of 2nd
  Brain, and sync between your computers through the cloud even when one is
  off, for $4 a month or $36 a year. Caprock itself stays free; only cloud
  services are paid. A banner and a dialog offer it once 2nd Brain holds a
  few hundred memories; *Subscribe* opens Stripe's page in your browser and
  Settings → 2nd Brain shows *2nd Brain Cloud · yearly · renews …* with
  *Manage billing* once it is paid. Stripe knows your email for billing.
  The backup server only checks that a subscription is paid; it never
  records which backups it belongs to: the payment carries only a hash of a
  random token made on your computer. Turning the backup on makes a
  recovery key on your computer, shown once; it is kept in the Keychain and
  never sent. After a change, at most every 6 hours, the memories and links
  are encrypted (XChaCha20-Poly1305) and uploaded to caprock.dev, which
  keeps only ciphertext: the newest of each of the last 30 days, with no
  size limit beyond fair use. Every few minutes each computer with the same
  key sends its changes, sealed the same way, and takes in the others',
  merged as linked computers merge (ADR-118); a computer that restores with
  the key uses the same subscription. Sessions, prose and Obsidian notes
  are never in it. *Restore 2nd Brain from the cloud* takes the key on
  another computer, lists the backups and merges one in or replaces the
  brain there, after saving a local copy first. To keep your copies in the
  cloud and the sync between computers, the subscription must stay paid.
  If it ends, sync stops and the cloud copies are kept for at least 30
  days (at most 90), restorable all that time, with Settings showing the
  30-day date; then they are deleted from the cloud only, and your
  computers keep all of 2nd Brain. *Delete from the cloud* removes every
  copy (ADR-119).
