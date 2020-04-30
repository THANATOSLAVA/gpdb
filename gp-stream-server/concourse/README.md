## Dependency Pipeline

Currently, the dependency for extensions (jannson, avro, etc..) and gpss (librdkafka, etc..) are prebuilt by dependency pipeline. It creates a tarball named `bin_gpss_dependencies_<gpdb_version>_<distro_name>_<3rdparties_sha1>.tar.gz` and put is on s3.

### 3rdparties Revision

`3rdparties_sha1` is the git revision of the submodules directory `3rdparties`. Every pipeline which needs the dependency will check the revision of `gpss_src/3rdparties` to make sure the source to be built matches the given dependency version.

`3rdparties_sha1` is an abbrev 7-digits sha1 which can be get under gpss source root directory through command:

```
git log -n 1 --format="%h" -- 3rdparties
```

Any changes in the `3rdparties` directory include submodule version updates, build files changes or patch changes will lead to the dependency revision change. Thus the new dependency needs to be built on the dependency pipeline.

### Update Dependency

#### Step 1 - Create a PR with updated submodules

Just like a normal PR. Just remember use `git add` to update the submodule revision


#### Step 2 - Fly the dependency pipeline:

```
fly -t client set-pipeline -p dependency -c concourse/pipelines/dependency.yml -l ~/workspace/gp-continuous-integration/secrets/gpss-secrets.dev.yml -v gpss-git-branch=<branch> -v github-access-token=<token> -v gpss-3rdparties-sha1=<3rdparties_sha1>
```

#### Step 3 - Fly the dev pipeline

Like normal.

#### Step 4 - Get PR reviewed

#### Step 5 - Update commit/PR/release pipeline

#### Step 6 - Merge the PR through merge

**IMPORTANT**

Remember the squash/rebase will lead to a SHA1 change, so click the **MERGE** button to merge the PR to the target branch when the 3rdparties changes are included in the PR. Otherwise, the dependency pipeline needs to be flied again since the `3rdparties` SHA1 changed.

## Dev Pipeline

Before asking for a PR review, the PR has to pass the dev pipeline first. This requires some manual steps for now:

```
dep_sha1=$(git log -n 1 --format="%h" --abbrev=7 -- 3rdparties)
fly -t client set-pipeline -p <pipeline_name> -c concourse/pipelines/dev.yml -l ~/workspace/gp-continuous-integration/secrets/gpss-secrets.dev.yml -v gpss-git-branch=<pr_branch> -v github-access-token=<github_token> -v gpss-3rdparties-sha1=${dep_sha1}
```

`pipeline_name` - a name for your pipeline. Like `jonh_fix_bug'.
`pr_branch` - your PR branch name.

## Commit Pipeline

```
dep_sha1=$(git log -n 1 --format="%h" --abbrev=7 -- 3rdparties)
fly -t client set-pipeline -p gpss_develop -c concourse/pipelines/commit.yml -l ~/workspace/gp-continuous-integration/secrets/gpss-secrets.dev.yml -v gpss-git-branch=develop -v github-access-token=<github_token> -v gpss-git-access-token=<github_token> -v gpss-3rdparties-sha1=${dep_sha1}
```

## PR Pipeline

```
dep_sha1=$(git log -n 1 --format="%h" --abbrev=7 -- 3rdparties)
fly -t client set-pipeline -p gpss_pr -c concourse/pipelines/pr.yml -l ~/workspace/gp-continuous-integration/secrets/gpss-secrets.dev.yml -v github-access-token=<github_token> -v gpss-git-access-token=<github_token> -v gpss-3rdparties-sha1=${dep_sha1}
```

## Release Pipeline

TBD
