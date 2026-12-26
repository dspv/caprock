/**
 * The cloud agent that opened a pull request (ADR-136, `cloud_agent` from the
 * daemon's internal/github/cloudagent.go). It ran where Caprock does not, so
 * the cost beside it leaves its work out, and every place that shows the cost
 * says so. Nothing is estimated for it.
 */
const NAMES: Record<string, string> = {
  claude: 'Claude', codex: 'Codex', copilot: 'GitHub Copilot', cursor: 'Cursor', devin: 'Devin', jules: 'Jules',
}

export const cloudAgentName = (agent: string): string => NAMES[agent] ?? agent

/** The mark's tooltip. */
export const cloudNote = (agent: string): string =>
  `${cloudAgentName(agent)} opened this pull request from the cloud. What it spent there is not counted: Caprock sees only the computers it runs on.`
