## Dev Pipeline

Before asking for a PR review, the PR has to pass the dev pipeline first. This requires some manual steps for now:

```
fly -t dev2 login -c https://dev2.ci.gpdb.pivotal.io/ -n gp-dataflow
fly -t dev2 set-pipeline -p <pipeline_name> -c concourse/pipelines/dev.yml -v gpss-git-branch=<pr_branch> -v github-access-token=<github_token>
```

`pipeline_name` - a name for your pipeline. Like 'jonh_fix_bug'.
`pr_branch` - your PR branch name.
`github-access-token` - Please refer to https://github.com/settings/tokens with your own account.

## Commit Pipeline

```
fly -t client set-pipeline -p gpss_develop -c concourse/pipelines/commit.yml -v gpss-git-branch=develop -v
```

## PR Pipeline

```
fly -t dev2 set-pipeline -p gpss_pr -c concourse/pipelines/pr.yml -v gpss-git-branch=<branch-name> \
-v gpss-git-access-token=<github_token>
```

## Release Pipeline

```
fly -t dev2 set-pipeline -p gpss_release_<x.x> -c concourse/pipelines/release.yml -v gpss-rel=<x.x>
```
## Gp2Gp Cross Version Pipeline

```
fly -t dev2 set-pipeline -p gp2gp_cross_version -c gp2gp_cross_version.yml -v gpss-git-branch=develop
```
