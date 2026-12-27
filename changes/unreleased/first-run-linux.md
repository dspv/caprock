---
kind: Fixed
---
- **first-run:** when installing an agent from Caprock fails (no network, npm
  missing), the note says it did not install, with the last line the installer
  printed and **Show output**, which opens its terminal in a tab. Before, it
  said *Finished* and pointed to a tab that was never opened. An install that
  fails at once is also reported in a few seconds instead of about twenty.
- **first-run:** someone new who has only chatted, with no project yet, gets
  the *What should we work on?* box again after a restart, not only *Add a
  project*.
- **settings:** two settings saved at the same moment are both kept; one could
  silently undo the other.
- **docs:** the install commands for agents (docs/install-agent.md) are whole
  again; their ends (`| sh`, `| iex`) had been cut off.
