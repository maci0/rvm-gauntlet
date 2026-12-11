# Ideas

## GitHub API access for Gauntlet workers

Deferred forwarding the host’s GitHub token over SSH for jobs that need API access. Worker processes would inherit its permissions. The [Gauntlet profile](profiles/gauntlet.md) copies Git author identity and microagent configuration while keeping the token on the host.
