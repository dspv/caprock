---
kind: Fixed
---
- **remote:** the phone's link to the computer through the relay comes back
  in seconds after a blip instead of up to half a minute. The computer gives
  up a hung dial to the relay after 8 s instead of 20 s and retries 1 s
  doubling to 10 s instead of to a minute; a phone whose open link dropped
  retries every 1.5 s for the first minute, so it is back as soon as the
  computer is, and the live feed and terminals reconnect at once with it.
  The screen and an open chat stay as they were meanwhile.
