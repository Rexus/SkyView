## Sign in to hosted SkyView

1. Open the HTTPS address supplied by your deployment operator.
2. Enter your assigned username and password in the browser's sign-in prompt.
3. Open **Help → About SkyView** to verify the account and deployed version. The project selector
   lists projects available to that account.

To open a second account, use a separate browser profile or private window. If credentials are
rejected after rotation, close that session and sign in again with the current credentials. Ask
your deployment operator to reset credentials or change access.

## Hand off a project to another account

1. Save your changes and choose **Project actions → Export project** to download a ZIP snapshot.
2. Share the ZIP through a channel approved for the project data.
3. In the receiving account, select a workspace and choose **Add project → Upload** and select the ZIP.
4. Open the imported copy and check that its model files and saved diagrams are present.

The two accounts can now work on independent copies. Include the intended Git commit or model
revision with the handoff so the reviewer can identify the snapshot.

## Review a public Git snapshot

1. Select the destination workspace and choose **Add project → Git**.
2. Enter the public GitHub or GitLab URL and the commit or tag agreed with the reviewer. Select
   the model's subdirectory if needed, then choose **Download snapshot**.
3. Check the resolved commit beneath the project selector. Open the relevant model in **Split**
   to review the saved diagram alongside the matching SysML source.

Cloning a working checkout is available in standalone sessions with Git. For a private repository,
create a ZIP of the project directory from your approved checkout and upload it to the receiving
workspace. A snapshot remains at the imported revision. Import another snapshot
to review later changes. See [Work with Git](./README.md#work-with-git) for URL and ref syntax.

## Operate a hosted deployment

The deployment operator provisions accounts, storage and HTTPS. Back up the workspace volume before
an upgrade and verify the installed version and each relevant account's projects afterward. See the
[hosted deployment runbook](https://github.com/Rexus/SkyView/blob/main/deployment/caas/README.md) for
the manifests, account provisioning, password rotation and recovery steps. The runbook's examples
follow the repository's main branch. Use the same files from your installed release when deploying
an older build.
