---
kind: Added
---
- **team:** one developer's computers count as one person on a Caprock Teams
  server. The first `caprock team join` makes a random person code (no name or
  email in it); join your other computers with `caprock team join --same-as
  <code> <server>` or by adding `&person=<code>` to the join link.
  `caprock team status` and Settings → Teams show the code, and `caprock team
  leave` removes it. Teams contract 1.3; older servers ignore the code.
