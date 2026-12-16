---
kind: Fixed
---
- **server:** the setup script no longer stops when an Ubuntu or Debian
  mirror is caught mid-sync — a `404 Not Found` on a package a security
  update just replaced, or a list of the wrong size. Each `apt-get` step is
  tried three times, reading the package lists again before each retry.
