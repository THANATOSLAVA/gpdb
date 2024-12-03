@delete_cluster
Feature: delete_cluster tests

Scenario: Logs are saved and cluster is cleaned up
    Given user stores the gpAdminLogs in /tmp/ directory
      And user stores the segment logs in /tmp/ directory
      And the user deletes the cluster
      And the segment directories are cleaned up on all hosts

