---
kind: Added
---
- **machines:** Get a ready server, in Settings → Computers → Add a
  computer: pick 24 GB or 48 GB, pay on Stripe, and the server is created,
  installs Caprock and joins this computer by itself — no address, password
  or SSH for you to handle. A row in Connected computers says where it is
  (paid, being created, starting, installing Caprock) until it joins, and
  the computer's row says when it stops if the subscription is cancelled.
  The order's key survives Caprock restarting and the laptop sleeping for
  24 hours. On the click, caprock.dev receives the order number, the size
  and the server's setup script, keeps the script encrypted and deletes it
  once the server is created (ADR-114).
