/**
 * CI only (playwright.config.ts): names every test that failed and then
 * passed on its retry, so a flake is seen and fixed rather than hidden by
 * the retry (.ai/13-testing.md, rule 13). Each one becomes a warning on the
 * run, a list in the job's summary ($GITHUB_STEP_SUMMARY) and a line in
 * results/flaky.md, whose presence makes ci.yml upload the report and the
 * failed attempt's trace.
 */
import { appendFileSync, mkdirSync, writeFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import type { FullConfig, Reporter, TestCase } from '@playwright/test/reporter'

export default class FlakyReporter implements Reporter {
  private tests = new Set<TestCase>()
  private outDir = 'results'
  private rootDir = process.cwd()

  onBegin(config: FullConfig): void {
    this.rootDir = config.rootDir
    this.outDir = config.projects[0]?.outputDir ?? this.outDir
  }

  onTestEnd(test: TestCase): void {
    this.tests.add(test)
  }

  onEnd(): void {
    const flaky = [...this.tests].filter((t) => t.outcome() === 'flaky')
    if (flaky.length === 0) return
    const shard = process.env.E2E_SHARD ? ` (shard ${process.env.E2E_SHARD})` : ''
    const lines = flaky.map((t) => {
      const file = relative(this.rootDir, t.location.file)
      // titlePath: root, project, file, describes…, title.
      return { file, line: t.location.line, title: t.titlePath().slice(3).join(' › ') }
    })
    for (const l of lines) {
      // A GitHub Actions annotation: shown on the run and the pull request.
      console.log(`::warning file=ui/e2e/${l.file},line=${l.line},title=flaky e2e test::${l.title} failed, then passed on retry`)
    }
    const md = [
      `### Flaky e2e tests${shard}: ${flaky.length}`,
      '',
      'Each failed once and passed on its retry. A flake is a bug: fix it at the root (.ai/13-testing.md).',
      '',
      ...lines.map((l) => `- \`${l.file}:${l.line}\` ${l.title}`),
      '',
    ].join('\n')
    try {
      mkdirSync(this.outDir, { recursive: true })
      writeFileSync(join(this.outDir, 'flaky.md'), md)
    } catch { /* the summary below still says it */ }
    const summary = process.env.GITHUB_STEP_SUMMARY
    if (summary) {
      try { appendFileSync(summary, md) } catch { /* the warnings above still say it */ }
    }
  }

  printsToStdio(): boolean {
    return false
  }
}
