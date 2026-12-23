---
kind: Fixed
---
- **ui:** when Codex on a linked computer exits at once because OpenAI no longer takes its ChatGPT sign-in ("Please log out and sign in again"), the card says so and offers *Sign in to Codex again*, which starts the sign-in by code there; `POST /v1/setup/run` gains `again` for it.
