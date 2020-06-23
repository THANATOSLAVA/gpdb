# How to do a major release
### A major release includes new features, behavior changes. It will bump up the first or second digit of version number.

We should have a branch for each major release, this branch is used for minor releases in the future.
```
git checkout develop
git tag 1.4.0
git checkout -b rel/1.4
git push origin rel/1.4 --tags
fly -t client sp -p gpss_release_1.4 -c concourse/pipelines/release.yml -l ~/work/gp-continuous-integration/secrets/gpss-secrets.prod.yml -v gpss-git-branch=rel/1.4 -v gpss-git-tag-filter=1.4.* -v gpss-3rdparties-sha1=$(git log -n 1 --format="%h" --abbrev=7 -- 3rdparties)
fly -t client up -p gpss_release_1.4
```

# How to do a minor release
### A minor release includes bug fixes or backports to an existed major release branch. Only the last digit is bump up.

```
git checkout rel/1.4
git tag 1.4.1
git push origin --tags
```

# Final steps for pivnet and gpdb package
For every commit in the release branch that has a tag, the release pipeline will run build and test for all platforms we support.

To push release to pivnet, manually trigger each "release_gpss_gppkg_XXX" job. Be carreful that it's not concurrent safe so only one job each time.

To push release to gpdb, manually trigger "add_version_XXX" and "update_manifest_XXX" job.

# How to delete special version on pivnet
1. build pivnet-cli from [source](https://github.com/pivotal-cf/pivnet-cli) or install pivnet-cli bin from [release](https://github.com/pivotal-cf/pivnet-cli/releases).
2. login pivnet from cli
3. run script to delete special version from pivnet
```
version=1.x.y

#delete all product files
pivnet-cli product-files -p greenplum-streaming-server -r ${version} --format yaml | grep id | awk '{ print $3; }' | xargs -n 1 pivnet-cli delete-product-file -p greenplum-streaming-server -i

#delete all file groups
pivnet-cli file-groups -p greenplum-streaming-server -r ${version} --format yaml | grep '\- id' | awk '{ print $3; }' | xargs -n 1 pivnet-cli delete-file-group -p greenplum-streaming-server -i

#delete all releases
pivnet-cli delete-release -p greenplum-streaming-server -r ${version}
```


