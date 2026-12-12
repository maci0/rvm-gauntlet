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
