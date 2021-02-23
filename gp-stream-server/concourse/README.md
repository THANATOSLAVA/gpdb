## Dev Pipeline

Before asking for a PR review, the PR has to pass the dev pipeline first. This requires some manual steps for now:

```
fly -t client set-pipeline -p <pipeline_name> -c concourse/pipelines/dev.yml -l ~/workspace/gp-continuous-integration/secrets/gpss-secrets.dev.yml -v gpss-git-branch=<pr_branch> -v github-access-token=<github_token>
```

`pipeline_name` - a name for your pipeline. Like `jonh_fix_bug'.
`pr_branch` - your PR branch name.

## Commit Pipeline

```
fly -t client set-pipeline -p gpss_develop -c concourse/pipelines/commit.yml -l ~/workspace/gp-continuous-integration/secrets/gpss-secrets.dev.yml -v gpss-git-branch=develop -v github-access-token=<github_token> -v gpss-git-access-token=<github_token>
```

## PR Pipeline

```
fly -t client set-pipeline -p gpss_pr -c concourse/pipelines/pr.yml -l ~/workspace/gp-continuous-integration/secrets/gpss-secrets.dev.yml -v github-access-token=<github_token> -v gpss-git-access-token=<github_token>
```

## Release Pipeline

```
fly -t client set-pipeline -p gpss_release_<x.x> -c concourse/pipelines/release.yml -l ~/workspace/gp-continuous-integration/secrets/gpss-secrets.prod.yml -v gpss-rel=<x.x>
```
