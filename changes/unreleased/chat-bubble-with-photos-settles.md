---
kind: Fixed
---
- **chat:** A message sent with photos no longer stays *Sent — not shown in the transcript* after its reply: the daemon and the chat find its words in the record by letters and digits alone, past `[Image #N]`, a paste's tags and an emoji a terminal changed. A turn's end that leaves a message with no record now says so in the service log, with lengths only.
