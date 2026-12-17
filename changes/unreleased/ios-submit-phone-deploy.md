---
kind: Changed
---
- **ci:** an iOS release goes to App Review from GitHub by itself: the
  ios-release workflow waits for the build, sets up the version and submits
  it, with no sign-in to App Store Connect. The phone's page, m.caprock.dev,
  deploys from GitHub on every release once a Cloudflare token is set.
