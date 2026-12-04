---
kind: Changed
---
- **ci:** the release commit's push to master starts no macOS job, so the
  tag's macOS app build, which starts seconds later, no longer queues behind
  four of them for GitHub's scarce macOS runners (v0.214.0's waited 16.5
  minutes, got none, and the release took 33.5 minutes instead of about 12).
  It takes both a `chore(release): ` title and a commit that changes only
  what a release changes; any other push runs the macOS legs as before.
