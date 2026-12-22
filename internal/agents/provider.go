package agents

import (
	"regexp"
	"strings"
)

// Claude Code on DeepSeek: a Claude Code session whose model calls go to
// DeepSeek's Anthropic-compatible API on the user's own DeepSeek key, picked
// as "DeepSeek" beside the user's sign-ins (subs.DeepSeekID).
//
// The variables are DeepSeek's own published set for Claude Code
// (api-docs.deepseek.com/quick_start/agent_integrations/claude_code, read
// 2026-10-13), less CLAUDE_CODE_EFFORT_LEVEL=max: how hard the model thinks
// is the user's choice in the session, not Caprock's to raise for them.
// ANTHROPIC_AUTH_TOKEN, not ANTHROPIC_API_KEY: Claude Code sends it as
// `Authorization: Bearer`, which DeepSeek accepts, and it takes precedence
// over a saved claude.ai login at once, where an API key waits for a one-time
// approval in the session (code.claude.com/docs/en/llm-gateway-connect, read
// 2026-10-13).

// DeepSeekBaseURL is DeepSeek's Anthropic-compatible endpoint.
const DeepSeekBaseURL = "https://api.deepseek.com/anthropic"

// DeepSeekModel is the model every tier maps to. The `[1m]` suffix tells
// Claude Code the model has a 1M-token context; Claude Code does not send it.
const DeepSeekModel = "deepseek-flash"

// providerConflicts are variables in the user's login-shell environment that
// would send the session somewhere else or with another credential: an
// Anthropic key would ride along as `x-api-key`, and a cloud-provider switch
// would route around the base URL entirely.
var providerConflicts = []string{
	"ANTHROPIC_API_KEY",
	"CLAUDE_CODE_OAUTH_TOKEN",
	"CLAUDE_CODE_USE_BEDROCK",
	"CLAUDE_CODE_USE_VERTEX",
	"CLAUDE_CODE_USE_FOUNDRY",
	"CLAUDE_CODE_USE_ANTHROPIC_AWS",
	"ANTHROPIC_SMALL_FAST_MODEL",
}

// deepSeekEnv is the environment a Claude Code session on DeepSeek adds. The
// key goes here and nowhere else: not on the command line, where `ps` shows
// it, and not in the database.
func deepSeekEnv(key string) []string {
	long := DeepSeekModel + "[1m]"
	return []string{
		"ANTHROPIC_BASE_URL=" + DeepSeekBaseURL,
		"ANTHROPIC_AUTH_TOKEN=" + key,
		"ANTHROPIC_MODEL=" + long,
		"ANTHROPIC_DEFAULT_OPUS_MODEL=" + long,
		"ANTHROPIC_DEFAULT_SONNET_MODEL=" + long,
		"ANTHROPIC_DEFAULT_HAIKU_MODEL=" + DeepSeekModel,
		"CLAUDE_CODE_SUBAGENT_MODEL=" + DeepSeekModel,
		// DeepSeek's figure: the point at which Claude Code compacts, inside
		// the 1M context.
		"CLAUDE_CODE_AUTO_COMPACT_WINDOW=786432",
	}
}

// withDeepSeek is env for a session on DeepSeek: the conflicting variables
// removed, then DeepSeek's set over whatever the login shell exported.
func withDeepSeek(env []string, key string) []string {
	return withEnv(withoutEnv(env, providerConflicts), deepSeekEnv(key))
}

// Claude Code on Kimi: the same shape as DeepSeek, on Moonshot's
// Anthropic-compatible API with the user's own Kimi platform key (subs.KimiID).
//
// The variables are Moonshot's own published set for Claude Code
// (platform.kimi.ai/docs/guide/claude-code-kimi, read 2026-11-03), less
// CLAUDE_CODE_EFFORT_LEVEL=max for the reason DeepSeek's set is without it.
// The page names kimi-k3[1m] for every tier but Haiku, and kimi-k2.7-code
// for Haiku; it states no price, and Caprock states none either.

// KimiBaseURL is Moonshot's Anthropic-compatible endpoint
// (platform.kimi.ai/docs/api/overview and the guide above, read 2026-11-03).
const KimiBaseURL = "https://api.moonshot.ai/anthropic"

// KimiModel is the model the guide maps every tier but Haiku to; the `[1m]`
// suffix is the guide's own. KimiFastModel is its Haiku tier.
const (
	KimiModel     = "kimi-k3[1m]"
	KimiFastModel = "kimi-k2.7-code"
)

// kimiEnv is the environment a Claude Code session on Kimi adds. The key
// goes here and nowhere else, as DeepSeek's does.
func kimiEnv(key string) []string {
	return []string{
		"ANTHROPIC_BASE_URL=" + KimiBaseURL,
		"ANTHROPIC_AUTH_TOKEN=" + key,
		"ANTHROPIC_MODEL=" + KimiModel,
		"ANTHROPIC_DEFAULT_OPUS_MODEL=" + KimiModel,
		"ANTHROPIC_DEFAULT_SONNET_MODEL=" + KimiModel,
		"ANTHROPIC_DEFAULT_HAIKU_MODEL=" + KimiFastModel,
		"ANTHROPIC_DEFAULT_FABLE_MODEL=" + KimiModel,
		"CLAUDE_CODE_SUBAGENT_MODEL=" + KimiModel,
		// The guide's figure: compact inside the 1M context.
		"CLAUDE_CODE_AUTO_COMPACT_WINDOW=1000000",
	}
}

// withKimi is env for a session on Kimi: the conflicting variables removed,
// then Moonshot's set over whatever the login shell exported.
func withKimi(env []string, key string) []string {
	return withEnv(withoutEnv(env, providerConflicts), kimiEnv(key))
}

// Claude Code on OpenRouter (ADR-124): the same shape again, on OpenRouter's
// Anthropic-compatible API with the user's own OpenRouter key
// (subs.OpenRouterID).
//
// The variables: ANTHROPIC_BASE_URL at https://openrouter.ai/api, the key as
// ANTHROPIC_AUTH_TOKEN, and ANTHROPIC_API_KEY set and empty. Checked with a
// real key and Claude Code 2.1.336 on 2026-12-04: with exactly this set, a
// turn on Claude Code's own id (claude-haiku-5-5) and one on an OpenRouter id
// (deepseek/deepseek-v4.1-flash) both answered, and the transcript names the
// model in OpenRouter's spelling (anthropic/claude-haiku-5.5), which
// internal/cost maps onto the Claude rows.
//
// No model is named. Unlike DeepSeek and Kimi, OpenRouter serves Claude under
// Claude Code's own ids, so the session starts on Claude Code's default Claude
// model, the launcher's Claude pick works as it does on a sign-in, and the
// tiers (opus, sonnet, haiku) stay Claude's. Any other model is the user's
// choice inside the session: CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY makes
// Claude Code read the gateway's GET /v1/models and list those models under
// /model (measured: OpenRouter answers, and the list is cached in the
// configuration directory's cache/gateway-models.json). Caprock keeps no list
// of OpenRouter models, so nothing it offers can go unpriced.

// OpenRouterBaseURL is OpenRouter's Anthropic-compatible endpoint; Claude
// Code appends /v1/messages.
const OpenRouterBaseURL = "https://openrouter.ai/api"

// openRouterEnv is the environment a Claude Code session on OpenRouter adds.
// The key goes here and nowhere else, as DeepSeek's does.
func openRouterEnv(key string) []string {
	return []string{
		"ANTHROPIC_BASE_URL=" + OpenRouterBaseURL,
		"ANTHROPIC_AUTH_TOKEN=" + key,
		// Set and empty, as OpenRouter's guide says: no Anthropic key rides
		// along to OpenRouter as x-api-key.
		"ANTHROPIC_API_KEY=",
		"CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY=1",
	}
}

// withOpenRouter is env for a session on OpenRouter: the conflicting
// variables removed, then OpenRouter's set over whatever the login shell
// exported.
func withOpenRouter(env []string, key string) []string {
	return withEnv(withoutEnv(env, providerConflicts), openRouterEnv(key))
}

// Codex and OpenCode on OpenRouter (ADR-125): the same key, through each
// agent's own documented way to reach an OpenAI-compatible provider, and
// still starting on Claude.
//
//   - Codex: a model provider defined for this run only with `-c`
//     (developers.openai.com/codex/config-reference, `model_providers.<id>`
//     with base_url, env_key and wire_api, and `model_provider`), reading the
//     key from OPENROUTER_API_KEY in the child's environment. Nothing is
//     written to config.toml. wire_api "responses": OpenRouter serves the
//     Responses API at /api/v1/responses. Checked with a real key and
//     codex-cli 0.163.0 on 2026-12-05: anthropic/claude-haiku-5.5 answered,
//     ran a shell command, and the rollout names the model in that spelling
//     with OpenRouter's generation id as response_id.
//   - OpenCode: its built-in openrouter provider, with the key given as
//     config for this process (OPENCODE_CONFIG_CONTENT) as
//     "{env:OPENROUTER_API_KEY}", which OpenCode replaces with the variable
//     when it reads the config — so the key itself is not in the config text.
//     The variable alone is not enough: a key in the user's own opencode.json
//     wins over it (measured with OpenCode 1.15.10 on 2026-12-05: a dummy key
//     in the config file and the real one in the variable failed with 401;
//     with this config the same run answered and ran a bash command).
//
// Claude is the default: a session started with no model, or with a model
// that is not Claude, starts on OpenRouterDefaultModel; other models are the
// user's choice inside the session. A continued session keeps the model it
// ran on.

// OpenRouterOpenAIBaseURL is OpenRouter's OpenAI-compatible endpoint.
const OpenRouterOpenAIBaseURL = "https://openrouter.ai/api/v1"

// OpenRouterKeyEnv is the variable Codex and OpenCode read the key from.
const OpenRouterKeyEnv = "OPENROUTER_API_KEY"

// OpenRouterDefaultModel is the Claude model a Codex or OpenCode session on
// OpenRouter starts on when the launcher named none: Claude Code's own
// default (ADR-124; Opus 5.6 on the Anthropic API since Claude Code
// v2.1.354, code.claude.com/docs/en/model-config, read 2026-12-22), in
// OpenRouter's spelling, and a row of the pricing table.
const OpenRouterDefaultModel = "anthropic/claude-opus-5.6"

// OnOpenRouter reports whether agent can run on the user's OpenRouter key.
func OnOpenRouter(agent string) bool {
	return agent == AgentClaude || agent == AgentCodex || agent == AgentOpenCode
}

// claudeID is a Claude id in Claude Code's or OpenRouter's spelling, with an
// optional snapshot date and a bracket: family, major, minor.
var claudeID = regexp.MustCompile(`^(?:anthropic/)?claude-([a-z]+)-(\d+)(?:[-.](\d{1,2}))?(?:-\d{8})?(?:\[[^\]]*\])?$`)

// OpenRouterModel is a Claude model in OpenRouter's spelling
// ("claude-haiku-5-5" and "anthropic/claude-haiku-5.5" both give
// "anthropic/claude-haiku-5.5"), or "" when model is not a Claude id this
// can spell.
func OpenRouterModel(model string) string {
	m := claudeID.FindStringSubmatch(strings.ToLower(strings.TrimSpace(model)))
	if m == nil {
		return ""
	}
	out := "anthropic/claude-" + m[1] + "-" + m[2]
	if m[3] != "" {
		out += "." + m[3]
	}
	return out
}

// openRouterLaunchModel is the model a Codex or OpenCode session on
// OpenRouter is started with: the launcher's Claude pick in OpenRouter's
// spelling, else OpenRouterDefaultModel — or, for a continued session with
// no Claude pick, "" so it keeps the model it ran on. OpenCode names it
// under its provider.
func openRouterLaunchModel(agent, model string, resumed bool) string {
	m := OpenRouterModel(model)
	if m == "" && !resumed {
		m = OpenRouterDefaultModel
	}
	if m != "" && agent == AgentOpenCode {
		m = "openrouter/" + m
	}
	return m
}

// codexOpenRouterArgs defines OpenRouter as Codex's model provider for this
// run. The key is not here: env_key names the variable Codex reads it from.
func codexOpenRouterArgs() []string {
	return []string{
		"-c", `model_provider="openrouter"`,
		"-c", `model_providers.openrouter={name="OpenRouter",base_url="` + OpenRouterOpenAIBaseURL + `",env_key="` + OpenRouterKeyEnv + `",wire_api="responses"}`,
	}
}

// openCodeOpenRouter adds OpenRouter's key to an OpenCode config for one
// process, as a reference to the variable rather than the key.
func openCodeOpenRouter(cfg map[string]any) {
	cfg["provider"] = map[string]any{"openrouter": map[string]any{"options": map[string]any{"apiKey": "{env:" + OpenRouterKeyEnv + "}"}}}
}

// IsClaudeModel reports whether model names a Claude model, in Claude Code's
// spelling (claude-opus-5-5) or OpenRouter's (anthropic/claude-opus-5.5):
// what a session on OpenRouter keeps from the launcher. Anything else is
// dropped, and the session starts on Claude Code's default.
func IsClaudeModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	return strings.HasPrefix(strings.TrimPrefix(m, "anthropic/"), "claude-")
}

// withoutEnv drops the named variables. Case-insensitive, because Windows
// environment names are.
func withoutEnv(env []string, names []string) []string {
	out := env[:0:0]
	for _, kv := range env {
		k := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			k = kv[:i]
		}
		drop := false
		for _, n := range names {
			if strings.EqualFold(k, n) {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}
