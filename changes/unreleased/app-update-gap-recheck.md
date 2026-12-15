---
kind: Fixed
---
- **app:** an app that showed *vX is being prepared* now turns it into the
  update by itself. It looks for the app update again from the status strip,
  with no panel open, every 2 minutes at first and then every 10 minutes for
  up to a day; before, it looked only while the version panel was open and
  gave up after 16 minutes, while the app update can take over half an hour
  to follow a release.
