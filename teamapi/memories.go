package teamapi

// Team memories (contract 1.6, issue #1193): what a team decided and found
// out, kept on the team's own server and given to its members' agents. No
// agent and no laptop writes one: a person proposes a memory, on a click
// each time, and a maintainer on the server approves, edits or rejects it.

// Memory kinds.
const (
	MemoryDecision   = "decision"
	MemoryConvention = "convention"
	MemoryFinding    = "finding"
)

// MemoryKinds are the kinds a memory may have.
var MemoryKinds = []string{MemoryDecision, MemoryConvention, MemoryFinding}

// Limits both sides hold a team memory to, whatever the other sends.
const (
	MaxMemories        = 500
	MaxMemoryTitle     = 120
	MaxMemoryText      = 2000
	MaxMemoryRepoCount = 50
)

// MemoriesResponse is GET /team/v1/memories, Authorization: Bearer <machine
// secret>. The server answers 304 when If-None-Match carries the current
// Version. Superseded memories are listed too, naming what replaced them.
type MemoriesResponse struct {
	Version  string   `json:"version"` // changes whenever any memory changes
	Memories []Memory `json:"memories"`
}

// Memory is one approved team memory.
type Memory struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	Text      string   `json:"text"`
	Repos     []string `json:"repos,omitempty"` // repository web URLs; empty: every repository
	Revision  int      `json:"revision"`        // grows with each edit
	UpdatedAt int64    `json:"updated_at"`      // unix ms
	// SupersededBy is the id of the memory that replaced this one: it is no
	// longer what the team holds.
	SupersededBy string `json:"superseded_by,omitempty"`
	// Conflicts are the current memories this one contradicts, until a
	// maintainer settles it. Each side names the other.
	Conflicts []Conflict `json:"conflicts,omitempty"`
}

// Conflict is another team memory that says otherwise, and why it does.
type Conflict struct {
	Memory string `json:"memory"`
	Reason string `json:"reason"`
}

// RuleKind is the kind of a proposal that would be a team rule (Rule), not a
// memory: a section of a repository's own instructions file, which its owner
// chose to send. It is held to a rule's limits, not a memory's.
const RuleKind = "rule"

// Limits on what a proposal says it contradicts.
const (
	MaxConflicts      = 5
	MaxConflictReason = 200
)

// Proposal is POST /team/v1/proposals, Bearer machine_secret: one memory its
// owner chose to propose, or one section of a repository's instructions file
// (Kind "rule"), after the screen showed exactly this text. It is the only
// upward type that carries words, and it holds no session, path,
// link or person. Sending the same ID again changes nothing.
type Proposal struct {
	ID    string `json:"id"` // random, made on the laptop
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Repo  string `json:"repo,omitempty"` // the web URL of the repository it is about; empty: every repository
	// Supersedes is the team memory it would replace, and Base the revision
	// of it the proposer saw: approving checks both, so that two corrections
	// of one memory cannot silently undo each other.
	Supersedes string `json:"supersedes,omitempty"`
	Base       int    `json:"base,omitempty"`
	// Conflicts are the team memories the proposer's own Caprock found this
	// one to contradict, as the form showed them. Never for a rule.
	Conflicts []Conflict `json:"conflicts,omitempty"`
}

// Proposal states.
const (
	ProposalPending  = "pending"
	ProposalApproved = "approved"
	ProposalRejected = "rejected"
)

// ProposalState is what became of one proposal.
type ProposalState struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	Reason    string `json:"reason,omitempty"` // a rejection's one line, for the proposer
	MemoryID  string `json:"memory_id,omitempty"`
	UpdatedAt int64  `json:"updated_at"` // unix ms
}

// ProposalsResponse is GET /team/v1/proposals: this machine's own, newest
// first.
type ProposalsResponse struct {
	Proposals []ProposalState `json:"proposals"`
}
