---
kind: Changed
---
- **ci:** an iOS release goes to App Review from GitHub by itself: on every
  release, when the app carries something new (a release that changes only
  the desktop makes no App Store version), the ios-release workflow builds
  it, sets up the version and submits it, with no sign-in to App Store
  Connect. The phone's page, m.caprock.dev,
  deploys from GitHub on every release once a Cloudflare token is set.
