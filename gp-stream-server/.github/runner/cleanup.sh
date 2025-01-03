#!/bin/bash
# script to cleanup gh runner directories
# this file should be run before each action run using ACTIONS_RUNNER_HOOK_JOB_STARTED in .env file
# Copy this file to all self hosted runners at /home/gh-runner/cleanup.sh
# this file should not be placed outside actions-runner directory
# .env file should be placed in /home/gh-runner/actions-runner.

set -x
sudo rm -rf /home/gh-runner/actions-runner/_work/_temp/*
