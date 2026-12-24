---
kind: Changed
---
- **ui:** a project with no tab open now leads with one button, **Start an
  agent here**, and an Agent choice beside it: one click starts a new session
  of that agent in the project's folder, in a tab. *More options…* opens New
  agent on the project; *New terminal* and *Add a project* are small links
  under it, and *New terminal* is left out while Start here guides a
  newcomer. Every action on the page has a plain tooltip, and a project row's
  + says it starts an agent in that project.
- **ui:** *New shell* is called **New terminal** wherever it is a label (the
  tab strip's +, the sidebar's ⋯, a project row, ⌘K, the shortcuts sheet);
  the keys are unchanged and typing *shell* in ⌘K still finds it.
- **ui:** an agent that is not installed now says why in one line (*Caprock
  runs the agents you install on this computer; it doesn't include them.*)
  and, in the browser on this computer, offers **Install**: this computer's
  own setup-checklist install for it, run in a terminal tab here, after which
  the agent can be picked without a reload. Settings' *Claude Code isn't
  installed* offers **Install Claude Code** the same way. The command to copy
  and the typed-not-run terminal tab stay beside it.
