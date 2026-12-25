---
kind: Added
---
- **servers:** *Only install Caprock, change nothing else*, on *I already have
  a server*: puts Caprock on a Linux machine you already use, over your own
  `ssh`, for your user alone and without root. A name from `~/.ssh/config` is
  enough. It stops if other people can log in there, unless you say you trust
  them, and nothing else is set up on that computer without your click.
