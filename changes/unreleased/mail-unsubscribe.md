---
kind: Added
---
- **mail:** Unsubscribe, the way Apple Mail and Gmail offer it. A newsletter
  with a `List-Unsubscribe` header shows *Unsubscribe* under the subject and
  in the toolbar (`l`). With one-click support (RFC 8058) Caprock sends the
  one request the header names after you confirm in the page; otherwise it
  shows the unsubscribe mail in full, with its recipient, before sending it
  from your account, or opens the sender's page in your browser. Nothing is
  sent without your click, and afterwards one more click archives the rest
  of that sender's inbox mail.
