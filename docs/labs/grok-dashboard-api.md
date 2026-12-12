# Grok dashboard API

Every API route the Grok dashboard (`grok.com/dashboard`) can call, and whether the grok CLI's own login reaches it directly. Captured 2026-12-12 (dashboard build of that day; grok CLI agent-host 2.0.15). Undocumented: any of it can change without notice.

## Method

1. Loaded every page in the dashboard's left-hand menu (Overview, Grok Build: Runs, Environments, Secrets, Defaults, Permissions, Origin; Plugins, Integrations, Shared resources, API keys, Usage & Billing, My settings) in a logged-in browser, and extracted each `/dashboard/api/<area>/<route>` string from the 317 loaded scripts. Auth, analytics, review-proxy and onboarding routes are left out.
2. For each route, called `https://api2.cursor.sh/aiserver.v1.<Service>/<PascalCaseRoute>` (Connect JSON, `Authorization: Bearer` with the grok CLI token, as `backend.rpc` does), trying `BackgroundComposerService`, `DashboardService`, `OriginService`, `FactoryService`, `PrivateNetworkService`, `TeamService` until one did not answer 404. Read routes (`list*`, `get-*`) got `{}`; every other route got `[]`, which no request message decodes, so the server refused it before acting (`cannot decode message`).
3. Secrets were also exercised end to end: see [Grok secrets API](address-discovery-and-profile-e2e.md#grok-secrets-api).

## Result key

- **ok**: read route answered 200 to `{}` with the CLI token.
- **exists**: the method is served (400 for a missing argument or the undecodable body). Request fields not captured.
- **team** / **browser**: served, but refused this token: it needs a team or organization ID, or a signed-in browser session.
- **not on api2**: no tried service answered; the dashboard's Next.js route handles it or calls another backend (Origin, factory).

## Routes

| Dashboard route | RPC | Result |
|---|---|---|
| `background-composer/archive-repo-background-composers` | `BackgroundComposerService/ArchiveRepoBackgroundComposers` | exists |
| `background-composer/available-models` |  | not on api2 |
| `background-composer/cancel-environment-build` | `BackgroundComposerService/CancelEnvironmentBuild` | exists |
| `background-composer/check-http-mcp-status` | `DashboardService/CheckHttpMcpStatus` | exists |
| `background-composer/cloud-agent-run` |  | not on api2 |
| `background-composer/cloud-agent-run-events` |  | not on api2 |
| `background-composer/copy-team-secrets-to-keyring` | `BackgroundComposerService/CopyTeamSecretsToKeyring` | exists |
| `background-composer/create-background-composer-secret` | `DashboardService/CreateBackgroundComposerSecret` | exists |
| `background-composer/create-background-composer-secret-batch` | `DashboardService/CreateBackgroundComposerSecretBatch` | exists |
| `background-composer/create-keyring` | `BackgroundComposerService/CreateKeyring` | exists |
| `background-composer/create-keyring-from-team-secrets` | `BackgroundComposerService/CreateKeyringFromTeamSecrets` | exists |
| `background-composer/create-keyring-secret` | `BackgroundComposerService/CreateKeyringSecret` | exists |
| `background-composer/create-private-worker-pool-trust` | `BackgroundComposerService/CreatePrivateWorkerPoolTrust` | exists |
| `background-composer/create-quick-action-template` |  | not on api2 |
| `background-composer/dashboard-runs` |  | not on api2 |
| `background-composer/dashboard-runs-aggregate` |  | not on api2 |
| `background-composer/delete-keyring` | `BackgroundComposerService/DeleteKeyring` | exists |
| `background-composer/delete-mcp-oauth-token` |  | not on api2 |
| `background-composer/delete-personal-environment-json` | `BackgroundComposerService/DeletePersonalEnvironmentJson` | exists |
| `background-composer/delete-private-worker-pool-trust` | `BackgroundComposerService/DeletePrivateWorkerPoolTrust` | exists |
| `background-composer/delete-quick-action-template` |  | not on api2 |
| `background-composer/delete-team-environment` | `BackgroundComposerService/DeleteTeamEnvironment` | exists |
| `background-composer/deregister-private-worker-pool` | `BackgroundComposerService/DeregisterPrivateWorkerPool` | exists |
| `background-composer/get-artifact` |  | not on api2 |
| `background-composer/get-available-mcp-servers` | `DashboardService/GetAvailableMcpServers` | ok |
| `background-composer/get-background-composer-user-settings` | `BackgroundComposerService/GetBackgroundComposerUserSettings` | ok |
| `background-composer/get-detailed-composer` |  | not on api2 |
| `background-composer/get-environment` | `BackgroundComposerService/GetEnvironment` | exists |
| `background-composer/get-environment-active-build` | `BackgroundComposerService/GetEnvironmentActiveBuild` | exists |
| `background-composer/get-environment-build` | `BackgroundComposerService/GetEnvironmentBuild` | exists |
| `background-composer/get-environment-build-settings` | `BackgroundComposerService/GetEnvironmentBuildSettings` | exists |
| `background-composer/get-environment-composable-layer` | `BackgroundComposerService/GetEnvironmentComposableLayer` | exists |
| `background-composer/get-keyring` | `BackgroundComposerService/GetKeyring` | ok |
| `background-composer/get-mcp-config` | `DashboardService/GetMcpConfig` | ok |
| `background-composer/get-private-worker-pool-access` | `BackgroundComposerService/GetPrivateWorkerPoolAccess` | browser |
| `background-composer/get-private-workers-summary` | `BackgroundComposerService/GetPrivateWorkersSummary` | ok |
| `background-composer/get-repository-branches` | `BackgroundComposerService/GetRepositoryBranches` | exists |
| `background-composer/get-repository-default-branch` | `BackgroundComposerService/GetRepositoryDefaultBranch` | exists |
| `background-composer/grant-keyring-permissions` | `BackgroundComposerService/GrantKeyringPermissions` | exists |
| `background-composer/list` |  | not on api2 |
| `background-composer/list-artifacts` |  | not on api2 |
| `background-composer/list-background-composer-secrets` | `DashboardService/ListBackgroundComposerSecrets` | ok |
| `background-composer/list-environment-builds` | `BackgroundComposerService/ListEnvironmentBuilds` | exists |
| `background-composer/list-environment-composable-layer-versions` | `BackgroundComposerService/ListEnvironmentComposableLayerVersions` | exists |
| `background-composer/list-environments` | `BackgroundComposerService/ListEnvironments` | ok |
| `background-composer/list-keyring-grants` | `BackgroundComposerService/ListKeyringGrants` | ok |
| `background-composer/list-keyring-secrets` | `BackgroundComposerService/ListKeyringSecrets` | ok |
| `background-composer/list-keyrings` | `BackgroundComposerService/ListKeyrings` | ok |
| `background-composer/list-personal-environments` | `BackgroundComposerService/ListPersonalEnvironments` | ok |
| `background-composer/list-private-worker-pool-trusts` | `BackgroundComposerService/ListPrivateWorkerPoolTrusts` | browser |
| `background-composer/list-private-worker-pools` | `BackgroundComposerService/ListPrivateWorkerPools` | ok |
| `background-composer/list-private-workers` | `BackgroundComposerService/ListPrivateWorkers` | ok |
| `background-composer/list-quick-action-templates` |  | not on api2 |
| `background-composer/list-team-environments` | `BackgroundComposerService/ListTeamEnvironments` | ok |
| `background-composer/list-team-pool-workers` |  | not on api2 |
| `background-composer/move-user-mcp-server-to-team` | `DashboardService/MoveUserMcpServerToTeam` | exists |
| `background-composer/open-pr` |  | not on api2 |
| `background-composer/pin` |  | not on api2 |
| `background-composer/preview-team-mcp-tools` | `DashboardService/PreviewTeamMcpTools` | exists |
| `background-composer/register-private-worker-pool` | `BackgroundComposerService/RegisterPrivateWorkerPool` | exists |
| `background-composer/rename-keyring` | `BackgroundComposerService/RenameKeyring` | exists |
| `background-composer/resolve-or-create-draft-environment` | `BackgroundComposerService/ResolveOrCreateDraftEnvironment` | exists |
| `background-composer/resolve-or-create-multi-repo-environment` | `BackgroundComposerService/ResolveOrCreateMultiRepoEnvironment` | exists |
| `background-composer/restore-environment-composable-layer-version` | `BackgroundComposerService/RestoreEnvironmentComposableLayerVersion` | exists |
| `background-composer/revoke-background-composer-secret` | `DashboardService/RevokeBackgroundComposerSecret` | exists |
| `background-composer/revoke-keyring-permissions` | `BackgroundComposerService/RevokeKeyringPermissions` | exists |
| `background-composer/revoke-keyring-secret` | `BackgroundComposerService/RevokeKeyringSecret` | exists |
| `background-composer/set-grok-connector-enabled` | `DashboardService/SetGrokConnectorEnabled` | exists |
| `background-composer/set-mcp-config` | `DashboardService/SetMcpConfig` | exists |
| `background-composer/set-personal-environment-json` | `BackgroundComposerService/SetPersonalEnvironmentJson` | exists |
| `background-composer/set-team-environment-json` | `BackgroundComposerService/SetTeamEnvironmentJson` | exists |
| `background-composer/trigger-environment-build` | `BackgroundComposerService/TriggerEnvironmentBuild` | exists |
| `background-composer/unpin` |  | not on api2 |
| `background-composer/update-background-composer-secret` | `DashboardService/UpdateBackgroundComposerSecret` | exists |
| `background-composer/update-background-composer-user-settings` | `BackgroundComposerService/UpdateBackgroundComposerUserSettings` | exists |
| `background-composer/update-environment-build` | `BackgroundComposerService/UpdateEnvironmentBuild` | exists |
| `background-composer/update-environment-build-settings` | `BackgroundComposerService/UpdateEnvironmentBuildSettings` | exists |
| `background-composer/update-environment-composable-layer` | `BackgroundComposerService/UpdateEnvironmentComposableLayer` | exists |
| `background-composer/update-keyring-permissions` | `BackgroundComposerService/UpdateKeyringPermissions` | exists |
| `background-composer/update-keyring-secret` | `BackgroundComposerService/UpdateKeyringSecret` | exists |
| `background-composer/update-private-worker-pool-access` | `BackgroundComposerService/UpdatePrivateWorkerPoolAccess` | exists |
| `background-composer/update-private-worker-pool-trust` | `BackgroundComposerService/UpdatePrivateWorkerPoolTrust` | exists |
| `background-composer/update-quick-action-template` |  | not on api2 |
| `dashboard/bulk-upgrade-team-member-billing-tier` |  | not on api2 |
| `dashboard/change-role` |  | not on api2 |
| `dashboard/change-team-member-billing-tier` |  | not on api2 |
| `dashboard/client-action` | `DashboardService/ClientAction` | exists |
| `dashboard/cloud-agent-tailscale` |  | not on api2 |
| `dashboard/cloud-api-smoke` |  | not on api2 |
| `dashboard/create-grok-api-key` | `DashboardService/CreateGrokApiKey` | exists |
| `dashboard/create-service-token` | `DashboardService/CreateServiceToken` | exists |
| `dashboard/create-slack-repo-routing-rule` | `DashboardService/CreateSlackRepoRoutingRule` | exists |
| `dashboard/create-xai-management-api-key` | `DashboardService/CreateXaiManagementApiKey` | exists |
| `dashboard/delete-github-enterprise-app` | `DashboardService/DeleteGithubEnterpriseApp` | exists |
| `dashboard/delete-grok-api-key` | `DashboardService/DeleteGrokApiKey` | exists |
| `dashboard/delete-scim-target-mapping` | `DashboardService/DeleteScimTargetMapping` | exists |
| `dashboard/delete-slack-default-worker-rule` | `DashboardService/DeleteSlackDefaultWorkerRule` | exists |
| `dashboard/delete-slack-repo-routing-rule` | `DashboardService/DeleteSlackRepoRoutingRule` | exists |
| `dashboard/delete-team-api-key` |  | not on api2 |
| `dashboard/delete-user-api-key` |  | not on api2 |
| `dashboard/delete-xai-management-api-key` | `DashboardService/DeleteXaiManagementApiKey` | exists |
| `dashboard/disconnect-bitbucket-forge` | `DashboardService/DisconnectBitbucketForge` | exists |
| `dashboard/disconnect-pagerduty` |  | not on api2 |
| `dashboard/disconnect-sentry` |  | not on api2 |
| `dashboard/download-invoices-zip` |  | not on api2 |
| `dashboard/download-shared-conversations` |  | not on api2 |
| `dashboard/enterprise-oauth-applications-gate` |  | not on api2 |
| `dashboard/export-usage-events-csv` |  | not on api2 |
| `dashboard/fetch-all-installation-repos` | `BackgroundComposerService/FetchAllInstallationRepos` | exists |
| `dashboard/get-auth-applications-owner-gate` | `DashboardService/GetAuthApplicationsOwnerGate` | team |
| `dashboard/get-bitbucket-forge-status` | `DashboardService/GetBitbucketForgeStatus` | team |
| `dashboard/get-enterprise-cta-eligibility` |  | not on api2 |
| `dashboard/get-github-installations` | `BackgroundComposerService/GetGithubInstallations` | ok |
| `dashboard/get-grok-api-key-access` | `DashboardService/GetGrokApiKeyAccess` | team |
| `dashboard/get-grok-api-key-propagation` | `DashboardService/GetGrokApiKeyPropagation` | team |
| `dashboard/get-installation-repos` |  | not on api2 |
| `dashboard/get-linear-auth-url` | `DashboardService/GetLinearAuthUrl` | ok |
| `dashboard/get-linked-xaccount` |  | not on api2 |
| `dashboard/get-me` | `DashboardService/GetMe` | ok |
| `dashboard/get-origin-review-preferences` | `DashboardService/GetOriginReviewPreferences` | ok |
| `dashboard/get-pagerduty-auth-url` |  | not on api2 |
| `dashboard/get-pagerduty-status` |  | not on api2 |
| `dashboard/get-personal-grok-api-key-team` | `DashboardService/GetPersonalGrokApiKeyTeam` | team |
| `dashboard/get-sentry-auth-url` |  | not on api2 |
| `dashboard/get-sentry-status` |  | not on api2 |
| `dashboard/get-slack-conversations-by-ids` | `DashboardService/GetSlackConversationsByIds` | ok |
| `dashboard/get-slack-default-worker-rules` | `DashboardService/GetSlackDefaultWorkerRules` | exists |
| `dashboard/get-slack-install-url` | `DashboardService/GetSlackInstallUrl` | ok |
| `dashboard/get-slack-link-preview` | `DashboardService/GetSlackLinkPreview` | exists |
| `dashboard/get-slack-model-options` | `DashboardService/GetSlackModelOptions` | ok |
| `dashboard/get-slack-repo-routing-rules` | `DashboardService/GetSlackRepoRoutingRules` | ok |
| `dashboard/get-slack-settings` | `DashboardService/GetSlackSettings` | ok |
| `dashboard/get-slack-team-settings` | `DashboardService/GetSlackTeamSettings` | team |
| `dashboard/get-slack-user-settings` | `DashboardService/GetSlackUserSettings` | ok |
| `dashboard/get-step-up-status` | `DashboardService/GetStepUpStatus` | team |
| `dashboard/get-team-agentic-settings` | `DashboardService/GetTeamAgenticSettings` | team |
| `dashboard/get-team-api-keys` |  | not on api2 |
| `dashboard/get-team-background-agent-settings` | `DashboardService/GetTeamBackgroundAgentSettings` | team |
| `dashboard/get-team-grok-api-key-admins-only` | `DashboardService/GetTeamGrokApiKeyAdminsOnly` | team |
| `dashboard/get-team-invite-metadata` | `DashboardService/GetTeamInviteMetadata` | exists |
| `dashboard/get-team-privacy-mode` |  | not on api2 |
| `dashboard/get-team-x-account-linking` | `DashboardService/GetTeamXAccountLinking` | team |
| `dashboard/get-user-api-keys` |  | not on api2 |
| `dashboard/get-user-organizations` | `DashboardService/GetUserOrganizations` | ok |
| `dashboard/get-user-privacy-mode` | `DashboardService/GetUserPrivacyMode` | ok |
| `dashboard/get-xai-commerce-bearer-token` | `DashboardService/GetXaiCommerceBearerToken` | exists |
| `dashboard/get-xai-credit-transfer-status` | `DashboardService/GetXaiCreditTransferStatus` | team |
| `dashboard/get-xai-team-link-status` | `DashboardService/GetXaiTeamLinkStatus` | team |
| `dashboard/invite` |  | not on api2 |
| `dashboard/list-dashboard-apps` | `DashboardService/ListDashboardApps` | ok |
| `dashboard/list-github-enterprise-apps` | `DashboardService/ListGithubEnterpriseApps` | ok |
| `dashboard/list-gitlab-enterprise-instances` | `DashboardService/ListGitlabEnterpriseInstances` | ok |
| `dashboard/list-grok-api-key-acl-options` | `DashboardService/ListGrokApiKeyAclOptions` | team |
| `dashboard/list-grok-api-keys` | `DashboardService/ListGrokApiKeys` | team |
| `dashboard/list-microsoft-teams-channels` | `DashboardService/ListMicrosoftTeamsChannels` | ok |
| `dashboard/list-service-token-apps` | `DashboardService/ListServiceTokenApps` | team |
| `dashboard/list-service-tokens` | `DashboardService/ListServiceTokens` | exists |
| `dashboard/list-slack-conversations` | `DashboardService/ListSlackConversations` | ok |
| `dashboard/list-slack-linked-workspaces` | `DashboardService/ListSlackLinkedWorkspaces` | ok |
| `dashboard/list-team-service-accounts` | `DashboardService/ListTeamServiceAccounts` | team |
| `dashboard/list-xai-credit-transfers` | `DashboardService/ListXaiCreditTransfers` | team |
| `dashboard/list-xai-management-api-key-endpoint-acls` | `DashboardService/ListXaiManagementApiKeyEndpointAcls` | team |
| `dashboard/list-xai-management-api-keys` | `DashboardService/ListXaiManagementApiKeys` | team |
| `dashboard/llmgatewayconnectiontester` |  | not on api2 |
| `dashboard/mcp-allowlist-team-gates` |  | not on api2 |
| `dashboard/open-grok-dashboard` |  | not on api2 |
| `dashboard/origin-policy-team-disabled` |  | not on api2 |
| `dashboard/parse-github-repo-for-plugins` |  | not on api2 |
| `dashboard/pending-seat-tier-upgrade-requests` |  | not on api2 |
| `dashboard/preview-team-member-billing-tier-change` |  | not on api2 |
| `dashboard/revoke-service-token` | `DashboardService/RevokeServiceToken` | exists |
| `dashboard/rotate-grok-api-key` | `DashboardService/RotateGrokApiKey` | exists |
| `dashboard/rotate-service-token` | `DashboardService/RotateServiceToken` | exists |
| `dashboard/set-grok-api-key-acls` | `DashboardService/SetGrokApiKeyAcls` | exists |
| `dashboard/set-origin-review-preferences` | `DashboardService/SetOriginReviewPreferences` | exists |
| `dashboard/set-service-token-apps` | `DashboardService/SetServiceTokenApps` | exists |
| `dashboard/set-slack-cursor-team` | `DashboardService/SetSlackCursorTeam` | exists |
| `dashboard/set-slack-default-worker-rule` | `DashboardService/SetSlackDefaultWorkerRule` | exists |
| `dashboard/set-team-agentic-settings` | `DashboardService/SetTeamAgenticSettings` | exists |
| `dashboard/set-team-grok-api-key-admins-only` | `DashboardService/SetTeamGrokApiKeyAdminsOnly` | exists |
| `dashboard/set-team-x-account-linking` | `DashboardService/SetTeamXAccountLinking` | exists |
| `dashboard/set-user-privacy-mode` | `DashboardService/SetUserPrivacyMode` | exists |
| `dashboard/start-step-up` | `DashboardService/StartStepUp` | exists |
| `dashboard/start-team-invite-grok-bind` | `DashboardService/StartTeamInviteGrokBind` | exists |
| `dashboard/team` |  | not on api2 |
| `dashboard/team-reactivation-candidates` |  | not on api2 |
| `dashboard/teams` |  | not on api2 |
| `dashboard/testteaminferencehookconnection` |  | not on api2 |
| `dashboard/testteaminferencehookdecisionrules` |  | not on api2 |
| `dashboard/transfer-xai-credits` | `DashboardService/TransferXaiCredits` | exists |
| `dashboard/unlink-slack-access` | `DashboardService/UnlinkSlackAccess` | exists |
| `dashboard/unlink-xai-team` | `DashboardService/UnlinkXaiTeam` | exists |
| `dashboard/update-all-github-repo-settings` | `DashboardService/UpdateAllGithubRepoSettings` | exists |
| `dashboard/update-github-installation-settings` | `DashboardService/UpdateGithubInstallationSettings` | exists |
| `dashboard/update-github-installation-team-scope` | `DashboardService/UpdateGithubInstallationTeamScope` | exists |
| `dashboard/update-github-repo-settings` | `DashboardService/UpdateGithubRepoSettings` | exists |
| `dashboard/update-grok-api-key` | `DashboardService/UpdateGrokApiKey` | exists |
| `dashboard/update-self-github-allowlist` | `DashboardService/UpdateSelfGithubAllowlist` | exists |
| `dashboard/update-service-token-permissions` | `DashboardService/UpdateServiceTokenPermissions` | exists |
| `dashboard/update-slack-repo-routing-rule` | `DashboardService/UpdateSlackRepoRoutingRule` | exists |
| `dashboard/update-slack-team-settings` | `DashboardService/UpdateSlackTeamSettings` | exists |
| `dashboard/update-slack-user-settings` | `DashboardService/UpdateSlackUserSettings` | exists |
| `dashboard/update-team-background-agent-settings` | `DashboardService/UpdateTeamBackgroundAgentSettings` | exists |
| `dashboard/update-team-invite-link-ttl-setting` |  | not on api2 |
| `dashboard/update-xai-management-api-key` | `DashboardService/UpdateXaiManagementApiKey` | exists |
| `dashboard/upload-oauth-application-logo` |  | not on api2 |
| `dashboard/upload-organization-icon` | `DashboardService/UploadOrganizationIcon` | exists |
| `dashboard/upload-profile-picture` |  | not on api2 |
| `dashboard/upload-team-icon` | `DashboardService/UploadTeamIcon` | exists |
| `dashboard/upload-xai-profile-picture` | `DashboardService/UploadXaiProfilePicture` | exists |
| `dashboard/web-acknowledge-grace-period-disclaimer` | `DashboardService/WebAcknowledgeGracePeriodDisclaimer` | exists |
| `factory/create-private-network` |  | not on api2 |
| `factory/delete-private-network` |  | not on api2 |
| `factory/list-cloudflare-tunnels` |  | not on api2 |
| `factory/list-private-network-bindings` |  | not on api2 |
| `factory/list-private-networks` |  | not on api2 |
| `factory/update-private-network` |  | not on api2 |
| `origin/add-namespace-origin-ci-secret-repositories` |  | not on api2 |
| `origin/add-namespace-ssh-certificate-authority` |  | not on api2 |
| `origin/add-ssh-public-key` |  | not on api2 |
| `origin/add-user-signing-key` |  | not on api2 |
| `origin/close-namespace-secret-scanning-alerts` |  | not on api2 |
| `origin/create-namespace-ci-optimizer-token` |  | not on api2 |
| `origin/delete-namespace-origin-ci-secret` |  | not on api2 |
| `origin/delete-ssh-public-key` |  | not on api2 |
| `origin/delete-user-signing-key` |  | not on api2 |
| `origin/does-namespace-exist-for-team` |  | not on api2 |
| `origin/get-authorized-namespaces` |  | not on api2 |
| `origin/get-namespace-access-change-emails-setting` |  | not on api2 |
| `origin/get-namespace-inbound-ip-allowlist` |  | not on api2 |
| `origin/get-namespace-secret-scanning-setting` |  | not on api2 |
| `origin/get-namespace-ssh-certificate-authorities` |  | not on api2 |
| `origin/get-origin-user-notification-preferences` |  | not on api2 |
| `origin/get-repo-namespace` |  | not on api2 |
| `origin/has-origin-permission` |  | not on api2 |
| `origin/import-graphite-ci-optimizer-settings` |  | not on api2 |
| `origin/list-app-install-requests` |  | not on api2 |
| `origin/list-group-grants-in-namespace` |  | not on api2 |
| `origin/list-hosted-repos` |  | not on api2 |
| `origin/list-namespace-audit-events` |  | not on api2 |
| `origin/list-namespace-ci-optimizer-settings` |  | not on api2 |
| `origin/list-namespace-ci-optimizer-tokens` |  | not on api2 |
| `origin/list-namespace-installations` |  | not on api2 |
| `origin/list-namespace-origin-ci-secret-repositories` |  | not on api2 |
| `origin/list-namespace-origin-ci-secrets` |  | not on api2 |
| `origin/list-namespace-secret-scanning-alerts` |  | not on api2 |
| `origin/list-ssh-public-keys` |  | not on api2 |
| `origin/list-user-signing-keys` |  | not on api2 |
| `origin/remove-namespace-origin-ci-secret-repositories` |  | not on api2 |
| `origin/remove-namespace-ssh-certificate-authority` |  | not on api2 |
| `origin/rename-origin-namespace` |  | not on api2 |
| `origin/revoke-namespace-ci-optimizer-token` |  | not on api2 |
| `origin/set-namespace-origin-ci-secret` |  | not on api2 |
| `origin/set-namespace-origin-ci-secret-pull-request-release` |  | not on api2 |
| `origin/set-namespace-ssh-require-certificates` |  | not on api2 |
| `origin/setup-team-namespace` |  | not on api2 |
| `origin/update-namespace-access-change-emails-setting` |  | not on api2 |
| `origin/update-namespace-secret-scanning-setting` |  | not on api2 |
| `origin/update-origin-user-notification-preferences` |  | not on api2 |
| `origin/update-repo-ci-optimizer-setting` |  | not on api2 |
| `origin/update-repo-secret-scanning-alert` |  | not on api2 |

## Useful to sortie

- **Secrets** (`DashboardService` List/CreateBatch/Update/Revoke): sortie could install `TS_AUTHKEY` for `--rendezvous=tailnet` itself.
- **Environment builds** (`TriggerEnvironmentBuild`, `GetEnvironmentActiveBuild`, `ListEnvironmentBuilds`, `CancelEnvironmentBuild`, build settings): sortie could rebuild the environment after writing its install command, so the tarball cache is ready before the next VM.
- **Keyrings** (`CreateKeyring`, `CreateKeyringSecret`, grants): shareable secret sets; all served on `BackgroundComposerService`.
- **Private worker pools** (`ListPrivateWorkerPools`, `ListPrivateWorkers`, `RegisterPrivateWorkerPool`): run Grok agents on your own machines.
- **Tailscale** (see below): team-only; the documented Cloud Agents path is the one `--rendezvous=tailnet` already uses.

## Tailscale

Read from the dashboard scripts and `dashboard/integrations/tailscale`, 2026-12-12:

- **Company tailnet** ("Company tailnets for Grok Bot and Cloud Agents"): a team private network. `factory/create-private-network` with `{"privateNetwork":{"displayName","config":{"tailscale":{"tailnetName","advertiseTag","authKey":{"key"}}}}}` (or `"oauthClient":{"clientId","clientSecret"}` in place of `authKey`) and the team ID header; `update-` (with `updateMask`), `delete-` (`{"name"}`) and `list-private-networks` (`{"pageSize","pageToken"}`) complete it. On this account (no team) the page shows "Tailscale connections are added for a team"; nothing was created, since making a team changes the account.
- **`dashboard/cloud-agent-tailscale`**: per-member sign-in to that company tailnet. `{"statusOnly":true}` lists `statuses[]` (`serverIdentifier` `tailscale_company--<MagicDNS suffix>`, `requiresAuth`, `error`, `authUrl`); `{"serverIdentifiers":[id]}` starts a Tailscale OAuth sign-in and returns its `authUrl`. Returned `{}` here.
- **Cloud Agents docs** ([vpn](https://docs.grok.com/build/agents-window/cloud-agent/vpn)): the VM runs `tailscaled --tun=userspace-networking` from the environment's scripts and then `tailscale up`; default networking mode does not work. They cover reaching tailnet services from the VM and say nothing about reaching the VM from the tailnet, auth keys, or team requirements. The [Grok Bot page](https://docs.grok.com/grok-bot/private-networks) says the company tailnet needs a Tailscale plan with custom node attributes and is "not the Cloud Agents setup".

`--rendezvous=tailnet` (userspace `tailscaled`, `TS_AUTHKEY` runtime secret) matches the documented Cloud Agents path and needs no team.

## Tried

With the grok CLI token on api2, 2026-12-12 (throwaway Go test, deleted):

| Call | Body | Result |
|---|---|---|
| `BackgroundComposerService/GetEnvironment` | `{"publicId"}` | 200: scope, owner, `repoConfig`, `vmAccess` |
| `GetEnvironmentBuildSettings` | `{"environmentPublicId"}` | 200: incremental build flags and refresh intervals |
| `ListEnvironmentBuilds` | `{"environmentPublicId"}` | 200: `rows[]` (`buildId`, `status`, `triggerType`, `failureType`, `failureCode`, `repoCommits`) |
| `GetEnvironmentActiveBuild` | `{"environmentPublicId"}` | 200: the snapshot new agents boot from |
| `GetEnvironmentBuild` | `{"buildId"}` | 200: one row; no log |
| `TriggerEnvironmentBuild` | `{"environmentPublicId"}` | 200 `{"buildId","row"}`; the build ran 85 s and succeeded |
| `GetRepositoryDefaultBranch` | `{"repoUrl"}` | 200 `{"defaultBranch":"main"}` |
| `GetRepositoryBranches` | `{"repoUrl","query"}` | 200 `{"branches":[{"name","isDefault"}],"page"}` |
| `CreateKeyring` | `{"name"}` | 404 "Keyrings are not available" on this account; `ListKeyrings` returns `{}` |
| `dashboard/cloud-agent-tailscale` (dashboard only) | `{"statusOnly":true}` | 200 `{}` |
| `auth/attachEnvironmentBuildLog` (dashboard session only) | `{"buildId"}` | 200: newline-delimited JSON chunks, `data.text` holds the build log |

The build log is how the failing sortie environment was diagnosed: every Build since 00:42 UTC ended `E: Unable to locate package shellcheck` (fixed in `toolchains.sh`; the triggered Build above shows `toolchains: shellcheck ok`).

## Request fields

From the protobuf descriptors in the dashboard scripts (3,719 messages; `9` string, `8` bool, `5` int32, `3` int64, `#N` message or enum, `?` optional, `*` repeated). JSON names are the lowerCamelCase of each field. One row per route whose `<Method>Request` was found.

| RPC | Request |
|---|---|
| `ArchiveRepoBackgroundComposers` | `1 repo_urls 9* · 2 team_id 5? · 3 source #0 · 4 dry_run 8 · 5 remove_repo_environment_json 8 · 6 environment_scope #1? · 7 include_sources #0*` |
| `AvailableModels` | `1 is_nightly 8 · 2 include_long_context_models 8 · 3 exclude_max_named_models 8 · 4 additional_model_names 9* · 5 use_model_parameters 8? · 6 include_hidden_models 8? · 7 do_not_use_markdown 8? · 8 variants_will_be_shown_in_exploded_list 8? · 9 for_automations 8? · 10 scope #0? · 11 use_react_model_picker 8? · 12 use_cloud_agent_effort_modes 8? · 15 use_parameterized_automations_models 8? · 13 admin_settings_group_public_id 9? · 16 expected_scope #1 · 17 client_llm_gateway_credential #2? · 18 refresh_llm_gateway_models 8? · 19 include_cloud_agent_default_model 8?` |
| `CancelEnvironmentBuild` | `1 build_id 9` |
| `CheckHttpMcpStatus` | `1 server_ids 5* · 2 oauth_redirect_uri 9 · 3 team_id 5? · 4 service_account_id 9? · 5 force_reauth 8 · 6 service_account_type 9? · 7 post_auth_return_url 9? · 8 account_key 9 · 9 server_identifiers 9* · 10 grok_bot_plugin_scope #0? · 11 grok_bot_agent_id 9? · 12 status_only 8 · 13 show_mcp_access_disabled_status 8 · 14 user_initiated 8? · 15 data_center 9? · 16 share_with_bot_agent_id 9? · 17 share_with_bot_plugin_id 3? · 18 share_acknowledged_warning_version 5? · 19 texted_sign_in 8? · 20 grok_bot_session_id 9? · 21 connector_suite_capable 8? · 22 connector_suite #1? · 23 hosted_loopback_callback_capable 8? · 24 cloud_agents 8?` |
| `CopyTeamSecretsToKeyring` | `1 keyring_public_id 9 · 2 secret_names 9*` |
| `CreateBackgroundComposerSecretBatch` | `1 secrets #0* · 2 team_scope 8 · 3 scoped_to_repos 9* · 4 owner #1 · 5 surface #2 · 6 app_scope #3 · 7 create_only 8` |
| `CreateKeyring` | `1 name 9` |
| `CreateKeyringFromTeamSecrets` | `1 name 9 · 2 secret_names 9* · 3 initial_grants #0*` |
| `CreateKeyringSecret` | `1 keyring_public_id 9 · 2 name 9 · 3 value 9 · 4 level #0` |
| `CreatePrivateWorkerPoolTrust` | `1 pool_name 9 · 2 service_account_id 9 · 3 issuer 9 · 4 subject 9 · 5 repo_urls 9* · 6 target_member_user_id 3? · 7 environment_id 9? · 8 all_members 8 · 9 repo_less 8` |
| `DeleteKeyring` | `1 public_id 9` |
| `DeletePersonalEnvironmentJson` | `1 id 3 · 2 environment_public_id 9? · 3 write_source #0?` |
| `DeletePrivateWorkerPoolTrust` | `1 id 9` |
| `DeleteTeamEnvironment` | `1 id 3 · 2 environment_public_id 9? · 3 write_source #0?` |
| `DeregisterPrivateWorkerPool` | `1 scope #0 · 2 pool_name 9 · 3 repo_owner 9? · 4 repo_name 9?` |
| `GetAvailableMcpServers` | `1 grok_bot_plugin_scope #0? · 2 grok_bot_agent_id 9? · 3 team_tailnet_rows_per_team 8 · 4 service_account_id 9? · 5 grok_bot_session_id 9?` |
| `GetBackgroundComposerUserSettings` | `1 expected_scope #0` |
| `GetEnvironment` | `1 public_id 9 · 2 include_environment_json 8?` |
| `GetEnvironmentActiveBuild` | `1 environment_public_id 9` |
| `GetEnvironmentBuild` | `1 build_id 9` |
| `GetEnvironmentBuildSettings` | `1 environment_public_id 9` |
| `GetEnvironmentComposableLayer` | `1 owner_kind #0 · 2 owner_id 3 · 3 owner_public_id 9? · 4 linked_team_id 5?` |
| `GetKeyring` | `1 public_id 9` |
| `GetMcpConfig` | `1 team_scope 8 · 2 team_id 5 · 3 redact_secrets 8 · 4 expand_plugin_variables 8 · 5 local_override_rows_only 8` |
| `GetPrivateWorkerPoolAccess` | `1 pool_name 9?` |
| `GetRepositoryBranches` | `1 repo_url 9 · 2 page 5? · 3 query 9? · 4 only_user_branches 8? · 5 team_id 5?` |
| `GetRepositoryDefaultBranch` | `1 repo_url 9 · 2 team_id 5?` |
| `GrantKeyringPermissions` | `1 keyring_public_id 9 · 2 principal_type #0 · 3 principal_id 9 · 4 access_level #1` |
| `ListBackgroundComposerSecrets` | `1 team_scope 8 · 2 owner #0 · 3 surface #1 · 4 include_member_secrets 8` |
| `ListEnvironmentBuilds` | `1 environment_public_id 9 · 2 cursor #0?` |
| `ListEnvironmentComposableLayerVersions` | `1 owner_kind #0 · 2 owner_id 3 · 3 page_size 5 · 4 page_token 9 · 5 owner_public_id 9? · 6 linked_team_id 5?` |
| `ListEnvironments` | `1 limit 5? · 6 page_token 9? · 7 search_query 9? · 2 include_environment_json 8? · 3 repository_scope_repo_urls 9* · 4 include_repository_scope_environments 8? · 5 include_environments_without_repo_access 8? · 9 filter_repo_urls 9* · 11 default_kind_only 8?` |
| `ListKeyringGrants` | `1 keyring_public_id 9` |
| `ListKeyringSecrets` | `1 keyring_public_id 9` |
| `ListKeyrings` | `1 mode #0` |
| `ListPersonalEnvironments` | `1 limit 5?` |
| `ListPrivateWorkers` | `1 status_filter #0 · 2 page_size 5 · 3 page_token 9? · 4 list_scope #1` |
| `ListTeamEnvironments` | `1 limit 5? · 2 existence_only 8?` |
| `MoveUserMcpServerToTeam` | `1 server_name 9 · 2 team_id 5` |
| `PreviewTeamMcpTools` | `1 team_id 5 · 2 server_id 3 · 3 oauth_redirect_uri 9` |
| `RegisterPrivateWorkerPool` | `1 scope #0 · 2 pool_name 9 · 3 repo_owner 9? · 4 repo_name 9? · 5 repo_url 9? · 6 worker_ready_timeout_seconds 5?` |
| `RenameKeyring` | `1 public_id 9 · 2 name 9` |
| `ResolveOrCreateDraftEnvironment` | `1 bc_id 9 · 2 target_scope #0 · 3 repo_url 9 · 4 repo_config #1?` |
| `ResolveOrCreateMultiRepoEnvironment` | `1 user_id 5 owner_id · 2 team_id 5 owner_id · 3 service_account_id 9 owner_id · 4 repo_config #0 · 5 write_source #1 · 6 reuse_policy #2` |
| `RestoreEnvironmentComposableLayerVersion` | `1 owner_kind #0 · 2 owner_id 3 · 3 version_id 9 · 4 expected_current_version_id 9? · 5 owner_public_id 9?` |
| `RevokeBackgroundComposerSecret` | `1 name 9 · 2 team_scope 8 · 3 id 5 · 4 owner #0 · 5 surface #1` |
| `RevokeKeyringPermissions` | `1 keyring_public_id 9 · 2 principal_type #0 · 3 principal_id 9` |
| `RevokeKeyringSecret` | `1 keyring_public_id 9 · 2 name 9` |
| `SetGrokConnectorEnabled` | `1 server_identifier 9 · 2 enabled 8` |
| `SetMcpConfig` | `1 team_scope 8 · 2 team_id 5 · 3 config_json 9 · 4 server_renames 9,9 · 5 server_ids_by_name 9,3` |
| `SetPersonalEnvironmentJson` | `1 environment_json 9 · 2 repo_url 9 · 3 write_source #0 · 4 source_bc_id 9? · 5 environment_name 9? · 6 repo_config #1? · 7 environment_id 3? · 8 environment_public_id 9? · 9 create_only 8 · 10 apply_rename 8 · 11 expected_current_version_id 9?` |
| `SetTeamEnvironmentJson` | `1 environment_json 9 · 2 repo_url 9 · 3 scm_repo_node_id 9 · 4 git_enterprise_uuid 9? · 5 delete_personal_environment 8 · 6 write_source #0 · 7 source_bc_id 9? · 8 environment_name 9? · 9 repo_config #1? · 10 environment_id 3? · 11 environment_public_id 9? · 12 delete_personal_environment_public_id 9? · 13 create_only 8 · 14 apply_rename 8 · 15 source_personal_environment_public_id 9? · 16 expected_current_version_id 9?` |
| `TriggerEnvironmentBuild` | `1 environment_public_id 9 · 2 is_draft 8? · 3 refs #0* · 4 write_source #1? · 5 build_mode #2 · 6 source_build_id 9?` |
| `UpdateBackgroundComposerSecret` | `1 name 9 · 2 team_scope 8 · 3 scoped_to_repos 9* · 4 level #0 · 5 value 9? · 6 id 5 · 7 owner #1 · 8 surface #2 · 9 app_scope #3 · 10 http_scheme #4 · 11 http_host 9? · 12 http_username 9? · 13 http_header_name 9? · 14 http_value_prefix 9?` |
| `UpdateBackgroundComposerUserSettings` | `1 model_name 9? · 2 slack_notifications_for_web_enabled 8? · 3 ci_failure_followup_enabled 8? · 4 browser_use_enabled 8? · 5 auto_create_pr_setting #0? · 6 pr_review_open_destination #1? · 7 github_artifact_posting #2? · 8 egress_protection_mode #3? · 9 egress_policy #4? · 10 branch_prefix 9? · 11 quick_action_settings #5? · 12 allow_private_workers 8? · 13 bc_id 9? · 14 default_environment_public_id 9? · 15 default_environment_settings #6* · 16 remote_control_enabled 8? · 17 pr_review_open_surface #7? · 18 sidebar_named_agent_ids 9* · 19 sidebar_named_agent_ids_explicitly_set 8? · 20 default_model_selection #8? · 21 ask_question_auto_answer_timeout_minutes 5? · 22 expected_scope #9 · 23 critical_tier_opt_out 8? · 24 project_default_coordinator_model_selection #8? · 25 project_default_worker_model_selection #8?` |
| `UpdateEnvironmentBuild` | `1 build_id 9 · 2 is_draft 8?` |
| `UpdateEnvironmentBuildSettings` | `1 environment_public_id 9 · 2 fast_forward_default_branch 8? · 3 clear_fast_forward_default_branch 8 · 4 builds_enabled 8? · 5 clear_builds_enabled 8 · 6 auto_fast_forward_staleness_hours 5? · 7 clear_auto_fast_forward_staleness_hours 8 · 8 install_timeout_minutes 5? · 9 clear_install_timeout_minutes 8 · 10 incremental_builds_enabled 8? · 11 incremental_builds_full_refresh_interval_hours 5? · 12 clear_incremental_builds_full_refresh_interval_hours 8` |
| `UpdateEnvironmentComposableLayer` | `1 owner_kind #0 · 2 owner_id 3 · 3 config_json 9 · 4 expected_current_version_id 9? · 5 owner_public_id 9?` |
| `UpdateKeyringPermissions` | `1 keyring_public_id 9 · 2 principal_type #0 · 3 principal_id 9 · 4 access_level #1` |
| `UpdateKeyringSecret` | `1 keyring_public_id 9 · 2 name 9 · 3 value 9? · 4 level #0?` |
| `UpdatePrivateWorkerPoolAccess` | `1 pool_name 9 · 2 mode #0 · 3 entries #1* · 4 expected_state_token 9` |
| `UpdatePrivateWorkerPoolTrust` | `1 id 9 · 2 pool_name 9 · 3 service_account_id 9 · 4 issuer 9 · 5 subject 9 · 6 repo_urls 9* · 7 repo_less 8?` |
| `ClientAction` | `1 action 9 · 2 args 9,9` |
| `CreateGrokApiKey` | `1 team_id 5 · 2 name 9 · 3 expires_at 3? · 4 acls 9* · 5 requests_per_minute 5? · 6 requests_per_second 5? · 7 tokens_per_minute 3? · 8 castle_request_token 9?` |
| `CreateServiceToken` | `1 current_user 8 owner · 2 team_id 5 owner · 3 organization_id 9 owner · 4 name 9 · 5 permission_ids 9* · 6 expires_at 3? · 7 castle_request_token 9? · 8 apps #0*` |
| `CreateSlackRepoRoutingRule` | `1 team_id 5 · 2 pattern 9 · 3 repo 9 · 4 target_type #0 · 5 environment_public_id 9?` |
| `CreateXaiManagementApiKey` | `1 team_id 5 · 2 name 9 · 3 acls 9* · 4 ip_ranges 9*` |
| `DeleteGithubEnterpriseApp` | `1 uuid 9` |
| `DeleteGrokApiKey` | `1 team_id 5 · 2 api_key_id 9` |
| `DeleteScimTargetMapping` | `1 organization_id 9 · 2 scim_target_mapping_id 3` |
| `DeleteSlackDefaultWorkerRule` | `1 repo 9` |
| `DeleteSlackRepoRoutingRule` | `1 team_id 5 · 2 rule_id 9` |
| `DeleteXaiManagementApiKey` | `1 team_id 5 · 2 api_key_id 9` |
| `DisconnectBitbucketForge` | `1 team_id 5 · 2 cloud_id 9?` |
| `FetchAllInstallationRepos` | `1 installation_id 3 · 2 total_pages 5? · 4 include_all_team_owned_repos 8? · 5 ghe_application 9? · 6 skip_cache 8? · 7 viewer_credentials_only 8?` |
| `GetBitbucketForgeStatus` | `1 team_id 5` |
| `GetGithubInstallations` | `2 include_team_owned_repos 8? · 3 ghe_application 9? · 4 search 9? · 5 team_id 5? · 6 viewer_credentials_only 8?` |
| `GetGrokApiKeyAccess` | `1 team_id 5` |
| `GetGrokApiKeyPropagation` | `1 team_id 5 · 2 api_key_id 9` |
| `GetInstallationRepos` | `1 installation_id 3 · 2 start_page 5 · 4 ghe_application 9? · 5 page_size 5? · 6 search 9? · 7 include_all_team_owned_repos 8? · 8 viewer_credentials_only 8? · 9 bugbot_enabled_only 8? · 10 exact_repo_match 8?` |
| `GetLinearAuthUrl` | `1 actor #0 · 2 use_portal_callback 8` |
| `GetMe` | `1 team_id 5? · 2 source_site_hostname 9? · 3 include_mobile_app_status 8? · 4 include_individual_plan 8? · 5 include_context 8? · 6 include_unification 8? · 7 include_synced_settings 8?` |
| `GetSlackConversationsByIds` | `1 conversation_ids 9*` |
| `GetSlackInstallUrl` | `1 team_id 5 · 2 repo_url 9? · 3 source #0? · 4 attempt_id 9? · 5 grok_bot_callback_url 9? · 6 site #1? · 7 reconnect_slack_team_id 9?` |
| `GetSlackLinkPreview` | `1 slack_team_id 9` |
| `GetSlackRepoRoutingRules` | `1 team_id 5` |
| `GetSlackTeamSettings` | `1 team_id 5` |
| `GetSlackUserSettings` | `1 team_id 5` |
| `GetStepUpStatus` | `1 challenge_id 9` |
| `GetTeamAgenticSettings` | `1 team_id 5` |
| `GetTeamBackgroundAgentSettings` | `1 team_id 5` |
| `GetTeamGrokApiKeyAdminsOnly` | `1 team_id 5` |
| `GetTeamInviteMetadata` | `1 invite_code 9` |
| `GetTeamXAccountLinking` | `1 team_id 5` |
| `GetUserPrivacyMode` | `1 inferred_privacy_mode #0 · 2 team_id 5?` |
| `GetXaiCommerceBearerToken` | `1 purpose #0` |
| `GetXaiCreditTransferStatus` | `1 organization_id 9 · 2 transfer_id 9` |
| `GetXaiTeamLinkStatus` | `1 organization_id 9` |
| `ListDashboardApps` | `1 scope #0 · 2 search 9 · 3 page_size 5 · 4 page_token 9` |
| `ListGithubEnterpriseApps` | `1 team_id 5?` |
| `ListGitlabEnterpriseInstances` | `1 team_id 5? · 2 hostnames_only 8?` |
| `ListGrokApiKeyAclOptions` | `1 team_id 5` |
| `ListGrokApiKeys` | `1 team_id 5 · 2 page_size 5? · 3 page_token 9` |
| `ListMicrosoftTeamsChannels` | `1 search 9?` |
| `ListServiceTokenApps` | `1 current_user 8 owner · 2 team_id 5 owner · 3 organization_id 9 owner · 4 public_id 9` |
| `ListServiceTokens` | `1 current_user 8 owner · 2 team_id 5 owner · 3 organization_id 9 owner · 4 app #0` |
| `ListSlackConversations` | `1 search 9? · 2 include_private 8? · 3 skip_cache 8? · 4 allow_partial 8?` |
| `ListTeamServiceAccounts` | `1 team_id 5 · 2 include_archived 8? · 3 include_creators 8? · 4 page_size 5? · 5 page_token 9 · 6 query 9?` |
| `ListXaiCreditTransfers` | `1 organization_id 9 · 2 page_size 5` |
| `ListXaiManagementApiKeyEndpointAcls` | `1 team_id 5` |
| `ListXaiManagementApiKeys` | `1 team_id 5` |
| `RevokeServiceToken` | `1 current_user 8 owner · 2 team_id 5 owner · 3 organization_id 9 owner · 4 public_id 9` |
| `RotateGrokApiKey` | `1 team_id 5 · 2 api_key_id 9 · 3 old_secret_grace_seconds 5? · 4 castle_request_token 9?` |
| `RotateServiceToken` | `1 current_user 8 owner · 2 team_id 5 owner · 3 organization_id 9 owner · 4 public_id 9 · 5 castle_request_token 9? · 6 old_secret_grace_seconds 5?` |
| `SetGrokApiKeyAcls` | `1 team_id 5 · 2 api_key_id 9 · 3 acls 9* · 4 castle_request_token 9?` |
| `SetOriginReviewPreferences` | `1 schema_version 5 · 2 prefs_json 9` |
| `SetServiceTokenApps` | `1 current_user 8 owner · 2 team_id 5 owner · 3 organization_id 9 owner · 4 public_id 9 · 5 app_ids 9* · 6 castle_request_token 9?` |
| `SetSlackCursorTeam` | `1 cursor_team_id 5?` |
| `SetSlackDefaultWorkerRule` | `1 repo 9 · 2 worker_name 9` |
| `SetTeamAgenticSettings` | `1 team_id 5 · 2 enabled 8` |
| `SetTeamGrokApiKeyAdminsOnly` | `1 team_id 5 · 2 enabled 8` |
| `SetTeamXAccountLinking` | `1 team_id 5 · 2 allowed 8?` |
| `SetUserPrivacyMode` | `1 privacy_mode #0 · 2 castle_request_token 9?` |
| `StartStepUp` | `1 challenge_id 9 · 2 browser_binding 9 · 3 surface_origin 9` |
| `StartTeamInviteGrokBind` | `1 invite_code 9 · 2 redirect_uri 9` |
| `TransferXaiCredits` | `1 organization_id 9 · 2 amount_cents 3 · 3 transfer_id 9` |
| `UnlinkSlackAccess` | `1 slack_team_id 9? · 2 all_workspaces 8` |
| `UnlinkXaiTeam` | `1 organization_id 9` |
| `UpdateAllGithubRepoSettings` | `1 installation_id 3 · 2 bug_bot_enabled 8 · 3 total_pages 5? · 5 include_all_team_owned_repos 8? · 6 ghe_application 9? · 7 team_id 5?` |
| `UpdateGithubInstallationSettings` | `1 installation_id 3 · 2 settings #0 · 4 ghe_application 9? · 5 team_id 5?` |
| `UpdateGithubInstallationTeamScope` | `1 installation_id 3 · 2 ghe_application 9? · 3 team_id 5` |
| `UpdateGithubRepoSettings` | `1 repo #0 · 2 settings #1 · 3 skip_write_access_check 8? · 4 ghe_application 9? · 5 team_id 5?` |
| `UpdateGrokApiKey` | `1 team_id 5 · 2 api_key_id 9 · 3 name 9 · 4 update_fields 9* · 5 requests_per_minute 5? · 6 requests_per_second 5? · 7 tokens_per_minute 3? · 8 expires_at 3? · 9 disabled 8? · 10 castle_request_token 9?` |
| `UpdateSelfGithubAllowlist` | `1 installation_id 3 · 2 operation #0 · 4 ghe_application 9?` |
| `UpdateServiceTokenPermissions` | `1 current_user 8 owner · 2 team_id 5 owner · 3 organization_id 9 owner · 4 public_id 9 · 5 permission_ids 9* · 6 castle_request_token 9?` |
| `UpdateSlackRepoRoutingRule` | `1 team_id 5 · 2 rule_id 9 · 3 pattern 9 · 4 repo 9 · 5 target_type #0 · 6 environment_public_id 9?` |
| `UpdateSlackTeamSettings` | `1 team_id 5 · 2 default_repo 9 · 3 default_branch 9 · 4 default_model 9 · 5 share_summary 8 · 6 share_summary_in_external_channel 8 · 7 channel_repo_mappings #0* · 8 use_github_app_for_auto_draft_prs 8? · 9 branch_prefix 9 · 10 default_model_selection #1? · 12 default_environment_public_id 9?` |
| `UpdateSlackUserSettings` | `1 team_id 5 · 2 default_repo 9 · 3 default_branch 9 · 4 default_model 9 · 5 open_pr_by_default 8 · 6 use_github_app_for_auto_draft_prs 8? · 7 ci_failure_followup_enabled 8 · 8 branch_prefix 9 · 9 default_model_selection #0? · 10 default_environment_public_id 9? · 11 origin_link_unfurls_enabled 8?` |
| `UpdateTeamBackgroundAgentSettings` | `1 team_id 5 · 2 settings #0` |
| `UpdateXaiManagementApiKey` | `1 team_id 5 · 2 api_key_id 9 · 3 name 9 · 4 acls 9* · 5 ip_ranges #0` |
| `UploadOrganizationIcon` | `1 organization_id 9 · 2 content_type 9 · 3 bytes 12` |
| `UploadTeamIcon` | `1 team_id 5 · 2 content_type 9 · 3 bytes 12` |
| `UploadXaiProfilePicture` | `1 content_type 9 · 2 bytes 12` |
| `CreatePrivateNetwork` | `1 private_network #0` |
| `DeletePrivateNetwork` | `1 name 9` |
| `ListCloudflareTunnels` | `1 page_size 5 · 2 page_token 9` |
| `ListPrivateNetworkBindings` | `1 page_size 5 · 2 page_token 9` |
| `ListPrivateNetworks` | `1 page_size 5 · 2 page_token 9` |
| `UpdatePrivateNetwork` | `1 private_network #0 · 2 update_mask #1` |
| `AddNamespaceOriginCiSecretRepositories` | `1 namespace_slug 9 · 2 name 9 · 3 repo_ids 9*` |
| `AddNamespaceSshCertificateAuthority` | `1 namespace_slug 9 · 2 public_key 9 · 3 name 9` |
| `AddSshPublicKey` | `1 public_key 9 · 2 name 9` |
| `AddUserSigningKey` | `1 key 9 · 2 name 9` |
| `CloseNamespaceSecretScanningAlerts` | `1 namespace_id 9 · 2 alert_id 9 · 3 close_reason #0` |
| `CreateNamespaceCiOptimizerToken` | `1 namespace_id 9 · 2 github_owner_login 9` |
| `DeleteNamespaceOriginCiSecret` | `1 namespace_slug 9 · 2 name 9` |
| `DeleteSshPublicKey` | `1 id 9` |
| `DeleteUserSigningKey` | `1 id 9` |
| `DoesNamespaceExistForTeam` | `1 team_id 3` |
| `GetAuthorizedNamespaces` | `1 include_explicit_grant_namespaces 8 · 2 include_all_teams 8 · 3 include_granted_namespaces 8 · 4 include_reviewer_group_management 8` |
| `GetNamespaceAccessChangeEmailsSetting` | `1 namespace_id 9` |
| `GetNamespaceInboundIpAllowlist` | `1 namespace_slug 9` |
| `GetNamespaceSecretScanningSetting` | `1 namespace_id 9` |
| `GetNamespaceSshCertificateAuthorities` | `1 namespace_slug 9` |
| `GetOriginUserNotificationPreferences` | `1 origin_namespace_id 9` |
| `GetRepoNamespace` | `1 owner_type #0 · 2 owner_entity_id 3` |
| `HasOriginPermission` | `1 scope 9 · 2 namespace_slug 9 resource · 3 repository #0 resource · 4 app_id 9 resource` |
| `ImportGraphiteCiOptimizerSettings` | `1 namespace_id 9 · 2 github_owner_login 9 · 3 graphite_token 9 · 4 dry_run 8` |
| `ListAppInstallRequests` | `1 namespace_id 9 · 2 page_size 13 · 3 page_token 9` |
| `ListGroupGrantsInNamespace` | `1 namespace_slug 9 · 2 group_id 9` |
| `ListHostedRepos` | `1 page_size 13 · 2 page_token 9 · 3 search 9 · 4 order_by #0 · 5 namespace 9 · 6 include_github_mirror_info 8 · 7 apply_repository_picker_policy 8 · 8 include_external_collaborator_repos 8 · 9 viewer_scoped 8 · 10 namespaces 9*` |
| `ListNamespaceAuditEvents` | `1 namespace_slug 9 · 2 start_time #0 · 3 end_time #0 · 4 event_types 9* · 5 page_size 5 · 6 page_token 9` |
| `ListNamespaceCiOptimizerSettings` | `1 namespace_id 9 · 2 page_size 5 · 3 page_token 9` |
| `ListNamespaceCiOptimizerTokens` | `1 namespace_id 9` |
| `ListNamespaceInstallations` | `1 namespace_slug 9 · 2 page_size 13 · 3 page_token 9` |
| `ListNamespaceOriginCiSecretRepositories` | `1 namespace_slug 9 · 2 name 9 · 3 page_size 5 · 4 page_token 9` |
| `ListNamespaceOriginCiSecrets` | `1 namespace_slug 9` |
| `ListNamespaceSecretScanningAlerts` | `1 namespace_id 9 · 2 status #0 · 3 page_size 5 · 4 page_token 9` |
| `RemoveNamespaceOriginCiSecretRepositories` | `1 namespace_slug 9 · 2 name 9 · 3 repo_ids 9*` |
| `RemoveNamespaceSshCertificateAuthority` | `1 namespace_slug 9 · 2 id 9` |
| `RenameOriginNamespace` | `1 namespace_id 9 · 2 current_namespace_slug 9 · 3 new_namespace_slug 9` |
| `RevokeNamespaceCiOptimizerToken` | `1 namespace_id 9 · 2 github_owner_login 9` |
| `SetNamespaceOriginCiSecret` | `1 namespace_slug 9 · 2 name 9 · 3 value 9 · 4 release_to_pull_requests 8? · 5 selected_repositories 8 · 6 repo_ids 9*` |
| `SetNamespaceOriginCiSecretPullRequestRelease` | `1 namespace_slug 9 · 2 name 9 · 3 release_to_pull_requests 8` |
| `SetNamespaceSshRequireCertificates` | `1 namespace_slug 9 · 2 require_certificates 8` |
| `SetupTeamNamespace` | `1 owner_type #0 · 2 owner_entity_id 3 · 3 namespace 9` |
| `UpdateNamespaceAccessChangeEmailsSetting` | `1 namespace_id 9 · 2 access_change_emails_enabled 8?` |
| `UpdateNamespaceSecretScanningSetting` | `1 namespace_id 9 · 2 secret_scanning_enabled 8` |
| `UpdateOriginUserNotificationPreferences` | `1 updates #0* · 2 origin_namespace_id 9` |
| `UpdateRepoCiOptimizerSetting` | `1 identifier #0 · 2 enabled 8 · 3 bottom_n_prs 5 · 4 run_on_top_pr 8` |
| `UpdateRepoSecretScanningAlert` | `1 repo_id 9 · 2 alert_id 9 · 3 status #0 · 4 close_reason #1` |
