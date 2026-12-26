# Working rules

## Identity
- Author and committer of every commit: `Perry Alex <ifechinwokedi@gmail.com>` (GitHub: PerryAlex-hub).
- No AI author, co-author trailers, session links or "generated with" footers in commits or PRs.

## Branches
- `main`: releases only. `dev`: integration. Never commit directly to `main`.
- Flow: work branch -> `dev` -> `main`, through pull requests.
- Starting out: one work branch (`feat/foundation`) can hold a lot of work. Later: one small branch per piece of work.

## Open source standard
- MIT licence, full README, CONTRIBUTING, CODE_OF_CONDUCT, SECURITY, CHANGELOG, issue and PR templates, CI.
- GitHub description and topics set. Semantic version tags and releases.

## Cost
- Everything must run free: on the user's machine or in their own CI. No hosted servers.

## Teaching
- The owner is learning. Build one stage, then stop and teach it before the next one:
  what was built, why, how the code works, and the Go it uses, from the basics.
- Assume TypeScript/Node knowledge and no Go. Compare Go to TypeScript where it helps.
- End each stage with something to run, something to break and questions to answer.

## Code style
- Go for the tool. TypeScript for the replay page.
- No comments unless extremely necessary. When one is needed, keep it to one short sentence that explains why.
- Teaching goes in chat, not in code comments.

## Product
- Never connect to a real or production database. The tool creates its own temporary Postgres, uses it and deletes it.
- Docker is optional. The default sandbox runs a small Postgres as a normal process, so low-spec laptops can use it.
- Users can set database connection limits, and CPU and memory limits with Docker. Report results as estimates.
- Claim only what a test shows. Do not state unmeasured numbers in the README.
