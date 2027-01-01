---
status: accepted
superseded_by: null
---
# Give the remote tier only short-lived GitHub App tokens

## Context

The remote tier's runs create, set up, fill and delete repositories in a test organization, and its suites then write to and read from them. The live tests need a token that can only read, for a repository that doesn't exist until the run starts. The home repository, where ADP lives, must hold no secret that can write to the test organization. Two contract tests check GitHub's assign mutation through the CLI's own writer: assigning adds a user, and keeps the issue's other assignees. GitHub doesn't let a GitHub App's bot be assigned to an issue, so those tests need users who can be assigned. On an organization's repositories, any member with read access can be. GitHub's terms allow one person one free machine account.

## Decision

- **A runner App,** installed only on the test organization, mints every token the remote tier uses: installation tokens that expire within an hour. Each is narrowed when it's minted to what it's for: write access to one run's throwaway repository for its setup, fixtures and contract tests; read-only access to that repository for the live tests; and organization-wide access to marked repositories for the sweep. Its private key is held only where runs execute, never in the home repository.
- **A dispatch App,** installed on the home repository and on the repository where runs execute, can only start runs and post their results as checks on the home repository. Its key is the only remote-tier secret the home repository holds.
- **A machine user** is a member of the test organization with no credentials of any kind: it never signs in, and no token or password of it is stored. The assign tests assign it by login with the runner App's token. The keep-other-assignees test also assigns a second, human member, such as the organization's owner, who filters the notification emails that brings.

## Consequences

- No remote-tier token lives longer than an hour, and none needs rotating. The only long-lived secrets are the two Apps' keys, which don't expire.
- A run's tokens can reach only its own repository, so a bug or a leak in one run can't touch another repository in the organization.
- The two assign tests assign a named user, not the token's own user, so the writer takes the user to assign. Nothing checks that GitHub's `viewer` is the person who runs `adp implement`, which holds for any user token.
- Every write the tier makes shows in the organization's audit log as the runner App's bot, not as a person.
- The one-time setup creates and installs two Apps, invites the machine user, and adds a human member, and the configuration names the machine user's and that member's logins.
- The human member gets an email each time the contract suite runs, about weekly.

## Alternatives considered

- **One App for everything.** One fewer App to create, but the home repository would have to hold its key to start runs, and that key can mint tokens that write to the test organization.
- **A machine user's personal access token** for the assign tests, so they keep assigning the token's own user. It's long-lived, and needs rotating by hand.
- **The App's user-to-server token,** which acts as a user and expires within hours. Getting the first one needs a sign-in in a browser, and each refresh returns a new refresh token that the run would have to save back into a secret.
- **Dropping the keep-other-assignees test,** so no human member is ever assigned. The risk is low: the mutation is named and documented as adding, and a writer change to a replacing mutation would show in review. It was kept because it costs one mail filter, and the failure it guards against, silently unassigning a teammate, breaks a promise ADP makes about its writes.

## Revisit if

GitHub lets an App's bot be assigned to issues, the test organization's plan stops making members with read access assignable, or the contract suite's runs come often enough that the assignment emails can't be filtered away.
