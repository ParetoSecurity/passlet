# GitHub review and release protections

Use GitHub's built-in PR reviews, required CI checks, tag rules, and release environment tag restrictions. There is no custom maintainer status check or author-dependent approval count.

## Verified settings

As verified on 2026-12-13, the `release` environment accepts only tags matching `v*`, has no required deployment reviewers, and disables administrator bypass. Signing and publication start automatically after the workflow verifies the corresponding tag. The user confirmed signing/notarization credentials are environment secrets. Check that no duplicate repository or accessible organization secrets expose those credentials outside this gate.

The 2026-10-31 rulesets check confirmed that [Protect main](https://github.com/ParetoSecurity/passlet/rules/26273079) and [Protect release tags](https://github.com/ParetoSecurity/passlet/rules/26273084) are active, with empty bypass lists. Their configured reviews and tag restrictions match the import files below. The main rule must require `Test (ubuntu-26.04)` and `Test (macos-26)` from GitHub Actions to match the current CI jobs. Editing the JSON in this repository does not update GitHub settings. Classic branch protection cannot be inspected with the scoped Passlet grant. This document does not apply settings automatically.

## Importable rulesets

- [Main branch](../.github/rulesets/main.json)
- [Release tags](../.github/rulesets/release-tags.json)

Import these JSON files through Settings → Rules → Rulesets → New ruleset → Import a ruleset. They contain no repository IDs or credentials. Keep them synchronized with settings changes, including renamed CI checks. GitHub may add default fields when importing. The files describe the intended configuration, while the live ruleset links above show what GitHub currently enforces.

## Actions policies

GitHub blocks the `pull_request_target` event in public repositories by default. The repository policy [Allow contribution terms on pull_request_target](https://github.com/ParetoSecurity/passlet/settings/actions/rules/26340) allows that event for `.github/workflows/contribution-terms.yml` and no other workflow. Without it, the workflow fails at startup on every pull request. The workflow reads pull request metadata only and never checks out code. Keep it that way, or remove the policy.

## Main branch settings

Create an active ruleset targeting `main`, with an empty bypass list. Require pull requests, one approving review, code-owner approval, dismissal of stale approvals on new commits, and resolution of conversations. Block force pushes and deletion. Require the current Linux/macOS test checks and NixOS SSH integration. Linux tests include workflow linting and secret scanning. Select GitHub Actions as the expected check source where offered.

The wildcard CODEOWNERS lists the three maintainers and covers workflow, policy, dependency, and signing changes. GitHub treats those owners as alternatives: one owner's approval satisfies code-owner review. A PR author cannot approve their own PR. External authors follow the same rule and need one code-owner approval, not a special second approval. This deliberately replaces the former author-dependent policy with native controls.

Do not require the removed `Maintainer quorum` status. Remove that context from any existing required-check configuration before merging this change so later PRs are not blocked waiting for a deleted workflow.

## Signing and release tags

Keep signing and notarization credentials in the `release` environment. Configure its deployment policy for `v*` tags and leave its required reviewers list empty. Code-owner review remains required to merge the release PR.

Create an active `v*` tag ruleset restricting updates and deletion, with no bypass actors. If tag creation also needs restricting, use a separate creation-only ruleset with the intended release team allowed to create tags, so that permission does not also permit moving or deleting them.

The preparation tag must point to the current head of an open release PR with passing CI. The final tag must point to a commit on main. Before uploading the prepared artifacts, the publication job verifies their checksums and metadata and confirms that the final tag still points to the verified commit.

## Limits and validation

Repository administrators and organization owners with sufficient permissions can change these settings, workflows, and secret access.

Verify with a disposable PR that direct pushes are blocked, code-owner approval and CI are required, and a new commit dismisses old approval. Before releasing, verify the environment’s tag restrictions, administrator bypass setting, and signing secret placement in GitHub. No signing or publication should be performed merely to test these settings without release authorization.
