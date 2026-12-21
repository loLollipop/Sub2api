.PHONY: build build-backend build-frontend test test-backend test-frontend test-frontend-critical

FRONTEND_CRITICAL_VITEST := \
	src/components/admin/account/__tests__/ScheduledTestsPanel.spec.ts \
	src/components/admin/account/__tests__/ScheduledTestsPanel.results.spec.ts \
	src/features/channel-monitor-v2/__tests__/GroupCodexPlanDialog.spec.ts \
	src/components/admin/__tests__/ModalLoads.spec.ts \
	src/views/admin/__tests__/groupModelAllowlist.spec.ts \
	src/views/admin/__tests__/GroupsView.grokRefusal.spec.ts \
	src/components/admin/account/__tests__/ScheduledQualityConfig.spec.ts \
	src/components/user/monitor/__tests__/ChannelMonitorV3QualityHistory.spec.ts \
	src/api/admin/__tests__/customUsage.spec.ts \
	src/components/account/__tests__/CustomUsageCell.spec.ts \
	src/components/account/__tests__/CustomUsageConfigModal.spec.ts \
	src/components/admin/account/__tests__/AccountActionMenu.customUsage.spec.ts \
	src/composables/__tests__/useCustomUsage.spec.ts \
	src/utils/__tests__/customUsage.spec.ts \
	src/utils/__tests__/accountModelTest.spec.ts \
	src/components/admin/account/__tests__/AccountModelTestPanel.spec.ts \
	src/components/admin/account/__tests__/AccountModelTestPanel.focus.spec.ts \
	src/components/admin/__tests__/ErrorPassthroughRulesModal.toggle.spec.ts \
	src/components/admin/__tests__/AdminDescriptionEditing.spec.ts \
	src/components/admin/group/__tests__/GroupRateMultipliersModal.requests.spec.ts \
	src/components/admin/user/__tests__/UserAllowedGroupsModal.rates.spec.ts \
	src/components/common/__tests__/PlatformIcon.spec.ts \
	src/components/common/__tests__/GroupOptionItem.spec.ts \
	src/components/modelPlaza/__tests__/PlazaModelPricingTable.spec.ts \
	src/components/modelPlaza/__tests__/ModelPlazaContent.spec.ts \
	src/components/admin/group/__tests__/GroupRPMOverridesModal.edit.spec.ts \
	src/views/admin/ops/components/__tests__/OpsSettingsDialog.loading.spec.ts \
	src/components/admin/usage/__tests__/UsageTable.spec.ts \
	src/components/admin/usage/__tests__/UserTokenRanking.spec.ts \
	src/components/keys/__tests__/UseKeyModal.spec.ts \
	src/utils/__tests__/pricing.formatScaled.spec.ts \
	src/i18n/__tests__/localeKeyCompleteness.spec.ts \
	src/__tests__/xlsxWriteOnly.spec.ts \
	src/api/__tests__/client.spec.ts \
	src/api/__tests__/tokenRefresh.spec.ts \
	src/api/__tests__/channelMonitorV2.spec.ts \
	src/api/__tests__/usage.snapshot.spec.ts \
	src/api/__tests__/redeem.spec.ts \
	src/views/auth/__tests__/LinuxDoCallbackView.spec.ts \
	src/views/auth/__tests__/WechatCallbackView.spec.ts \
	src/views/auth/__tests__/OAuthCallbackView.spec.ts \
	src/views/auth/__tests__/OidcCallbackView.spec.ts \
	src/utils/__tests__/accountUsageRefresh.spec.ts \
	src/utils/__tests__/upstreamFailure.spec.ts \
	src/views/user/__tests__/PaymentView.spec.ts \
	src/components/payment/__tests__/ExternalShopRecharge.spec.ts \
	src/router/__tests__/feature-access.spec.ts \
	src/utils/__tests__/featureFlags.spec.ts \
	src/views/user/__tests__/ChannelStatusView.mode.spec.ts \
	src/views/user/__tests__/KeysView.spec.ts \
	src/components/keys/__tests__/BulkEditKeysModal.spec.ts \
	src/views/user/__tests__/UsageView.spec.ts \
	src/components/layout/__tests__/ConsoleSignal.spec.ts \
	src/components/layout/__tests__/UserTopNav.spec.ts \
	src/components/layout/__tests__/AppLayout.onboarding.spec.ts \
	src/views/__tests__/LeaderboardView.spec.ts \
	src/components/leaderboard/__tests__/leaderboardData.spec.ts \
	src/components/layout/__tests__/ConsoleAtmosphere.spec.ts \
	src/components/modelPlaza/__tests__/PlazaFilterBar.spec.ts \
	src/components/layout/__tests__/ConsoleNavigationSearch.spec.ts \
	src/components/layout/__tests__/AppSidebar.spec.ts \
	src/components/layout/__tests__/AccountMenu.spec.ts \
	src/views/__tests__/HomeView.compact.spec.ts \
	src/views/user/__tests__/CustomPageView.spec.ts \
	src/components/common/__tests__/ConsoleTabs.spec.ts \
	src/components/common/__tests__/DataTable.spec.ts \
	src/components/admin/account/__tests__/AccountTableFilters.spec.ts \
	src/components/admin/account/__tests__/AccountBulkActionsBar.spec.ts \
	src/components/user/dashboard/__tests__/signal-dashboard.spec.ts \
	src/components/charts/__tests__/TokenUsageTrend.spec.ts \
	src/components/charts/__tests__/ThemeSwitching.spec.ts \
	src/components/charts/__tests__/ModelDistributionChart.spec.ts \
	src/components/charts/__tests__/GroupDistributionChart.spec.ts \
	src/components/user/profile/__tests__/ProfileInfoCard.spec.ts \
	src/components/user/profile/__tests__/ProfileBalanceNotifyCard.spec.ts \
	src/components/user/profile/__tests__/ProfileIdentityBindingsSection.spec.ts \
	src/components/user/profile/__tests__/ProfileSecurityVisibility.spec.ts \
	src/views/user/__tests__/ProfileView.spec.ts \
	src/components/common/__tests__/VersionBadge.spec.ts \
	src/components/layout/__tests__/AppHeader.spec.ts \
	src/stores/__tests__/app.spec.ts \
	src/views/user/__tests__/RedeemView.spec.ts \
	src/components/common/__tests__/BaseDialog.ids.spec.ts \
	src/components/common/__tests__/Pagination.jump.spec.ts \
	src/components/common/__tests__/ProxySelector.testing.spec.ts \
	src/components/admin/channel/__tests__/ModelTagInput.keyboard.spec.ts \
	src/components/admin/user/__tests__/UserPlatformQuotaModal.spec.ts \
	src/components/user/profile/__tests__/Totp.errors.spec.ts \
	src/components/user/profile/__tests__/TotpSetupModal.inputs.spec.ts \
	src/composables/__tests__/useClipboard.spec.ts \
	src/stores/__tests__/announcements.markAll.spec.ts \
	src/stores/__tests__/subscriptions.clear.spec.ts \
	src/views/auth/__tests__/RegisterView.spec.ts \
	src/components/account/__tests__/AccountUsageCell.spec.ts \
	src/views/admin/__tests__/SettingsView.spec.ts \
	src/views/admin/__tests__/DashboardView.spec.ts \
	src/views/admin/__tests__/UsageView.spec.ts \
	src/utils/__tests__/ccswitchImport.spec.ts \
	src/views/user/__tests__/ChannelStatusV3View.platformGroups.spec.ts \
	src/components/user/monitor/__tests__/ChannelMonitorV3Card.statusBadge.spec.ts \
	src/components/user/monitor/__tests__/ChannelMonitorV3Timeline.unknownBar.spec.ts \
	src/features/channel-monitor-v2/__tests__/groupStatusDot.spec.ts \
	src/features/channel-monitor-v2/__tests__/designSystem.structure.spec.ts \
	src/features/channel-monitor-v2/__tests__/monitorFormat.spec.ts \
	src/features/channel-monitor-v2/__tests__/monitorZoom.spec.ts \
	src/__tests__/App.announcements.spec.ts \
	src/stores/__tests__/announcements.lazy.spec.ts \
	src/stores/__tests__/announcements.fetch.spec.ts \
	src/stores/__tests__/announcements.confirm.spec.ts \
	src/components/common/__tests__/AnnouncementBell.spec.ts \
	src/components/common/__tests__/AnnouncementPopup.spec.ts \
	src/components/account/__tests__/AccountStatusIndicator.spec.ts \
	src/components/admin/channel/__tests__/PricingEntryCard.modelDefaultPrice.spec.ts \
	src/components/admin/channel/__tests__/types.spec.ts \
	src/components/charts/__tests__/EndpointDistributionChart.spec.ts \
	src/components/channels/__tests__/SupportedModelChip.spec.ts \
	src/composables/__tests__/useModelWhitelist.spec.ts \
	src/utils/__tests__/csv.spec.ts \
	src/utils/__tests__/usageExportCursor.spec.ts \
	src/views/admin/__tests__/AccountsView.lite.spec.ts \
	src/views/admin/__tests__/GroupsView.codexManifest.spec.ts

# 一键编译前后端。前端必须先生成，后端 release build 才能把 dist
# 嵌入二进制；否则服务会正常启动但根路径静默返回 404。
build: build-frontend build-backend

# 编译后端（复用 backend/Makefile）
build-backend:
	@$(MAKE) -C backend build

# 编译前端（需要已安装依赖）
build-frontend:
	@pnpm --dir frontend run build

# 运行测试（后端 + 前端）
test: test-backend test-frontend

test-backend:
	@$(MAKE) -C backend test

test-frontend:
	@pnpm --dir frontend run lint:check
	@pnpm --dir frontend run typecheck
	@$(MAKE) test-frontend-critical
	@pnpm --dir frontend exec vue-tsc -p dev/tsconfig.json --noEmit
	@pnpm --dir frontend exec vitest run --config dev/vitest.config.ts

test-frontend-critical:
	@pnpm --dir frontend exec vitest run $(FRONTEND_CRITICAL_VITEST)

.PHONY: sensitive
sensitive:
	@python3 tools/check_sensitive.py --all
