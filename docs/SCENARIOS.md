# Scenario Contracts and Test Mapping

| Scenario and invariant | Automated evidence |
| --- | --- |
| A worker negotiates compression independently on each verified address. Small and legacy batches stay plain. A refusal of the encoding preserves the batch and retry delay, while authorization and throttling do not switch encoding. | `TestWorkerNegotiatesBatchCompressionPerUpload` |
| Compressed worker uploads require the worker role, one complete gzip member and bounded wire and decoded sizes. Plain and compressed replays share sample identity. | `TestCompressedBatchAdmissionAndFraming`, `TestBatchWireLimitPrecedesBodyRead` |
| A backlog and telemetry from eight destinations share the 1 MiB observation batch limit. Excess observations remain queued for the next round. | `TestBacklogReservesFullHeartbeatBudget` |
| Worker enrollment rejects ambiguous identity fields or an oversized response before any upload or alias retry. The sample remains pending. | `TestInvalidWorkerIdentityPreventsDelivery` |
| A worker draining a backlog omits an already acknowledged heartbeat for the same sample time. New samples, boot or contract changes, cadence expiry and clock rollback still send liveness. | `TestBacklogSkipsOnlyAlreadyAcceptedHeartbeat` |
| Rotating viewer credentials releases inactive request counters while preserving active requests and unexpired rate windows across reloads. | `TestCollectorRetiresInactivePrincipalCounters` |
| Incident ticks retire expired viewer captures without resetting a live capture's quotas. Reload drops the previous evaluation and leaves active response bytes intact. | `TestCollectorRetiresSnapshotAfterLastViewerAndReload` |
| Viewer gzip negotiation considers all Accept-Encoding field lines. An explicit gzip refusal overrides a wildcard or another offer. | `TestGzipNegotiationAcrossHeaderLines`, `TestHistoryAndRollupsNegotiateGzip` |
| Ambiguous HTTP 202 acknowledgement fields and ambiguous 403 error codes leave worker samples pending until the collector returns an unambiguous acknowledgement. | `TestAmbiguousDeliveryRepliesKeepSamplesUntilConfirmed`, `TestDeliveryHTTPAndAcknowledgementFailures` |
| An oversized viewer response is refused at the declared length or the first excess decoded byte. A truncated body cannot turn an already oversized response into replica failover. | `TestViewerResponseLengthBudget`, `TestOversizedViewerHeadersStopFailover`, `TestGzipSnapshotAndDecodedBudget` |
| Viewer reads stop on HTTP 401 or 403 and close the response without reading an optional diagnostic or trying another replica. | `TestViewerAuthorizationClosesBodyWithoutReading`, `TestViewerRejectionsSurviveUnreadableBodies` |
| Plain-text read commands remove terminal and bidirectional controls from complete output lines, including incident headings and details. JSON preserves the original evidence. | `TestProblemTextKeepsEvidenceOnOneSafeLine`, `TestTextOutputDropsControlSequences` |
| A one-shot JSON snapshot with a monitor attachment is rejected before reading stdin credentials or opening any viewer source. | `TestViewerRejectsJSONMonitorBeforeOpeningSource` |
| A single Uptime Kuma check in JSON labels its heartbeat column just as the list does. Resource checks retain their original headings. | `TestNezhaKumaDirectCommandLifecycle` |
| An unsupported direct problems request reports the current-status command without opening a profile or polling its sources. | `TestDirectProblemsStopsBeforeOpeningSource` |
| Interactive bundle setup stops at an oversized answer before asking for more input. Valid answers and a following token can share one buffered stream. | `TestInteractiveInitBoundsPromptReads`, `TestDeploymentCLIInputBoundariesAndInteractiveSetup` |
| Collector login and temporary connections require an explicit HTTPS server when given a CA file. An unused CA cannot silently fall back to a saved or plaintext connection. | `TestCollectorCARequiresExplicitHTTPSServer` |
| Direct setup enforces the JSON credential limits before contacting a Hub. Invalid input stays private and leaves no profile. | `TestDirectSetupRejectsInvalidCredentialsBeforeConnecting` |
| Fresh, confirmed external resource assertions open a reported policy incident. Stale reports and upstream status do not open measured incidents. | `TestExternalResourcePolicyUsesIndependentStats` |
| A body read interrupted by transport and a report outside the clock window are retried without admitting invalid evidence. | `TestSourceBodyReadFailureIsTransportError`, `TestFutureReportCanBeRetried` |
| A process listed by the host still contributes to the visible process count when its RSS is unavailable. The host's other counters remain usable. | `TestDarwinCounterFixtures` |
| An unreachable replica retains its outbox share and authenticates when reachable. Healthy replicas continue to receive samples. | `TestUnavailableCollectorIdentifiedOnDelivery` |
| An interrupted ACK append can be retried from the last durable offset without restarting or dropping another recipient's copy. | `TestAckRetriesAfterTornAppend` |
| Background ACK checkpoints persist each partial receipt independently and keep the journal replayable. | `TestBackgroundAckCheckpointPreservesPendingRecipients` |
| Management connections are bounded by IPv6 subnet and authenticated installation. Invalid requests beyond the anonymous response budget return a bare 429 while authorized agents can continue. | `TestManagementConnectionSlotsAreScopedToInstallationAndSubnet`, `TestManagementAnonymousResponseLimitPreservesAuthorizedRequests` |
| Reloading management auth rejects an invalid scope and replaces a valid credential without changing installations. | `TestControllerReloadsAuthWithoutReplacingItsState` |
| A listed reverse proxy socket gets the configured pending quota. Other peers in the same subnet keep their original quota. | `TestTrustedProxyPendingQuotaAppliesOnlyToListedSocketPeers` |
| Top-level and nested command help displays the applicable options without loading configuration or starting work. | `TestNestedCommandHelp` |
| Interactive enrollment accepts a private credentials file or a token from stdin. Bundle instructions include the mandatory review receipt. | `TestDeploymentCLIInputBoundariesAndInteractiveSetup` |
| Website onboarding accepts success and redirect responses. HTTPS queries require explicit consent and stay in the private topology. | `TestWebsiteSetupCreatesUsablePrivateEnrollment`, `TestWebsiteSetupQueryRequiresOptInAndKeepsItPrivate` |
| A new TLS pair replaces the live pair only after both files validate. Private-key links require explicit directory confinement. | `TestServerTLSReloadKeepsLastValidPair` |
| A recurring maintenance window can cross midnight from the selected weekday. Suppress mode keeps new events out of the queue. | `TestRecurringMaintenanceSuppressesNewEvents` |
| A dated check maintenance window resumes scheduling automatically. Pre-window failures do not establish a post-window incident. | `TestSchedulerStartsCheckAfterTimedMaintenance`, `TestCheckLeavesTimedMaintenanceWithoutReusingPriorFailures` |
| Reload preserves observer boot, sequence and unchanged check cadence. Same-target probes share an execution slot only on the same route. | `TestOnceScopeIdentityAndExclusions`, `TestSchedulerConcurrencyTargetExclusionAndCancellation` |
| Worker and collector credentials can rotate through SIGHUP while samples continue through the running outbox. | `TestServeAndWorkerReloadOnHangup` |
| A configured standby buffers changes in memory and takes over after sustained primary health failure. It yields when primary health returns. | `TestStandbyTakesOverAfterContinuousPrimaryFailure` |
| An application can be edited and deleted from the editor. Changing a probe kind discards fields owned by the old kind and validates the new options. | `TestEditorApplicationLifecycleAndProbeKindChanges` |
| Split evidence scrolls independently of the list. Closing About restores the previous tab and scroll position. | `TestEvidenceWheelAndAboutPreserveListPosition` |
| The native terminal can copy a selected entity's redacted address or summary. Clipboard escape sequences carry sanitized, bounded text. | `TestTerminalClipboardOffersRedactedAddressAndEncodesText` |
| A saved view selected in the terminal restores its tab, observer, language and search without changing the registry. | `TestTerminalNamedViewRestoresTheSavedObserverAndFilters` |
| The terminal can navigate from an active incident to its check, service or server. | `TestTerminalIncidentCanJumpToItsCheckServiceAndServer` |
| Login verifies private-file and environment credentials and preserves the profile's other replicas and aliases. | `TestLoginPreservesReplicasAndCredentialReferences` |
| A saved language survives unrelated preference changes. History applies the selected language to its text labels. | `TestPreferenceCLIOverridesAndPersistence`, `TestReadCommandsAgainstACollector` |
| Once emits one JSON line per observation and escapes terminal control characters without changing decoded values. | `TestOnceJSONLineEscapesTerminalControls` |
| ICMP and ICMPv6 accept only a reply with the requested peer and matching echo data. Local socket failures are monitor errors. | `TestICMPCorrelationPermissionAndBudget` |
| An opt-in HTTP/2 probe follows a bounded number of same-origin redirects and never follows an off-origin redirect. | `TestHTTP2AndSameOriginRedirectBudget` |
| Credentialed HTTPS can present a client certificate and Basic Auth. WebSocket health requires a matching upgrade challenge response. | `TestHTTPClientCertificateAndBasicAuth`, `TestWebSocketProbeVerifiesUpgradeChallenge` |
| Stream DNS takes its configured proxy path. UDP with a stream proxy is refused without fallback. | `TestDNSStreamUsesConfiguredProxy` |
| CNAME, TXT, MX, NS and SRV queries validate their matching records and report counts without storing record text. | `TestDNSRecordTypesAndAssertions` |
| A metrics check uses exactly one finite selected series and withholds raw labels and credentials. | `TestPrometheusCheckUsesOneSelectedSeriesAndReportsPolicy` |
| The sing-box check reports mode and configured group selection without exporting private peer names. | `TestSingBoxReadsOnlyClashModeAndSelectedGroup` |
| Xray and V2Ray request one read-only traffic counter over loopback HTTP/2 and retain the exact 64-bit result. | `TestProxyStatsReadsExactCounterWithoutReset` |
| A gRPC health check sends the selected service name and distinguishes serving from a valid not-serving reply. | `TestGRPCHealthUsesNamedServiceAndVerifiedServingStatus` |
| Collector readiness reflects durable storage, the incident ledger and the alert queue. Metrics report aggregate capacity and authorization denials. | `TestReadinessAndCollectorMetrics` |
| Host inode, swap and load assertions can be violated independently. An unavailable reading never passes its assertion. | `TestHostInodeSwapAndLoadThresholds` |
| Host disk checks evaluate every configured path and keep healthy readings when another path is unavailable. | `TestHostMultipleDiskLimitsRetainIndependentReadings` |
| A Linux host check can report a failed systemd unit using a bounded read-only command and retain independent host counters. | `TestHostSystemdKeepsResourceEvidenceOnUnitFailure` |
| The cgroup v2 reading describes the worker's current group and distinguishes unlimited from unreadable controls. | `TestCgroupV2UsesCurrentGroupAndDistinguishesUnlimitedQuota` |
| Local CLI checks can be saved, executed from a terminal source, and removed without a collector or changes to other checks. | `TestLocalCLIUsesSavedChecksWithoutACollector` |
| A local controller listening only on IPv6 loopback can be inspected and sampled by localhost without consulting DNS. | `TestLocalControllerOnIPv6LoopbackCanUseLocalhost` |
| Local DNS, host and daemon checks retain their reviewed probe options. Cloudflared metrics remain on loopback. | `TestLocalNativeChecksRetainTheirOptions` |
| Notification credentials may be resolved from the service environment. Direct notification dials filter nonpublic addresses and private CAs are supported. | `TestWebhookPrivateCAAndReferencedCredentials`, `TestWebhookDialFiltersNonpublicAddresses` |
| A client bundle can use the system CA store and preserves existing enrollment profiles when installed over a prior enrollment. | `TestClientBundleUsesSystemTrustAndPreservesSavedProfiles` |
| Bundle renewal issues a fresh key and leaf certificate for the original names under the same CA, even after the original leaf expires. | `TestBundleRenewPreservesCAAndCertificateNames` |
| Channel-specific request bodies and provider acknowledgments are interpreted without logging returned message content. Templates escape event strings. | `TestNotificationFormatsAndProviderReceipts`, `TestNotificationTemplateEscapesEventStrings` |
| SMTP notifications authenticate the TLS relay and send a single MIME message to the configured envelope. | `TestSMTPNotificationUsesTLSAndOneEnvelope` |
| Status credentials reveal availability only for their authorized products. Topology remains restricted and expired credentials stop authenticating. | `TestStatusRoleScopesProductsAndRejectsExpiry` |
| Alert routing matches application, environment, node group and severity with independent observer subscriptions and optional filtering of unconfirmed closures. | `TestSeverityAndApplicationRoutesIncludeExplicitObserverEvents` |
| A target-group notification identifies the active observers and closes only after the last eligible observer's incident ends. | `TestSameDeclaredTargetGroupsObservationsUntilLastClosure` |
| A declared dependency can hold an outage notification across restart. Release requires the dependent failure to remain current. | `TestDependentIncidentWaitsBehindFreshSameObserverFailure` |
| Reminders require fresh unresolved evidence. A brief reopen inside the cooldown emits neither transition, and a sustained reopen eventually notifies. | `TestNotificationRepeatsFreshFailureAndCoalescesQuickFlaps` |
| Local auth management adds, lists and revokes named tokens. Listing shows stored metadata and hashes without revealing bearers. | `TestAuthCLIAddsListsAndRevokesByName` |
| A live collector backup publishes the captured checkpoint and identity as a standalone copy while the live writer continues taking samples. | `TestLiveCollectorBackupPreservesCapturedState` |
| An on-demand backup uses the running collector's configured destination and returns a receipt after publishing its snapshot. | `TestBackupCommandUsesTheRunningCollectorsDestination` |
| A Windows virtual service account completes backup and replica requests in its own data directory under an administrator's private parent directory. | `TestWindowsSCMIPC` (elevated Windows runner) |
| Offline replica backfill preserves original sample IDs and times, rejects expired history, and is idempotent on retry. | `TestHistorySyncBackfillsRetainedObservationsIdempotently` |
| Topology, credentials, profile and language support environment defaults. Explicit flags keep precedence. | `TestConfigAndCredentialsEnvironmentDefaults` |
| JSON comments preserve offsets. Structured validation identifies semantic fields without printing their private values. | `TestJSONCommentsAndSemanticFieldDiagnostics` |
| Local topology fragments resolve references across files under a confined directory and reject duplicates. Transferred configurations remain self-contained. | `TestLocalTopologyIncludesMergeReviewedFragments` |
| Profile lifecycle commands preserve credentials privately. Shell completion generates offline suggestions for nested commands. | `TestProfileLifecycleDoesNotPrintCredentials`, `TestShellCompletionUsesOfflineCommandSuggestions` |
| An unsuccessful update restores the prior healthy binary and leaves the version floor at the last healthy release. The signed catalog lifetime stays bounded by trusted local policy. | `TestHelperFailedHealthRestoresBinaryWithoutRestoringData`, `TestCatalogLifetimeCanBeBoundedByLocalPublisherRoot` |
| SSH defaults and Compose published ports produce paused candidates. Reapplying an identical inventory keeps the existing topology intact. | `TestImportCandidates`, `TestInventoryMergeIsPausedAndIdempotent` |

## Opt-in management regressions (1.7.0)

These cases use isolated files, loopback TLS, synthetic credentials and signed
test releases. The Linux service case additionally requires an explicitly
disposable systemd VM; normal `go test` skips privileged lifecycle changes.

| Scenario and invariant | Automated evidence |
| --- | --- |
| No capability is enabled by missing fields, initialization or enrollment; config/update gates remain independent | `TestDefaultOffAndIndependentGates`, `TestManagementCLIInitialPolicyAndCredentialArePrivateAndDefaultOff` |
| Unknown/case-alias/duplicate JSON fields and alternate public-key encodings cannot bypass strict policy or signature thresholds | `TestStrictJSONAndPolicy`, `TestPublicKeyEncodingCannotDuplicateThresholdIdentity`, `FuzzStrictEnvelope` |
| Observation credentials never acquire control-plane powers; signed command identity, role, domain and session remain scoped | `TestControllerRefusesObservationCredentials`, `TestCommandAuthenticationAndScope`, `TestSignatureDomainAndThreshold` |
| Idle unauthenticated peers count against the controller connection budget before TLS/authentication; closing a connection releases exactly one slot | `TestControlListenerBoundsUnauthenticatedConnections` |
| Accepted sequence floors and exact prepared receipts survive restart; tampered cached bytes are not executed | `TestDurableReplayAndPreparedBinding`, `TestBlobIntegrityAndSymlinks`, `TestControllerAgentConfigurationTransaction` |
| A crash after accepting configuration produces a terminal interrupted receipt without changing the committed topology or replay floor; completed receipts can be retried after expiry/session rotation under status-only permission without executing unknown commands | `TestAgentRestartTerminatesInterruptedConfiguration`, `TestAgentReportsCompletedReceiptAfterCommandExpiry` |
| A fresh local acceptance session can cancel a staged deployment or reissue its undelivered cancellation without authorizing the old preparation | `TestCancelPreparedDeploymentAfterSessionRotation` |
| Failed publication restores the exact blob index and permits orphan collection; an older deployment's healthy receipt cannot authorize replacing a pending update | `TestControllerFailedMutationRestoresBlobBudget`, `TestUpdatePublishRequiresReceiptForCurrentCommand` |
| Slow authenticated request bodies and response consumers do not hold the fleet state lock | `TestControllerSlowBodyDoesNotBlockOtherNodes`, `TestControllerSlowResponseDoesNotBlockOtherNodes` |
| Scheduler authorization reuses an unchanged trusted grant while atomic replacement, changed policy paths and another topology invalidate it; dial restrictions refresh at the same boundary | `TestManagedGuardRefreshesConstraintsAndTopology`, `BenchmarkManagedGuard` |
| Observer projection preserves contracts while removing unrelated secrets; source credential references cannot be rebound even when a measurement contract is unchanged | `TestProjectionPreservesOwnContractAndRemovesOtherSecrets`, `TestConstraintsRejectDestinationAndSecretRebinding`, `TestExternalCredentialReferenceIsAuthorizationNotMeasurement` |
| Actual dial addresses obey local grants; denial through TCP/HTTP/DNS and adapter wrappers remains a monitor error, never a target outage | `TestManagedDialEnforcesActualAddress`, probe network-policy tests |
| Changed contracts require complete inventory, all-node preparation/drain, then both collectors before workers; quarantine, including while the scheduler stops, or lease expiry resumes the old schedule | `TestCoordinatedContractChangeRequiresDrainedWorkersAndActivatedCollectors`, `TestPauseExpiresAndQuarantineAbortsDrain`, `TestQuiesceDetectsQuarantineWhileSchedulerStops` |
| A failure after state rename never makes the runtime silently revert behind its committed pointer; pre-commit and post-commit audit faults remain distinguishable | `TestCheckpointDistinguishesCommitFromAuditFailure` |
| Exact stable immutable release identity, publisher signatures, current catalog and closed archive membership are mandatory | `TestOfficialReleaseResolutionAndPrereleaseRejection`, `TestManifestAndCatalogTrust`, `TestArchiveClosedMembersAndHashes`, `TestDownloadAddressPolicy` |
| Publication requires all six matching archives, an uploaded matching signature and exact commit; key/catalog rotations preserve prior security floors | `TestPublisherDraftRequiresAllArchivesAndMatchingSignature`, `TestRootRotationRequiresBothKeys`, `TestCatalogRefreshPreservesExpiredPolicyWithoutInstallingFromIt` |
| Helper preparation does not stop the service; activation is idempotent; failed candidate health restores only the binary, preserving acknowledged data | `TestHelperVerifiedUpdateAndIdempotency`, `TestHelperFailedHealthRestoresBinaryWithoutRestoringData`, `TestHelperCrashRecovery` |
| Disk/audit failure does not suppress an attempted authenticated binary recovery or produce a healthy receipt | `TestHelperAuditFailureDoesNotPreventBinaryRecovery` |
| An exhausted activation deadline cannot consume the recovery budget or prevent the authenticated old executable from restarting | `TestHelperRecoveryHasIndependentDeadline` |
| Changed runtime configuration, staged bytes, registration or acceptance blocks activation; mutable helper/data paths cannot overlap authority/executables | `TestUpdateRefusesChangedRuntimeConfiguration`, `TestHelperDisableAndStagingTamper`, `TestHelperRegistrationCannotBeRetargetedAcrossRestart`, `TestHelperRegistrationRejectsOverlappingMutablePaths` |
| Updating local policy or revoking controller/publisher authority during release resolution prevents service stop and binary replacement | `TestHelperRechecksLocalAuthorityBeforeStoppingService` |
| Re-requesting the installed version checks digest and completes without restart; a modified binary is an integrity error | `TestHelperCurrentVersionIsVerifiedNoOp` |
| Canary advancement uses controller-observed health, requires fresh peers and stops after failure; readiness cannot enable against another installation's helper | `TestUpdateCanaryUsesControllerObservationAndStopsAfterFailure`, `TestLinuxHelperReadinessBindsRootPeerAndInstallation` |
| Maintenance windows require an explicit timezone and reject repeated DST minutes, including half-hour transitions | `TestUpdatePolicyWindowAndDowngrade` |
| Service-owned runtime files cannot turn privileged health reads into symlink/FIFO reads or forge an unbounded lease | `TestLinuxRuntimeRecordRejectsLinksFIFOsAndInvalidLeases` |
| Recovery-copy handoff keeps its root directory private until all privileged traversal is complete and changes file ownership through no-follow descriptors | `TestLinuxRecoveryHandoffKeepsPrivateGateUntilTraversalCompletes` |
| Real Linux service stop/start, unprivileged recovery rehearsal and `/proc` digest checks succeed; injected candidate health failure restores the real previous service | `TestLinuxSystemdUpdateAcceptance` (opt-in disposable VM; synthetic release source) |

The remaining public-release and platform gates are recorded in
[MANAGEMENT.md](MANAGEMENT.md) and the [implementation record](REMOTE-MANAGEMENT-PLAN.md#implementation-record).

## Existing observation scenarios

This document lists the finite, verifiable scenario contracts for version 1.7.2, deliberately avoiding unsubstantiated claims that "all conceivable network failure scenarios are verified." The unit and integration test cases below reproduce software mechanics under controlled conditions; live operational deployments require separate hardware acceptance per [ACCEPTANCE.md](ACCEPTANCE.md). Automated execution evidence is produced by `scripts/verify.py` and published as a CI artifact.

| Scenario and Invariant | Automated Test Evidence |
|---|---|
| Beszel latest-sample reads skip historical counts and accept PocketBase's unknown totals for both populated and empty lists; multiple systems retain separate identities and a later system failure discards all reports | `TestLatestResourceReadSkipsHistoryCount`, `TestMultipleSystemsKeepBindingsAndFailAtomically`; `scripts/accept_beszel.py` verifies count-free queries against the pinned official Hub |
| Beszel authenticated responses cannot publish a token fragment as a sample ID; JSON case aliases cannot override canonical record fields, and invalid Unicode escapes cannot alter hashed filesystem identities while valid Unicode and case-sensitive device names remain distinct | `TestBeszelCredentialFragmentsCannotBecomeSampleIDs`, `TestBeszelCaseAliasesCannotOverrideProtocolFields`, `TestBeszelUnpairedUnicodeCannotChangeFilesystemIdentity` |
| Beszel accepts only canonical PocketBase/RFC3339 timestamps with supported precision and representable UTC years; negative underflow cannot become a known zero, and valid 512-core arrays do not discard supported aggregate resource fields | `TestBeszelSampleTimeRejectsNonCanonicalWireForms`, `TestBeszelSampleTimePreservesSupportedPrecisionAndOffset`, `TestBeszelNegativeUnderflowCannotBecomeKnownZero`, `TestBeszelLargePerCoreArrayDoesNotDiscardMappedResources` |
| Beszel TLS verifies the configured CA and hostname before sending credentials, pinned addresses retain Host/SNI, ambient proxies are ignored, and an explicit proxy failure cannot fall back to a direct connection | `TestBeszelPlaintextLoopbackPolicyRejectsRoutingAliases`, `TestBeszelProductionTLSAndExplicitRouteProtectCredentials` |
| Beszel uint64 memory above 2^53 survives public collector HTTP and typed monitor-stream decoding; a normalized report beyond its configured limit fails the entire production collection | `TestBeszelPreciseMemorySurvivesCollectorHTTPAndMonitorWire`, `TestBeszelNormalizedReportBudgetFailsProductionCollection`; `BenchmarkBeszelRuntimeCollect` measures full normalization with primary, 16-extra-disk and 48-disk responses |
| Beszel resources use the production source registry, exact read-only PocketBase queries and raw Authorization tokens; CPU, GiB capacities, independent memory/root-disk percentages and additional filesystems survive runner/outbox/API/store/monitor delivery | `TestResourceProtocolQueryAndAuthoritativeValues`, `TestBeszelProductionRegistryThroughRunnerOutboxAPIStoreAndMonitor` |
| Beszel missing, null, malformed, negative and overflowing fields remain unavailable; valid zero survives; used capacity greater than total is invalid before byte rounding; uint64 memory values above 2^53 remain exact and a present `mem` never falls back to legacy capacities | `TestPercentMissingZeroInvalidAndIndependent`, `TestLegacyGiBRoundingAndBounds`, `TestUsedOverTotalIsInvalidBeforeByteRounding`, `TestPreciseMemoryArrayKeepsUint64AndPrecedence`, `FuzzBeszelResourceDecode` |
| Beszel accepts only a matching system's latest raw 1m record with a valid record identity and timezone-bearing creation time; repeated samples do not become fresh, conflicting identities cannot replace data, and late samples do not overwrite newer evidence | `TestResourcePageIdentityMetadataAndTimeAreStrict`, `TestBeszelRepeatedNewConflictingAndLateSamplesKeepTheirOwnTime` |
| Beszel system metadata timestamps and collection latency cannot become health-sample time or application latency; paused, pending and unfamiliar reported statuses stay unknown | `TestSystemsStatusNeverBorrowsMetadataTimeOrLatency` |
| Beszel filesystem IDs and order are stable without exposing arbitrary authenticated labels; duplicate JSON keys, oversized structures and disk/field budgets fail explicitly without silently dropping disks | `TestFilesystemIdentityIsStableAndNeverReflectsNames`, `TestMalformedStatsAndCollectionBoundsFailClosed` |
| Beszel verifies every object/report and reserves all reads before credential lookup; cancellation, bad content types, response overflow, authentication failure and a later request failure cannot return a successful partial collection or reflect credentials | `TestRequestAndPageBudgetsArePreflighted`, `TestContentTypeTokenAndResponseBounds`, `TestCancellationAndMultiReportFailureAreAtomic`, `TestHTTPFailuresAndErrorsCannotReflectSecrets` |
| Beszel source failures do not become target outages or refresh prior evidence; redirect targets receive no credential, response size is bounded by the production transport, and cancellation interrupts an outstanding read | `TestBeszelUnauthorizedIsSourceFailureAndDoesNotRefreshData`, `TestBeszelProductionTransportRejectsRedirectAndOversizedBody`, `TestBeszelProductionTransportHonorsContextCancellation` |
| Beszel reports retain deduplication and deadlines across collector checkpoints, outbox reopen and replay; expired resources disappear from selected values | `TestBeszelCheckpointOutboxReopenReplayAndExpiry` |
| Structured judgments never outlive their original evidence; refreshed unknown evidence cannot revive an expired healthy node or service, and nested observers retain their own evidence deadlines | `TestStructuredRowsKeepOriginalEvidenceDeadline`, `TestServerObserverEvidenceExpiresIndependently` |
| Server card service judgments expire with transitive service and path evidence | `TestServerTransitiveDependencyDeadline` |
| Stale host readings lose only their numbers; typed and JSON readers retain card identity and sample times, while nested observer evidence expires independently | `TestServerResourceExpiryPreservesCard`, `TestServerObserverEvidenceExpiresIndependently` |
| Scoped file and attached feeds retain known observer judgments and heartbeat liveness without inventing unprovided verdicts | `TestScopedPanelPreservesKnownObserverEvidence`, `TestMonitorScopedClientPublishesObserverVerdicts` |
| Every callback owns its limits and nested evidence without changing the running request | `TestStreamCallbackOwnsEveryFrame` |
| A replacement's real collector project guard keeps the old stream running, including when the complete observer snapshot is foreign; pending preparation keeps publishing and joins on cancellation, and a first read that exceeds its five-second budget commits unavailable evidence rather than a partial result | `TestForeignCollectorReplacementKeepsPreviousRequest`, `TestPendingReplacementKeepsPublishingAndJoinsOnCancel`, `TestPreparationBudgetCommitsUnavailable` |
| JSON escaping cannot turn an invalid request into a fatal oversized error frame; subsequent requests and orderly EOF still work | `TestInvalidRequestCannotOverflowErrorFrame`, `TestMonitorStreamProtocol/escaped_invalid_request_cannot_end_stream` |
| Summary liveness changes bypass cadence; shared card state matches topology rows, and golden normalization preserves sample-to-deadline intervals | `TestSummaryLivenessBypassesCadence`, `TestCardNodeStateMatchesTopology`, `TestGoldenNormalizationPreservesDeadlines`; `BenchmarkServerPanels` measures large-panel allocation and runtime |
| Streaming requests replace atomically; rejected requests keep the active configuration, oversized lines recover, EOF and signals stop with no values, and a closed stdout exits 0 | `TestMonitorStreamProtocol`, `TestStreamReplacementErrorsAndCancellation`, `TestAllErrorsLeaveRunningRequest`, `TestRequestLineBoundsAndRecovery`, `TestFrameBoundWriteAndFlush` |
| Structured monitor values match the terminal's verdict, counts, observer scopes, attention order, application groups and server resources; paused and maintenance are subsets of unknown, and collection sizes stay bounded | `TestMetricsAgreeWithView`, `TestSummarySubsetsAndHealthVocabulary`, `TestRichResourcesWithholdOldNumbers`, `TestMetricCollectionBoundsAndTopologyOrder`, `TestPreviewGoldenFrames` |
| Nested resource freshness and observer health changes bypass display cadence even when a structured row keeps the same aggregate health | `TestNestedHealthTransitionsBypassCadence` |
| Monitor summary and delivery healths use up/degraded/down/unknown; reader clock tolerance is five minutes, and nested callback evidence is owned by each reader | `TestSummarySubsetsAndHealthVocabulary`, `TestReaderFutureClockBounds`, `TestHubOwnsNestedEvidence` |
| Native macOS host counters use a 200 ms CPU window and bounded process reads; available memory counts speculative pages once, matching the previous vm_stat basis, and RSS is read only for configured names | `TestDarwinCounterFixtures`, `TestDarwinCPUCachedTicksRetry`, `TestDarwinNativeHostMatchesRunningProcess`, `TestDarwinNativeCountersAgainstSystemTools` |

| TUI fuzz input can open Settings and save without changing the user's saved startup preferences; tests write only to their own temporary files | `TestRenderingFuzzPreservesUserPreferences`, `FuzzDecoderAndRendering/seed#2` |
| A native client upgrade, dry-run, rollback and reinstall retain the user's saved display preferences byte-for-byte in an isolated OS config directory | `scripts/accept_release_upgrade.py` (opt-in native execution with supplied previous/candidate binaries and test CA) |
| Probe elapsed time retains a monotonic reading across simulated backward and forward wall-clock steps; sample timestamps remain UTC and otherwise valid observations stay within the collector's duration bounds | `TestProbeDurationSurvivesWallClockSteps` (injected elapsed-clock model; does not change the system clock) |
| Host resource charts keep each check's samples once, in order and only under its newest contract; history is read once per host check after the selected check's samples; cards, check evidence and node details chart readings on a fixed scale with limits and withhold values that are not current | `TestTrendsKeepNewestSamplesUnderOneContract`, `TestTrendsReadHistoryOnceAndTakeSnapshotSamples`, `TestSamplerReadsHostHistoryAfterTheSelectedCheck`, `TestServerCardResourcePanels`, `TestHostCheckEvidenceChartsResources`, `TestNodeEvidenceChartsLocalResources`, `TestResourceCharts` |
| Every built-in host and router has its own resource observer and independent counters; resource scenarios affect the named node only, dead workers stop reporting, and cards hide cached/stale/error readings without treating resource telemetry as remote-response proof | `TestBuiltinPreviewHasResourcesForEveryMachine`, `TestBuiltinResourceScenariosAffectOneNodeAndStopWithItsWorker`, `TestServerCardsShowOnlyCurrentLocalResources`, `TestFullPreviewServerCardsDisplayHostResources` |
| Host resource preview generates deterministic bounded counters without host reads; configured thresholds decide policies, scenario changes recover through observations, history matches current evidence and local telemetry never proves remote availability | `TestHostPreviewSyntheticCountersAndPolicies`, `TestHostPreviewTransitionRecoveryAndConfiguredThresholds`, `TestHostScenariosRequireActiveResourceChecks` |
| Local host resources remain reported telemetry; confirmed thresholds produce policy incidents, read errors remain monitor errors, process snapshots exclude zombies from matches, and host option changes invalidate old samples | `TestHostAssertionsAndDeliverableEvidence`, `TestHostReadErrorsNeverBecomeTargetFailures`, `TestHostConfigurationAndMeasurementContract`, `TestHostRejectsRemoteAttributionAndInvalidOptions`, `TestLinuxCPUAccountingAndReset`, `TestLinuxMemoryAccounting`, `TestLinuxProcessSnapshotAndDisappearingProcess`, `TestDarwinHostOutputFixtures` (macOS fixtures, not native execution), `TestLinuxHostNativeSampling` (Linux only), `TestHostWorkerIngestionAndCLIRead` (native Linux or macOS) |
| Native host and virtual containers can share IP addresses while maintaining distinct asset identities; loopback endpoints must bind to specific observers | `TestConfigIdentityAndStrictDecode`, `TestConfigRejectsBrokenTopology`, `TestDefaultTimingAndScope` |
| Malformed references, duplicate IDs, dependency / parent-child / candidate routing loops, and invalid port/timing/protocol combinations must be rejected at validation | `TestConfigRejectsBrokenTopology`, `FuzzDecodeTopology` |
| Changing test URLs, methods, assertions, timeouts or proxies produces a new measurement contract for that check; historical metrics cannot blend into it, while edits that measure nothing new keep a check's samples, state and incident ID | `TestRedactionIsDetachedAndRevisionChangesWithMeasurement`, `TestHeartbeatDoesNotRefreshCheckAndForeignContractIgnored`, `TestContractsSurviveEditsThatMeasureNothingNew` |
| A collector and a worker reload on SIGHUP: an edit that measures nothing new keeps every sample counting, even from a worker on the old file; a changed contract is refused from that worker until it reloads; a broken file or another project is refused and the running topology kept; tokens and the snapshot cache follow a reload; a request is served under the tokens and topology that admitted it, so a batch a revoked token was still sending is refused for its worker to send again, and a viewer admitted before reads nothing of the topology loaded after | `TestServeAndWorkerReloadOnHangup`, `TestReloadSwapsTopologyAndTokens`, `TestSetCurrentFollowsAReload`, `TestARequestIsServedUnderTheTokensThatAdmittedIt` |
| An observer says whether its executor measures what the collector counts (by contract digest, or by revision for 0.3 workers), and one that is alive but outdated needs attention; endpoints carry the state of the checks that target them; schema 2 clients ignore fields added later and pass over collectors of another release | `TestObserversSayWhetherTheyMeasureTheCurrentTopology`, `TestOutdatedObserverNeedsAttention`, `TestCollectorsOfAnotherReleaseArePassedOver`, `TestServeAndWorkerReloadOnHangup` |
| Viewers see only public revisions and contracts; a private-only change still invalidates old samples; a 0.3 worker's schema 1 batch counts while its revision is current, and its queued items travel apart from schema 2 ones | `TestViewerContractsDoNotExposePrivateExecutionIdentity`, `TestSchemaOneBatchCountsWhileItsRevisionIsCurrent`, `TestQueuedSchemaOneItemsTravelApart`, `TestBatchValidationContract` |
| Multiple failures from a local observer toward a transit gateway while cloud observers observe success: aggregate by observer; do not assert whole-server outage or blanket network drop | `TestSourceScopedFilteringNotServerDowntime` |
| TCP connection establishment (TCP accept) does not prove remote application health or proxy chain integrity | `TestTCPAcceptAndReportedTelemetryNotHostProof`, `TestStreamEvidenceIsProtocolSpecific`, `TestRuntimeSelectionAndTCPAcceptNeverProvePathRecovery` |
| Service outages, path failures, unmonitored registered entities, and transitive dependency impacts are reported distinctly | `TestServiceDependencyImpactAndRemarks`, `TestEveryTabFrameBoundsAndDetails` |
| An endpoint is judged by the same rule as a service or node: one whose only check is degraded reads degraded, not unknown, on the Topology tab and on its server card, and unknown in a cached view | `TestEndpointHealthFollowsTheEngine` |
| A confirmed failure stands until its check recovers, however long ago the samples that confirmed it were taken: through history capacity, retention, checkpoints and restarts, and under thresholds edited since, as if every sample were still held; the ledger keeps its incident open; a check that now measures something else starts afresh | `TestCarryJudgesAsTheSamplesItHolds`, `TestCarryKeepsAnIncidentThatNeverRecovered`, `TestConfirmedFailureOutlivesTheSamplesThatConfirmedIt`, `TestCarriesFollowTheContract`, `TestLedgerKeepsAnIncidentWhoseSamplesAreGone` |
| Failure thresholds, recovery thresholds, sampling gap resets, stale timeouts, and monitor-side errors are handled independently | `TestConfirmationRecoveryFreshnessAndMonitorErrors`, `TestOutOfOrderAndGapDoNotFabricateConfirmation`, `FuzzStateNeverPromotesExpiredSample` |
| Observer heartbeats do not refresh stale check results; an observer going offline does not mark remote assets down | `TestHeartbeatNotANewMeasurement`, `TestStoppedObserverIsUnknownNotMassOutage`, `scripts/smoke.py` |
| Passing HTTP transport fallbacks while proxy authentication fails must not conflate the fallback response with proxy tunnel success | `TestProxyFailureDoesNotFallbackDirect`, `TestSOCKSRemoteDNSAndAuthenticationRejection`, `TestStreamEvidenceIsProtocolSpecific` |
| An answer from an edge in front of an origin, even an error page such as Cloudflare's 521, proves the edge only, whatever it says of where the answer came from; the origin counts only a check of its own, and an answer through the edge is no evidence against the origin's failure; edge headers are recorded as reported, bounded labels | `TestEdgeAnswersDoNotProveTheOrigin`, `TestHTTPRecordsTheEdgeThatAnswered`, `TestEdgeFactsFromEachNetworkAndUntrustedValues`, `TestEdgeAnswersForTheOriginBehindIt` |
| A Cloudflare challenge page is recorded as the closed word `edge_mitigation: challenge` and survives a secret request while the free edge labels are withheld; when several checks aggregate, the challenge is attributed only to the request that saw it, the evidence line names it and the incident draws the conclusion; 520, 525, 526 and 530 incidents say what the edge reports and keep the origin's own state unestablished | `TestHeaderFacts`, `TestMitigationVocabulary`, `TestHTTPRecordsTheEdgeThatAnswered`, `TestHTTPSentASecretCannotEchoItThroughCfMitigated`, `TestChallengePageBecomesTheIncident`, `TestEdgeAnswersDoNotProveTheOrigin`, `TestEdgeAnswerNamesEdgeEvidence`, `TestCheckEvidenceNamesAChallenge`, `TestEdgeFactsCompatibilityBeforePackageSplit` |
| A Cloudflare Access login redirect is recorded as the closed word `edge_access: login_redirect` only from a 302, 303 or 307 redirect whose host ends in `.cloudflareaccess.com`, never from the URL itself, and survives a secret request while the free edge labels are withheld; when several checks aggregate, the login is attributed only to the request that saw it; when the response names Cloudflare, the evidence line says `· Access login` and the incident says Access asked for a login; 403 and 429 without it keep their status doubt | `TestAccessFacts`, `TestHTTPRecordsCloudflareAccessLogin`, `TestEdgeAnswersDoNotProveTheOrigin`, `TestChallengeOutranksAccess`, `TestEdgeAnswerNamesEdgeEvidence`, `TestCheckEvidenceNamesAnAccessLogin` |
| Cloudflare's `cfL4` `Server-Timing` entry is recorded as the colo's own reading of the connection (TCP or QUIC) that carried the response: `edge_rtt_ms` and `edge_min_rtt_ms`, read as microseconds from the live capture and recorded in whole milliseconds rounded to the nearest, `edge_retrans` and `edge_lost` counts, and the closed word `edge_proto` (`TCP` or `QUIC`); the entry's identifier, byte counters, window, rate and timestamp are dropped, a malformed field never discards the others, the combined header values are bounded at 2 KiB, only an exact `cfL4` entry on a response that names Cloudflare is read, and the five facts survive a secret request while the POP and HTTP status do not, so a purely numeric credential can appear in the counts by design | `TestServerTimingFacts`, `TestServerTimingIntegersAndRounding`, `TestServerTimingByteLimit`, `TestServerTimingCapture`, `FuzzServerTimingFacts`, `TestHTTPRecordsCloudflareEdgeRTT`, `TestHTTPSecretNumericCountsSurvive`, `TestHTTPDistinguishesEdgeRTTFromMinRTT`, `TestHTTPDoesNotReadServerTimingWithoutCloudflare`, `TestEdgeAnswerNamesEdgeEvidence`, `TestCheckEvidenceNamesEdgeRTT` |
| Cloudflare's `/cdn-cgi/trace` body is parsed only when both the `fl` and `colo` keys are present and only up to 4 KiB; the WARP, Gateway, HTTP and TLS words are kept only in their closed vocabularies, the colo and client country only by their three- and two-letter shapes, repeated keys keep the first occurrence, and the hostnames, agent string, timestamps and remaining lines are dropped; a body over 4 KiB is not read as a trace, including its unconditional `exit_ip`, while `expected_exit` keeps its own exit parser; the facts are peer-reported labels that prove no route or origin | `TestTraceFacts`, `TestTraceByteLimit`, `TestHTTPTraceOverByteLimit`, `FuzzTraceFacts`, `TestHTTPReadsCloudflareTrace` |
| A trace check on a secret request keeps the closed `trace_warp`, `trace_gateway`, `trace_http` and `trace_tls` words, withholds `trace_colo`, `trace_loc` and `exit_ip`, and still compares a declared colo list so `colo_mismatch` fires without the colo being stored; a peer that echoes the secret through the colo, country, agent or hostname cannot reach the observation | `TestHTTPTraceWithheldOnSecretRequest`, `TestHTTPTraceSecretCannotEcho`, `TestHTTPExpectedTracePolicy` |
| A trace line the body did not report is never a policy violation: a declared WARP, Gateway or colo that could not be compared leaves the sample `ok`, and its detail names the missing field or fields, or says the body was not a trace; a reported value outside the declaration is `policy` stage `trace_assert`, evaluated only after the ordinary assertions and `expected_exit` have passed | `TestHTTPExpectedTracePolicy`, `TestHTTPTracePolicyRunsAfterAssertions` |
| An observer's newest fresh trace sample is shown as one reported line on its Observers row, naming only the WARP and Gateway fields the trace reported; a stale, absent or non-trace sample leaves the row unchanged | `TestObserverRowShowsNewestFreshTrace` |
| A reported colo is drawn, not proven: a fresh check whose endpoint reaches an edge and whose last sample says `edge_pop` places a `colo` node at Cloudflare's coordinates, with a hop from the observer node that saw it and a hop to the edge pill, and both claim only what the check claims — carried when it passed, affected when it failed; stale, paused, cached and withheld samples, a malformed code, a non-Cloudflare provider and Vercel's region place nothing, a well-formed unknown code floats unplaced, one map draws at most 32 colo nodes, and they count against its node and edge budgets; a reported colo is drawn hollow (`◌`, in a muted green when carried) on every map with `◌ reported colo` and `┈ reported colo` in the legend, and a site or card is named by its declared nodes' place, the colo's city naming it only when none does | `TestGraphPlacesTheColoAnEdgeReported`, `TestGraphColoFailureIsAffectedNotDown`, `TestGraphColoForAWorkerOnTheEdge`, `TestGraphIgnoresColosNotFreshlyReported`, `TestGraphUnknownColoFloatsAndDeduplicates`, `TestGraphCapsColoPseudoNodes`, `TestGeoCountsColoPseudoNodesAgainstTheBudget`, `TestGeneratedColosMatchTheirSnapshot`, `TestEdgePopUsesCloudflaresOwnLocations`, `TestSignalMarkKeepsReportedColosHollow`, `TestMapsDrawReportedColosHollow`, `TestGeoSiteOfOnlyColosIsHollow`, `TestSiteTitleIsNotSpelledTwiceByAColo` |
| The colo table is reproducible from its saved capture: the header's source, date, count and SHA-256 match the snapshot, the table is sorted without dropped or repeated codes, and the checked-in file is what the capture generates | `TestGeneratedColosMatchTheirSnapshot`, `scripts/test_gen_colos.py` |
| Edge header parsing matches the frozen pre-package-split implementation for all provider combinations, malformed labels, repeated headers and unknown providers; inputs and output maps remain independently owned | `TestEdgeFactsCompatibilityBeforePackageSplit`, `FuzzEdgeFactsCompatibility` |
| Ingress, transit, and egress hops connect in sequential order; candidate routes represent alternative paths rather than additional hops | `TestRealThreeHopConnectSOCKSConnect`, `TestPathCandidatesAndNotesAreNotFabricatedHops` |
| External black-box proxy pools remain internally unobservable; unknown routing groups, nested proxies, or reference loops must not fabricate deterministic hops | `TestProxyGraphCyclesUnknownGroupsAndOpaqueProvider` |
| `dialer-proxy` chains expand recursively in proper order; unverified routing hops are marked as reported telemetry | `TestMihomoReadsOnlySafeEndpointsAndExpandsDialerProxy`, `TestFallbackSelectionNotEndToEndRecovery` |
| A change in routing group selection without end-to-end verification cannot declare end-to-end service restoration | `TestFallbackSelectionNotEndToEndRecovery`, `TestRuntimeSelectionAndTCPAcceptNeverProvePathRecovery` |
| Primary path fails while candidate path succeeds: report candidate availability and degraded redundancy, but do not claim production traffic has rerouted | `TestFallbackSelectionNotEndToEndRecovery`, `TestPathCandidatesAndNotesAreNotFabricatedHops` |
| Runtime routing mode drifts from expected rule mode; provider member drift; historical test URLs and sample times are never rewritten | `TestMihomoModeProviderDriftAndAPIAuth`, `TestMihomoReadsOnlySafeEndpointsAndExpandsDialerProxy` |
| Disallow calling side-effecting delay benchmarks, exhaustive connection dumps, or administrative APIs under the guise of safe read requests | `TestMihomoForbiddenReadAndUnknownSchema`, `TestRolesAndNoManagementSurface` |
| HTTP connectivity succeeds but egress IP violates policy constraints: report policy failure while preserving connectivity facts | `TestHTTPAssertionsAndExitPolicy`, `TestProxyGraphCyclesUnknownGroupsAndOpaqueProvider` |
| HTTP status codes, body regex, headers, body size limits, redirects, cancellation, and new connection streams are evaluated individually; size limits count the bytes a peer sends, as no client asks for or decodes compression, so a stream of compressed nothing runs a probe's, a Mihomo read's or a collector read's budget out at once | `TestHTTPAssertionsAndExitPolicy`, `TestHTTPNewClientStreamAndCancellation`, `TestHTTPRedirectNeverForwardsCredentials`, `TestCompressedNothingRunsOutTheBudget` |
| TLS certificates and hostnames must be strictly verified; pinned dial IPs preserve original Host and SNI | `TestTLSVerificationAndPinnedDialAddress`, `TestHTTPSConnectVerifiesOuterCertificate` |
| A probe's TLS, its own or an https-connect hop's, offers only classical key exchanges, so a path that never delivers a ClientHello over a kilobyte does not make a healthy service look down | `TestProbeClientHelloCrossesAPathThatDropsLargeOnes` |
| A configured `Host` request header is the Host the server receives, and only a value Go will actually send is accepted: reg-name, IPv4 or bracketed IPv6, with an optional 1..65535 port, never raw IDN, quotes, unbalanced brackets, unbracketed IPv6 or an empty/out-of-range port | `TestHTTPSendsTheConfiguredHost`, `TestRequestSettingsAreAcceptedAsWritten`, `TestHostHeaderRule` |
| A `bind_ip` keeps its IPv6 zone; one whose zone names no interface here is a monitor error, and the check never measures from another address | `TestBindToAMissingInterfaceNeverProbesFromAnother`, `TestBindKeepsTheZone` |
| Local unprivileged execution, unavailable local bind IPs, and missing credential configs report monitor errors rather than target outages | `TestLocalBindFailureIsMonitorError`, `TestHTTPMissingSecretAndNoAmbientProxy`, `TestICMPCorrelationPermissionAndBudget` |
| Immune to ambient `HTTP_PROXY` environment pollution; proxy failures never fall back to direct connections; SOCKS domain resolution occurs on the proxy | `TestTokenEnvAndNoEnvironmentProxy`, `TestHTTPMissingSecretAndNoAmbientProxy`, `TestProxyFailureDoesNotFallbackDirect`, `TestSOCKSRemoteDNSAndAuthenticationRejection` |
| Malformed CONNECT/SOCKS frames, authentication downgrades, read/write timeouts, and string length budgets are bounded | `TestMalformedProxyResponsesAndBudgets`, `TestProxyCancellationIsBounded`, `TestSOCKSAddressEncoding`, `FuzzSOCKSAddress` |
| Initial SSH jump hop enforces strict host-key validation, rejects interactive shells, disables ambient agent sharing, and closes stdio cleanly | `TestSSHJumpProcessBridgeAndStrictArguments`, `TestSSHBinaryLookupFailure` |
| Reverse port forwarding checks must evaluate the service behind the tunnel; local services and forwarded ports represent distinct check scopes | `TestDefaultTimingAndScope`, `TestServiceDependencyImpactAndRemarks`, `TestOnceRealLocalHTTP` |
| Bootstrap DNS circular dependencies with proxies are rejected; UDP DNS validates txid/questions, truncates to TCP, and bounds CNAME recursion | `TestConfigRejectsBrokenTopology`, `TestDNSUDPAndTCPFallback`, `TestDNSParserCNAMEAndCompressionBudgets` |
| DNS AAAA queries, disallowed address sets, NXDOMAIN responses, and malformed packets are handled deterministically | `TestDNSAAAAAllowlistMismatchAndNegativeResponses`, `FuzzDNSPacket` |
| DNS over TLS and DNS over HTTPS are transports, not a different answer: the same transaction ID, question, parser and `expected_ips` assertion decide every transport, `dns_transport` names `dot` or `doh`, and an IP DoT target needs `server_name`; stream DNS follows the proxy path and UDP with a proxy is refused | `TestDNSDoT`, `TestDNSDoH`, `TestDNSExplicitTCP`, `TestDNSDoTRefusals`, `TestDNSTransportRequiresStreamForProxyChain` |
| A DNS check sends no query string and no credential: DoH posts the wire question with `application/dns-message` Content-Type and Accept, and a target with a query, userinfo or fragment is refused | `TestDNSDoH`, `TestDNSTransportValidation` |
| An answer the monitor cannot attribute or read within its budget is a monitor error, not proof the resolver is down: a wrong transaction ID is `unexpected_transaction_id` (stage `dns_answer`, local) on every transport, the UDP path included, where before 1.4.0 it was the failed check `invalid_or_negative_answer`, and a DoH body over 64 KiB is `response_too_large`; a non-200 status, wrong content type, truncated or negative answer stays a failed answer | `TestDNSDoHRefusals`, `TestDNSDoTRefusals`, `TestDNSAAAAAllowlistMismatchAndNegativeResponses` |
| UDP echo requires matching the current probe nonce; ICMP replies match identifier/sequence/checksum; permission errors are isolated | `TestUDPEchoRequiresResponseNonce`, `TestICMPCorrelationPermissionAndBudget`, `TestICMPRealLoopback` (unprivileged skips gracefully), `FuzzICMPChecksum` |
| Tailscale idle/online peer status does not substitute for application health; older WireGuard handshakes are not outages; keys are always stripped | `TestTailscaleIdleOfflineAndScope`, `TestWireGuardOldHandshakeIsNotFailureAndKeysAreNotRead` |
| Missing adapter executables, oversized subprocess output, and probe timeouts affect only the specific check | `TestAdapterExecutableAndOutputBudget` |
| Rotating provider publications update desired membership without changing the configured contract; loaded names/order are still checked and publication changes do not invent drift | `TestMihomoDynamicProviderRotation`, `TestMihomoReferenceStillDetectsMembershipAndOrderDrift`, `TestMihomoReferenceChangingDuringSamplingIsUnknown` |
| Reference credentials, TLS, freshness, redirects, deadlines and response budgets cannot bypass adapter safety or leak secrets | `TestMihomoReferenceFailuresAreMonitorErrors`, `TestMihomoReferenceCannotPublishSecrets`, `TestMihomoReferenceRejectsRedirectAndHonorsDeadline`, `TestMihomoReferenceHasIndependentTLSAndResolveSettings`, `TestMihomoProviderReferenceValidation`, `TestMihomoReferenceCannotUseProxiedPlaintextLoopback`, `TestMihomoReferenceContractCloneAndRedaction`, `TestMihomoReferenceFitsObservationBudget`, `TestMihomoPublicReferenceReceivesNoControllerToken` |
| Splitting software adapters preserves serialized observations, error classification, evidence semantics and existing measurement contracts | `TestAdapterCompatibility` |
| Software telemetry exposes runtime, policy and business-reachability facets; reported-only paths explain missing end-to-end evidence without becoming healthy | `TestAdapterStatusFacetsPreserveEvidenceLimits`, `TestReportedOnlyPathExplainsUnmeasuredReachability` |
| Scheduling is partitioned by observer, skipping paused/maintenance checks; enforces bounded concurrency, target non-overlap, and cancellation | `TestOnceScopeIdentityAndExclusions`, `TestSchedulerConcurrencyTargetExclusionAndCancellation`, `TestCancellationAndInvalidScheduler` |
| Under sustained overload every check takes its turn, the longest overdue first, and none waits longer than a round of all of them | `TestEveryCheckTakesItsTurnUnderSustainedLoad` |
| Storage write failures abort cleanly without emitting false acknowledgments; retries never drop uncommitted records | `TestSinkFailureStopsWithoutLosingError`, `TestStorageFailureIsNotAcknowledged` |
| Dual collectors receive independent dispatches; one outage allows the other to continue; backlogged replay dedupes without rewriting sample times | `TestTwoCollectorsOutageRestartBackfillAndDeduplication`, `TestDurableDetachedDedupeAndLateReplay`, `scripts/smoke.py` |
| Lost ACKs, forged ACKs, conflicting revisions, and permanent 403s: retain or quarantine data safely without dropping valid records | `TestPostAcknowledgementMustMatchExactBatch`, `TestInvalidACKRetainsDataAndBackoff`, `TestPermanentMismatchQuarantineDoesNotLoseHealthyCopy` |
| A collector slow to answer holds up only its own next round; the other receives each batch as it is queued. A backlog is sent earliest first without sorting all of it each round | `TestASlowCollectorDelaysNoOther`, `TestPendingIsTheEarliestInOrder` |
| Outbox atomic persistence, partial acknowledgments, detached memory return structures, capacity limits, and corruption handling | `TestDurablePartialAcknowledgementAndOwnership`, `TestQueueBudgetsValidationAndCorruption`, `TestConcurrentQueueAppend`, `TestQuarantinePreservesEvidenceAndOtherRecipients` |
| A sample no collector has room for in the outbox is a full outbox, not a degraded one, however many collectors there are: the worker stops rather than probe on and drop every sample | `TestNoRecipientWithRoomIsFull`, `TestWorkerStopsWhenNoCollectorHasRoom` |
| Batch validation conflicts reject the entire batch atomically; deduplication receipts are retained; late samples do not overwrite fresher evidence | `TestBatchConflictIsAtomic`, `TestReceiptCapacityAndHeartbeatMonotonicity`, `TestInvalidSecondObservationLeavesBatchUncommitted` |
| A receipt is kept for the ingestion window and an hour, then releases its capacity while its boot's floor keeps the ID bound across restarts; an observer delivering without end is never paused at its quota; a worker changing its boot without end cannot fill its observer's share with floors, which keep to an eighth of it, the oldest going first and a boot still delivering keeping its own; a write prunes a full share of floors at about the cost of a few, visiting and sorting none of them | `TestReceiptsExpireButIDsStayBound`, `TestCollectionNeverPausesAtTheReceiptQuota`, `TestExpiredEvictedIDRemainsBoundAcrossRestart`, `TestBootRotationCannotFillAnObserversShare`, `TestFloorsAreKeptWithoutVisitingThemAll` |
| Rollups: each sample's outcome stands until the next sample or until it goes stale, unmeasured time is never up or down, and late samples correct time while their boundaries are retained, otherwise time totals are explicitly incomplete; buckets widen with age without changing totals, windows prorate where they begin, slots grow as wide as what is kept; the cap sheds contracts no longer counted first, then the oldest buckets of the observer holding the most, so one observer filling it never sheds another holding less; what is written reads back and corruption is refused; percentiles from merged bins | `TestTimeStandsForTheNewestCurrentSample`, `TestLateSamplesCorrectTime`, `TestBucketsWidenWithAgeWithoutChangingTotals`, `TestWindowEdges`, `TestBucketsLayOutSlots`, `TestStoreShedsUnderItsCap`, `TestOneObserverCannotShedAnother`, `TestStoreRoundTripsAndRefusesCorruption`, `TestLatencyPercentilesFromBins` |
| A collector's rollups count each sample once through crashes, checkpoints the journal outlived and expired receipts; follow the contract; stay within their cap in a checkpoint | `TestRollupsCountEachSampleOnce`, `TestRollupsFollowTheContract`, `TestCheckpointedRollupsStayWithinTheirCap` |
| Snapshots carry each check's last 24 hours, 7 days and 30 days, `/v1/rollups` lays them out under the public contract and refuses bad steps and spans; clients check that their time adds up; the evidence, the Checks tab and `topo history --step` read the same; the preview keeps rollups as a collector watching all along would | `TestSnapshotsAndRollupsSayHowChecksFared`, `TestViewerContractsDoNotExposePrivateExecutionIdentity`, `TestAvailabilityAndRollupsAreChecked`, `TestHowChecksFaredFromRollups`, `TestReadCommandsAgainstACollector`, `TestPreviewKeepsRollups` |
| A directory made for state is synced into its parent, with each parent made above it, and a collector's new journal into its directory, before anything written there is acknowledged or a worker's sample counted as queued | `TestMkdirAllSyncsWhatItChanged`, `TestANewStoreIsDurablyMade`, `TestANewOutboxIsDurablyMade` |
| Post-checkpoint journal replay and crash windows; recompute only incomplete tail records; complete corrupted lines halt replay immediately | `TestRecoveryOfOnlyIncompleteTail`, `TestCheckpointCrashWindowReplay`, `FuzzEnvelope` |
| Receipts expire, and what each observer holds is counted, without visiting every receipt on each write; the count kept as it goes is what a recount finds, through concurrent ingestion with viewers reading, expiry, history capacity and restarts; a collector says where each observer's receipts settle and warns before one fills its share | `TestAccountingKeptAsItGoesIsWhatIsHeld`, `TestUsageSaysWhereReceiptsSettle`, `TestCollectorWarnsBeforeAnObserverFillsItsShare` |
| History capacity, recent state tails, and deduplication receipts are stored with bounded limits; single-writer lock; I/O failures fail closed | `TestHistoryBudgetKeepsReceiptsAndState`, `TestAutomaticCheckpointAndLock`, `TestStorageErrorsFailClosed`, `TestConcurrentStoreReadWrite` |
| Project identity is immutable; secondary collectors from differing projects are rejected; auth errors cannot be bypassed via failover | `TestReadFailoverAndPinning`, `TestReadFailClosedSecurityBoundaries`, `TestStaleAndFutureCollectorFailover` |
| Remote token roles and observer scoping; payload size, rate limits, ingestion windows, timestamps, revisions, and field constraints enforced | `TestRolesAndNoManagementSurface`, `TestBatchValidationContract`, `TestInputBudgetsAndRateLimit`, `FuzzValidateBatch` |
| HTTPS CA certificates and server hostnames are verified; HTTP redirects never forward Authorization headers; no ambient proxy inheritance | `TestCollectorTLSValidation`, `TestNoRedirectCredentialLeak`, `TestTokenEnvAndNoEnvironmentProxy` |
| Only token SHA-256 digests stored server-side; client credentials written atomically with 0600 permissions; failed logins do not overwrite existing credentials | `TestAuthFilesAndValidation`, `TestPrivateAtomicCredentialFiles`, `TestConcurrentAtomicWritesAreWhole`, `TestCredentialPersistenceAndValidation`, `TestLoginRemoteJSONAndSavedDefault` |
| Oversized, symlink, or non-regular credential files are rejected, the collector's TLS key among them, before it listens; directory locks and atomic write errors are surfaced cleanly | `TestPrivateAtomicCredentialFiles`, `TestReadBoundedAndCredentialBudgets`, `TestServeTLSKeyMustBePrivate`, `TestDirectoryLock` |
| Everything the TUI shows reads the same from the CLI: each tab's rows and evidence, the verdict and the tab counts, in every preview scenario and observer view; text output carries every evidence line and no control sequence | `TestReadCommandsShowWhatTheTUIShows`, `TestShowEntryTextCarriesTheEvidence`, `TestTextOutputDropsControlSequences` |
| A check's evidence shows its recent samples on a time axis: one slot per sample, a slot of no evidence per interval without one (scheduler drift leaves no hole), latency of the passing ones; read on selection and again only for newer samples or after a failure, which keeps what was shown; `topo show checks ID` prints the newest part of the same strip | `TestStripShowsWhereNoSampleWasTaken`, `TestStripAbsorbsSchedulerDrift`, `TestCheckEvidenceShowsRecentSamples`, `TestShowCheckCarriesItsRecentSamples` |
| An incident opens when confirmed, is recovering while its checks pass short of the recovery threshold (a failure then relapses the same incident), and closes as recovered, unconfirmed, paused or changed; a collector just started keeps lapsed incidents open; the ledger survives restarts, refuses an unreadable file, keeps its bounds, is written at its next chance after a write fails, whether or not anything changed by then, and is judged and logged whether or not anyone reads it | `TestIncidentsOpenRecoverAndClose`, `TestIncidentsEndAsTheEvidenceSays`, `TestLedgerSurvivesRestartWithinItsBounds`, `TestAFailedWriteIsTriedAgain`, `TestSettleWaitsForTheStalestCheck`, `TestCollectorKeepsItsLedgerUnread` |
| A snapshot carries the open records and those closed in the last day, a view of one observer only its own; clients refuse records a ledger could not have written; the Incidents tab lists recovering and closed incidents after the open ones, one row per occurrence, and only recovering ones need attention; the preview remembers incidents as a collector watching all along would | `TestRecentIsWhatASnapshotCarries`, `TestSnapshotCarriesTheLedger`, `TestLedgerRecordsAreChecked`, `TestIncidentsTabRemembersWhatTheLedgerHolds`, `TestPreviewRemembersIncidents` |
| The alerts file is private and strict like `auth.json` (HTTPS unless loopback or explicit consent, no URL credentials, known formats, events and observers); each format says what its service expects, Slack markup escaped and Discord mentioning no one; failures, 408, 429 and 5xx are retried until an alert has waited too long, other statuses and redirects dropped, logs never show a URL; what waits survives a restart and a reload by webhook ID, without its URL or bearer, and an unreadable queue file stops the collector; observers are called silent once settled and back only after; filters, overflow and reloads keep to their webhooks, and one observer's alerts cannot crowd another's out of a full queue; a collector alerts unread and refuses an invalid alerts file at start and on reload | `TestAlertsFileIsCheckedLikeAuth`, `TestWebhookFormats`, `TestDeliveryRetriesAndDrops`, `TestObserverAlertsAndFilters`, `TestReconfigureAndOverflow`, `TestAnObserverCannotCrowdOutAnother`, `TestAlertsWaitAcrossRestarts`, `TestReloadKeepsWhatWaitsByID`, `TestAnUnreadableAlertQueueStopsTheCollector`, `TestCollectorAlertsOnWhatItConcludes`, `TestServeAndWorkerReloadOnHangup` |
| `topo status` exits by what it finds (0 all clear, 2 needs attention, 3 incomplete evidence, 4 no collector answered); a refusal is not an outage; history fails over like a snapshot and rejects foreign samples, and samples, in history or a snapshot, that no worker could have sent, such as one taking less than no time, and the evidence says so; latency bars are drawn whatever durations they are given | `TestReadCommandsAgainstACollector`, `TestStatusAllClearExitsZero`, `TestHistoryFailoverAndValidation`, `TestSnapshotSamplesAreChecked`, `TestImpossibleDurationsAreRefusedNotDrawn`, `TestBarsDrawAnyDurations`, `TestPreviewScenariosAndCommands` |
| TUI views, narrow terminals, multibyte text, path expansion, observer source switching, and empty-state indicators | `TestEveryTabFrameBoundsAndDetails`, `TestKeyboardNavigationSearchAndEmptyViews`, `TestTerminalEscapesAndWideText` |
| A topology value an error refuses is quoted with its controls escaped, whichever command loads it, and nothing topo writes to stderr carries a control or bidi rune | `TestTopologyErrorsCarryNoControls` |
| The editor shows no terminal control or bidi rune a topology puts in a field, under the cursor either, in color or not, and its cursor stands where the text it is on is shown | `TestEditorFieldsShowNoControls` |
| Cached data or disconnected states do not sustain green status indicators; never silently switch observer vantage points | `TestCachedViewDoesNotShowGreen`, `TestRunWithFetchSourceSwitchFailureRecoveryAndQuit` |
| Terminal control code injection, bidirectional text overrides, fragmented UTF-8/ANSI sequences, and oversized bracketed pastes cannot execute commands | `TestTextBlocksTerminalControlAndBidi`, `TestDecoderFragmentedKeysAndPaste`, `TestOversizedFragmentedPasteNeverExecutesCommands`, `FuzzDecoderAndRendering` |
| Real Linux PTY raw mode, resize signals, suppressed password echo, mandatory terminal verification on stdin/stdout, and cursor restoration on exit | `TestActualLinuxTerminalReadSizeAndRestore`, `TestReadSecretActualNoEchoPasteBackspaceCancel`, `TestNonTerminalFailsWithoutControlOutput`, `scripts/smoke.py` |
| Default `topo` invocation loads saved credentials to connect to remote collector; multiple independent daemons run detached from TUI lifecycle | `TestLoginRemoteJSONAndSavedDefault`, `TestServeActualHTTPAndGracefulShutdown`, `TestWorkerActualRemoteIngestion`, `scripts/smoke.py` |
| Offline reproducible Go build; sanitized example topologies validate cleanly; `init` generates unique random credentials without overwriting | `TestCLIDispatchAndHelp`, `TestInitFreshCredentialsNoOverwriteAndSanitizedExport`, `TestShippedTopologyExamplesValidateAndHomelabIsPaused`, `TestCloudflareExampleResolvesItsChecks`, `scripts/verify.py` |
| A simulated Cloudflare challenge is judged from the edge's own closed word: the sample keeps `edge_mitigation: challenge` and no origin cache status, the check's evidence line names the challenge, the incident says the origin was not asked, and an answer from another observer through the edge stays proof of the edge rather than of the origin | `TestEdgeChallengeScenario`, `TestChallengePageBecomesTheIncident`, `TestEdgeScenariosNameTheObserverAndColosTheReaderSees`, `TestLanguagesChangeOnlyWords` |
| A response whose colo is outside a declared `expected_pops` list is a policy sample at stage `edge_assert` with code `pop_mismatch`, never an outage: connectivity is preserved, the check reads degraded, and the scenario opens a policy incident while a check that declares no colos keeps passing; the preview's `edge-rerouted` scenario reroutes the relay observer's answers to `LAX` against the declaration its language's catalog gives (`SJC`/`SEA`, `KIX`/`NRT` or `HKG`/`NRT`) | `TestEdgeReroutedIsPolicyNotOutage`, `TestEdgeScenariosNameTheObserverAndColosTheReaderSees`, `TestHTTPExpectedPopsPolicy`, `TestLanguagesChangeOnlyWords` |
| An incident's details print a section only when something stands under it, and a policy incident is headed "Policy (not an outage)" rather than "Hypothesis (not a finding)": each of its samples shows its own detail and what it was held to (`answered from LAX; declared SJC, SEA` for `pop_mismatch` and `colo_mismatch`, `WARP off; declared on` for `warp_mismatch` and `gateway_mismatch`), any other policy such as `exit_mismatch` keeps the sample's sentence alone, a value the sample did not keep is left out, and a failed incident keeps its other-observer evidence and hypothesis | `TestPolicyIncidentSaysWhatWasViolated`, `TestFailedIncidentKeepsItsSections`, `TestIncidentDetailsOmitEmptySections`, `TestEdgeReroutedIsPolicyNotOutage` |
| The preview's home observers report their vantage point through a trace check each (Windows, MacBook and relay, against `https://www.cloudflare.com/cdn-cgi/trace`), so the Observers tab shows `Trace: WARP on · Gateway off (reported, not verified)` in every language | `TestPreviewObserversReportTheirTrace` |
| A `cloudflared` connector's own `tunnel_not_ready` report takes its Tunnel link down after the failure threshold while the public check through the edge answers `530` and proves only the edge, and the loopback check still proves the service; the scenario is offered only when a connector check exists | `TestTunnelDownScenario`, `TestCloudflaredLinkAndPublicEdgeEvidence`, `TestCloudflaredSimulationIsReported`, `TestLanguagesChangeOnlyWords` |
| The Cloudflare worked example resolves every check, link, endpoint, service and observer, carries no credential value, and shows the fields added for Cloudflare while naming the API reads it does not enable | `TestCloudflareExampleResolvesItsChecks`, `TestShippedTopologyExamplesValidateAndHomelabIsPaused`, `scripts/verify.py` |

## Scan-bundle regression coverage

| Finding | Regression tests |
|---|---|
| Existing managed logs and backups must be private before writing; rotation preserves private permissions | `TestManagedLogsRejectPermissiveFiles` |
| Client token overrides use bounded stdin or private files, reject raw token arguments without echoing them, and remain bound to an explicit failover destination | `TestTemporaryCredentialsNeverRequireSecretArguments`, `TestTemporaryCredentialInputsFailBeforeDial`, `TestCredentialOverrideCannotReachFailoverDestination` |
| Webhook responses obey the 32 KiB header ceiling over HTTP/1 and HTTP/2 | `TestWebhookResponseHeaderBudget` |
| Release metadata comes from the built commit's allowlisted regular Git blobs; symlinks, unexpected names and missing inputs fail before staging | `ReleaseMetadataTests` in `scripts/test_release_metadata.py` |
| A viewer admitted before reload receives neither the new storage allocation nor new incident metadata after revocation | `TestReloadCannotExposeNewMetadataToOldViewer`, `TestARequestIsServedUnderTheTokensThatAdmittedIt` |
| Exit-IP structural JSON budgets | `TestExitJSONComplexity` |
| Mihomo proxy/provider/history/member budgets | `TestMihomoResponseBudgets` |
| Large Mihomo inventories preserve selected chains and provider drift; only inventory/member sections get larger budgets, exact capacity and byte overflows remain monitor errors, and ignored fields, duplicate keys, depth and history stay bounded | `TestMihomoLargeSubscriptionKeepsSelectionAndProviderPolicy`, `TestMihomoInventoryCapacityAndIgnoredFieldBounds`, `TestMihomoInventoryByteBudgetIsSeparateFromConfig` |
| A core reporting subscription nodes only under providers can resolve a selected chain without another API endpoint; duplicate provider names, cycles and known mode violations remain unresolved or policy as appropriate | `TestMihomoProviderOnlyChainAndAmbiguousNames` |
| Linux process acceptance refuses non-Linux platforms before starting sockets, processes or credential-backed logins | `SmokePlatformIsolation.test_non_linux_never_starts_processes_or_network` |
| Non-acknowledging collector isolation | `TestUnacknowledgedDestinationCannotStopHealthyDelivery`, `TestInvalidACKCollectorIsolationEndToEnd` |
| Observer history reservations across restart | `TestHistoryReservationSurvivesCheckpoint`, `TestObserverQuotasSurviveRestartAndReserveHeartbeats` |
| Pre-authentication connection and request admission | `TestConnectionLimitCoversPartialHeadersAndReleases`, `TestPreauthenticationConcurrencyAndRateBounds` |
| Anonymous traffic that uses up its shared admission refuses no worker or viewer with a valid token; each principal is bounded by its own rate on every route | `TestAnonymousTrafficCannotRefuseAuthenticatedClients`, `TestHTTPConnectionPreauthRejectionsClose` |
| Fair snapshot cache computation | `TestViewerCannotReserveAllSnapshotBuilds`, `TestSnapshotViewCacheHasGlobalBudget` |
| Heartbeat project provenance; an executor on another topology revision stays alive | `TestRecoveredHeartbeatContract` |
| Durable expired observation-ID binding | `TestExpiredEvictedIDRemainsBoundAcrossRestart` |
| Terminal-safe machine-readable remote JSON: every control, C1 CSI, OSC and ST among them, and every bidi control is escaped, losslessly; a rollup whose outcomes are not named in plain text is refused | `TestJSONOutputEscapesAllControlsLosslessly`, `TestRemoteJSONEscapesControls`, `TestAvailabilityAndRollupsAreChecked` |
| Verification commit/tree binding | `test_old_revision_evidence_is_rejected`, `test_mutation_during_verification_is_rejected` |
| Release tag-to-build binding | `test_publish_resolves_lightweight_and_nested_annotated_tags` (matching, moved, missing, nested and cyclic tag fixtures) |
| Repeated heartbeats cost no durable I/O; heartbeat-only updates use a collector-owned per-observer cadence that survives journal/checkpoint recovery, cannot be bypassed by timestamps, boots, revisions or duplicate observations, and leaves other observers and new observations independent | `TestHeartbeatThatChangesNothingIsNotWritten`, `TestHeartbeatDurabilityBudgetSurvivesRestart`, `TestHeartbeatDurabilityRateIsSharedByObserverTokens` |
| Viewer reads (GET and HEAD of config, history and rollups) are served from what a topology gives once when it is loaded, never by projecting it or deriving its contracts again per request | `TestViewerReadsDoNotDeriveTheTopologyAgain` |
| A peer sent a secret (HTTP bearer, private header including a custom `Host`, or query, Mihomo token, proxy password over plain HTTP) cannot hand it back into an observation or viewer snapshot/history, through any edge network's labels: free edge labels, exit addresses, controller mode, undeclared proxy names and test URLs are withheld or closed, cache statuses come from a closed list, and bounded numbers cross by design, so a purely numeric credential can appear verbatim in `edge_retrans`/`edge_lost` and rounded in the RTT readings; public requests retain their edge labels | `TestHTTPSentASecretCannotEchoIt`, `TestPrivateRequestHeadersCannotReflectIntoViewerEvidence`, `TestHTTPSentAQueryCannotEchoItThroughAnyEdge`, `TestHTTPSecretNumericCountsSurvive`, `TestMihomoSentATokenCannotEchoIt`, `TestEdgeFactsFromEachNetworkAndUntrustedValues`, `TestRealThreeHopConnectSOCKSConnect` |
| A secret request header cannot echo: a header whose value comes from `request_header_envs` is read in the worker at send time, counts as a credential for transport and withholding, and a peer that reflects the value through edge labels, mitigation, the Access redirect's `Location` host, status, the `Server-Timing` connection identifier or a trace body's colo, whole or as a colo-shaped prefix, cannot reach the observation, and the busiest check, reading every response label the probe knows through a proxy hop, stays inside the observation bounds a collector admits; a missing or empty variable is a local `http_secret_missing` error with no request sent, a `Host` entry is checked as a host or `host:port` before it is set, and the environment variable names are in the measurement contract while being cleared from the public topology | `TestRequestHeaderEnvValidation`, `TestSecretEnvNameRule`, `TestRequestHeaderEnvErrorsCarryNoNames`, `TestRequestHeaderEnvsAreHTTPOnly`, `TestRequestHeaderEnvsRequireProtectedTransport`, `TestRequestHeaderEnvsContractRedactionAndClone`, `TestExampleTopologiesCarryNoRequestHeaderEnvs`, `TestHTTPRequestHeaderEnvsSendAndWithhold`, `TestHTTPRequestHeaderEnvMissingNeverDials`, `TestHTTPRequestHeaderEnvSetsHost`, `TestHTTPRequestHeaderEnvControlValueNeverDials`, `TestHTTPSyntheticAccessServiceTokenGate`, `TestHTTPConfiguredUserAgentWins`, `TestHTTPRequestHeaderEnvCannotEcho`, `TestHTTPBusiestCheckStaysInsideObservationBounds`, `TestEditorSecretRequestHeadersRoundTrip` |
| A probe's credential, a bearer or adapter token or an HTTP target's query, travels only over HTTPS or to a direct literal loopback target with no remote `resolve_ip` and no proxy, and a credentialed proxy only over HTTPS CONNECT or as a first literal-loopback hop; validation refuses anything else, and so does the probe before it dials | `TestSecretTransportBinding`, `TestUnsafeCredentialTransportFailsBeforeDial` |
| Addresses viewers see, URLs or not, lose user information, query values and fragments; a proxy hop keeps only its kind, address, node and TLS name, never a login, password, key or file, an SSH hop's `ssh_user` included, and still validates; changing only what is withheld leaves the public revision unchanged | `TestPublicURLKeepsNoUserQueryOrFragment`, `TestPublicRevisionIgnoresEveryRedactedField`, `TestPublicTopologyKeepsNoProxyCredential`, `TestPublicSSHHopValidates`, `TestAPIReadBoundariesAndRedaction` |

## Browser preview

| Scenario and invariant | Automated evidence |
|---|---|
| Character patches reconstruct the Go canvas across palette changes, wide characters, combining marks and terminal resizing | `TestCellFramesReconstructCanvas` |
| A simulated route fault creates confirmed incidents and inspectable evidence; another observer retains its own view; recovery retains closed incident history | `TestDemoFaultEvidenceVantageAndRecovery` |
| Keyboard scenario selection and sample history use the same simulated clock, including time acceleration | `TestDemoUsesOneClockForScenarioMenuAndHistory` |
| Search and resize preserve session state; idle frames respect animation cadence and quit stops updates | `TestDemoInputResizeIdleAndQuit` |
| The static demo ships the matching Go runtime and binary, links each language, and permits WASM compilation without JavaScript eval | `test_browser_demo_is_current_and_local` |
| Browser origins are explicit and exact; preflight exposes no evidence and cannot authorize viewer data or worker writes | `TestBrowserOriginMustBeExplicitAndExact`, `TestBrowserPreflightNeverGrantsDataOrWorkerWrites` |
| A remote browser session reads a real collector's observer view and samples, rejects another project or token, retains cached evidence on disconnect, and cancels a pending read on quit without blocking input | `TestRemoteReadsRealCollectorViewsAndHistory`, `TestRemoteRefusesWrongProjectAndTokenWithoutPreviewFallback`, `TestRemoteDisconnectKeepsCachedEvidence`, `TestRemotePendingReadDoesNotBlockKeysAndQuitCancels` |
| The browser connection form accepts the native token length contract, including existing 43-character viewer tokens | `test_collector_client_has_separate_runtime_and_connection_form` |
| A local browser bridge requires a five-minute, one-time launch secret before releasing viewer authority; forged browser headers, replay and concurrent exchanges fail closed. Saved tokens stay behind verified TLS; other origins, write routes, redirects, project mismatches and oversized responses are refused | `LocalViewerTests` in `scripts/test_serve_site.py` |

## Boundaries Beyond Automated Suite Claims

Verifying whether virtual network interfaces or host tunnel adapters successfully bypass underlying physical drivers requires empirical testing on target hardware. Mock scripts, cross-compilation passes, and loopback unit tests do not substitute for live hardware verification.

These tests do not diagnose upstream transit filtering entities, outage durations, or broad network policy enforcement; no claims are made regarding external user session persistence, unbounded streaming protocols, or general browser compatibility. Topophany does not bundle proxy core runtimes, scan external proxy provider lists, or automate routing remediation. Proxy transport authentication is verified through structured tests on dedicated listeners rather than reimplementing complex external tunneling protocols.

Interoperability across live OpenSSH, Tailscale, and WireGuard tunnels and native execution on Windows and macOS must be verified according to [ACCEPTANCE.md](ACCEPTANCE.md). Automated leader-election or active failover mutation is deliberately not implemented; clustering guarantees are limited to independent observation ingestion and read-only client failover.

## Quality review regressions

| Scenario and invariant | Automated evidence |
|---|---|
| Windows fresh and upgrade installs replace unrelated explicit ACLs on the root and existing children before writing credentials, TLS keys, topology or executables; verification rejects extra grants | `TestWindowsInstallationReplacesExplicitACLs`, `TestWindowsACLVerificationRejectsExplicitGrant` (Windows execution required) |
| Migration from a Windows interactive task to a native service verifies the task owner by SID and restores the task on rollback. | `TestWindowsSCMBundleLifecycle` (elevated Windows runner) |
| Snapshot-backed history stays with its collector and public revision/contract, discards results for superseded snapshots and clears cached samples/charts on source changes | `TestSnapshotHistoryPinsCollectorAcrossIndependentFailover`, `TestSnapshotHistoryRejectsChangedRevisionOrContract`, `TestSamplerDiscardsHistoryAfterSnapshotSwitch`, `TestSamplerClearsCachedHistoryOnSourceOrRevisionChange`, `TestRemoteHistoryStaysWithSnapshotCollector`, `TestShowRejectsHistoryOutsideSnapshotContext` |
| Rollback authenticates metadata and all saved payloads before mutation, rejects copied/unsigned backups and unsafe directory ownership or symlinks, and restores executable files over 1 MiB | `TestRollbackAuthenticatesMetadataAndEveryPayload`, `TestRollbackRejectsCopiedBackupAndInstallation`, `TestRollbackRejectsWritableAndSymlinkedDirectories`, `TestPrivilegedRollbackRejectsForeignOwner` (root required), `TestRollbackRestoresLargeAuthenticatedExecutable`, `TestClientInstallDryRunAndRollback` |
| An active unknown, stale or monitor-error check cannot produce ALL CLEAR or exit 0; paused and maintenance checks do not create false warnings | `TestUnknownActiveChecksPreventAllClear`, `TestStatusNeverClearsAnInconclusiveActiveCheck`, `TestPausedChecksDoNotDegradeActiveServiceEvidence` |
| Custom request headers require protected transport; invalid header names and values are rejected before dial and never reported as target failures | `TestPrivateHeadersRequireProtectedTransport`, `TestHeaderWireSyntax`, `TestInvalidAndInsecureHeadersNeverDial`, `TestProtectedPrivateHeadersStillWork` |
| Snapshots contain every check and entity in their observer view, including all observer states | `TestSnapshotRequiresEveryStateInItsView` |
| Storage quota backpressure preserves standalone heartbeats, never acknowledges queued samples, and resumes delivery after receipts expire | `TestStorageBackpressureDoesNotStopHeartbeats` |
| Active series metadata and correction boundaries share the encoded rollup cap, including after restart or budget reduction; observer reservations still apply | `TestActiveSeriesMetadataCannotExceedBudget`, `TestMetadataEvictionPreservesObserverShares`, `TestBoundaryBudgetIsReconstructed` |
| Within the correction work budget, arrival order does not change retained interval totals, including compacted buckets, checkpoints and duplicate journal replay; unavailable legacy boundaries are marked incomplete | `TestLateSamplesMatchChronologicalTotalsAcrossRestart`, `TestLateSamplesCorrectCompactedBuckets`, `TestLegacyAndExpiredCorrectionBoundariesAreExplicit`, `TestPartialWindowsAndAmbiguousTimesRemainIncomplete`, `TestLateRollupCorrectionSurvivesJournalAndCheckpoint`, `TestUnreconciledRollupsDoNotClaimCompleteUptime`, `FuzzLateSampleOrder` |
| A late sample shifts at most 1,024 boundaries; over-budget samples retain their counts and disclose incomplete time totals through checkpoint and interrupted journal replay | `TestLateSampleWorkLimitPreservesCountsAcrossRestart`, `TestReverseLateJournalSuffixHasBoundedCorrections`, `BenchmarkLateSampleWorkLimit` |
| Geographic diagrams enforce viewport, node, edge and cell limits; label tables, candidates and alternate placement orders share one work budget, with an explicit fallback | `TestSecurityLargeMapsDegradeWithoutDiscardingTopology`, `TestGeoRejectsOversizedViewportAndEdges`, `TestGeoPlateWorkIsSharedAcrossOrders` |
| Full shared IPv4 or IPv6 /64 pending quotas allow new authentication attempts; authenticated sockets survive pending floods, remain bounded per principal and globally, and cannot race eviction | `TestSharedSourceCanAuthenticateWhenPendingQuotaIsFull`, `TestSharedSourceFloodAllowsWorkerAndViewerOverHTTP`, `TestAuthenticatedConnectionBudgetsPreservePendingCapacity`, `TestAuthenticationCannotRacePendingEviction` |
| Admission retries capacity released by concurrent authentication or pending socket closure, even when no pending socket remains to evict | `TestAuthenticationCannotRacePendingEviction`, `TestConnectionAdmissionCannotRacePendingClose` |
| Cached evaluation plans own their configuration and published snapshots; a larger topology does not make config/history/rollup reads derive its contracts again | `TestConfigCloneDetachesEveryMutableField`, `TestPlanOwnsInputsAndEveryPublishedSnapshot`, `TestViewerReadsDoNotDeriveTheTopologyAgain`, `BenchmarkEngineTopology` |

## Persistent monitor panels and logging

| Scenario | Regression coverage |
|---|---|
| A previously healthy metric and aggregate expire without a new sample; projection does not modify source evidence | `TestEvidenceExpiresWithoutNewSample`, `TestSummaryExpiresAtItsEvidenceBoundary` |
| Missing sources, ambiguous selectors, nonfinite values and worker/global capability mismatches cannot produce a normal progress bar | `TestAmbiguityInvalidValuesAndMissingSource`, `TestTemplateCapabilitiesAndAtomicConfig` |
| Import persists template content; partial updates preserve omitted fields; invalid updates retain the previous configuration and output | `TestMonitorImportUpdateAndExport`, `TestMonitorInvalidUpdatePreservesConfiguration` |
| Exclusive writers, unchanged-frame suppression, publisher renewal and nonsynchronous cache writes | `TestOutputLockDedupLeaseAndStop`, `TestOutputProtectsNonPanelAndAliases` |
| A killed writer leaves a running file that becomes unavailable by deadline, and its process lock releases | `TestKilledPublisherExpiresAndReleasesLock` |
| Slow subscribers receive the latest owned frame; shutdown is published to file and memory; file output can be omitted | `TestHubSnapshotIsolationAndSlowSubscriber`, `TestRuntimeShutdownWritesStopped`, `TestRuntimeWithoutFileOutput` |
| Failed output replacement preserves the last complete snapshot and recovers; a native Windows reader denying delete sharing is handled without truncation | `TestWriteFailurePreservesSnapshotAndCanRecover`, `TestWindowsReaderWithoutDeleteSharing` (Windows execution required) |
| Client uses authenticated snapshots; collector attachment reads without persistence side effects | `TestMonitorClientPublishesAuthenticatedSnapshot`, `TestMonitorCollectorAttachment`, `TestMonitorSnapshotDoesNotPersist` |
| Worker local evidence preserves failure/recovery thresholds and resets on contract changes; output failure does not stop durable enqueue | `TestLocalThresholdCarryAndContractReload`, `TestMonitorWorkerOutputFailureDoesNotStopDurableEnqueue` |
| Managed logs rotate with bounded retention and reopen after rotation; repeated errors summarize and recover with bounded grouping | `TestRotationBoundsRetentionAndReopens`, `TestRepeatedErrorSummaryRecoveryAndBound` |
| I/O measurement remains race-safe without persisting its counters | `TestConcurrentCounters`, `TestMeasuredDurableWriteAndUnsyncedCache` |
| Repeated delivery failures retain specific contract-mismatch diagnostics without logging arbitrary upstream response text | `TestDeliveryDiagnosticsPreserveContractMismatch`, `TestServeAndWorkerReloadOnHangup` |
| Tailscale identities resolve deterministically; backend, offline, missing fields and peer relay remain distinct without exporting authentication metadata | `TestTailscaleVersionedFixturesAndPeerRelay`, `TestTailscalePeerIdentityIsDeterministic`, `TestTailscaleBackendAndMissingOnlineAreDistinct`, `TestTailscaleResponseAndCommandBudgets`, `FuzzTailscaleStatus` |
| WireGuard queries omit keys, preserve idle semantics, validate optional AllowedIPs/keepalive, and distinguish malformed data from a peer changing between reads | `TestWireGuardPublicFieldFixturesAndPolicies`, `TestWireGuardMalformedDataAndChangingPeerAreDistinct`, `TestWireGuardPolicyValidation`, `FuzzWireGuardRows`, `TestSoftwareCommandsAreReadOnly`, `TestWireGuardPolicyContractAndClone` |
| Provider load metadata respects key and fact budgets, cannot overwrite membership, and can be omitted without losing settlement evidence | `TestMihomoLoadTimesPreserveMembershipAndAdmission`, `TestMihomoReferenceLoadEvidenceSurvivesMetadataBudget`, `TestMihomoLoadedProviderTimesFitObservationBudget`, `TestMihomoFullReferenceEvidenceFitsFactBudget` |
| Collector settle reloads re-evaluate retained, trimmed and queued worker evidence without changing contracts; legacy samples cannot bypass an extended window; repeated publications remain bounded | `TestMihomoSettleReloadReevaluatesWorkerEvidence`, `TestProviderSettleReloadUsesLegacySamples`, `TestProviderSettleUsesLoadEvidenceAndSampleTime` |
| HTTP 524 reports a platform-attributed read/write timeout after connecting, without asserting the origin is unreachable or independently measured | `TestEdgeAnswersDoNotProveTheOrigin` |
| Mihomo TUN assertions preserve missing-state uncertainty; explicit provider set comparison ignores order but rejects duplicate/missing nodes, with bounded redacted diagnostics | `TestMihomoTUNAndComparisonPolicies`, `TestMihomoMissingTUNIsUnknown`, `TestMihomoMembershipModesAndDuplicateSafety`, `TestMihomoPolicyContractsAndClone`, `TestAdapterReadFailureAndKnownPolicyViolationStayDistinct` |
| Tailscale diagnostics are opt-in, target a uniquely selected literal peer IP with a fixed budget, and preserve offline/unknown and application-evidence semantics | `TestTailscaleDiagnosticFixturesAndEvidence`, `TestTailscaleDiagnosticsAreOptInAndDoNotResolveDNS`, `TestTailscaleDiagnosticsHaveFixedBudgetAndLiteralTarget`, `TestTailscaleDiagnosticValidationAndContract`, `TestTailscaleDiagnosticPreservesOfflineAndHandlesDeadline`, `FuzzTailscaleDiagnostic` |

Vercel routing corrections: `vercel.TestHeaderFacts`, `probe.TestVercelRouteLabelsCannotReflectPrivateRequests`, and `view.TestVercelLocationIsReportedAsRegions` cover real formats, bounds, secret reflection and region terminology. The frozen pre-split oracle is preserved; only selected Vercel location fields have declared differences.

## Cloudflare Tunnel connector (cloudflared 2026.10.0)

The fixtures are sanitized captures from a connector started with a fake,
unregistered tunnel ([provenance](../internal/adapters/cloudflared/testdata/2026.10.0/README.md));
the 200-ready and connected-metrics shapes are documented, not observed, and
are labelled synthetic.

| Scenario | Regression |
|---|---|
| A connector session is not the service: `/ready` with four sessions yields `ok`, `ready_connections`, `connection_colos` and the other allowlisted facts, while the check detail says the service behind it is unproven; only a separate application check measures the service | `TestCollectEstablishedTunnel`, `TestCloudflaredLinkAndPublicEdgeEvidence`, `TestCloudflaredAdapterDetails` |
| `/ready` proves a session and nothing more: a 503, a body status other than 200 or zero ready connections is `fail` / `tunnel_not_ready`, while a refused or timed-out listener, non-JSON or oversized bodies, and, only when `/ready` reported a session, an unreadable metrics read or a metrics body with no allowlisted family are monitor errors `metrics_unavailable` | `TestParseReady`, `TestCollectUnreadyIsFail`, `TestCollectReadyDecidesBeforeMetrics`, `TestCollectEstablishedRequiresMetrics`, `TestCollectMonitorErrors`, `TestCollectUnreachableAndTimeout`, `FuzzReady` |
| The public edge check proves only the edge: a link whose fresh local connector report establishes the tunnel is up, and the same link turns down on `tunnel_not_ready` after the failure threshold, while a measured request through Cloudflare leaves the origin behind it unknown; a stale, mixed or failed connector read is not treated as a session report; a Cloudflare API read on the same link neither outvotes nor degrades the connector's verdict, and the link says `reported` | `TestCloudflaredLinkAndPublicEdgeEvidence`, `TestConnectorLinkExemptionIsNarrow`, `TestLinkStillNeedsResponseProof`, `TestRemotePlatformReportDoesNotVoteBesideConnector` |
| Declared redundancy is policy, not failure: zero ready sessions stays `fail`, while one or more ready sessions below `expected_connections` are `policy` / `connections_below_expected`, a reported colo outside `expected_colos` is `policy` / `colo_outside_expected` and the policy compares every distinct reported colo, not only the eight the fact shows, an absent metrics family is no violation, and the options are part of the measurement contract and cloned | `TestCollectExpectedConnectionsIsPolicy`, `TestCollectExpectedColosIsPolicy`, `TestCollectColoPolicyUsesFullSet`, `TestCloudflaredOptionsValidation`, `TestCloudflaredContractCloneAndJSON`, `TestCloudflaredTargetValidation`, `TestCloudflaredRefusesRoutingOverrides` |
| The listener is local and bounded: only `GET /ready` and `GET /metrics` are read with `GET`, the production client has no proxy and its dialer accepts literal loopback only, facts stay within eight, and parsers reject oversized bodies, bound escaped labels and keep only shaped or integral values | `TestCloudflaredClientRefusesProxies`, `TestCloudflaredDialIsLoopbackOnly`, `TestCollectReadsReadyThenMetricsWithGET`, `TestCloudflaredIsAdmittedAsReportedEvidence`, `TestParseMetricsLiveFixture`, `TestParseMetricsConnectedFixture`, `TestMetricIntegerForms`, `TestParseMetricsLabelValueBound`, `FuzzMetrics`, `TestAdapterCompatibility`, `TestEditorCloudflaredKindKeepsNestedOptions` |
| A link a Tunnel runs over says what its own fresh checks report of it on the Servers card: the connector's sessions and colos (`4 sessions · hkg,sin`, or `no ready session`) and, when a `cloudflare` read names the same link, `API 4 connections healthy`; a stale or paused check, a cached view and any fact that is not a bounded number, a lowercase colo token or a closed word say nothing, the link's glyph shows only when it is down or degraded, a row too narrow drops the transport word and then cuts inside the last reading, and the card's JSON carries `health` and `reading` | `TestCardLinkCarriesTheTunnelReading`, `TestCardLinkReadingNeedsFreshEvidence`, `TestServerCardLinkRowSaysTheTunnel` |
| The editor authors the connector's declaration: the check form takes the expected connections and colos of a `cloudflared` check, shows the reason validation gives for a count or colo it refuses, and clears both when the kind is anything else | `TestEditorCloudflaredCreateFromForm`, `TestEditorCloudflaredRefusesWhatValidationRefuses`, `TestEditorCloudflaredOptionsGoWithTheKind` |

## Cloudflare API adapter (synthetic fixtures, 2026-10-19)

The fixtures are synthetic, written from Cloudflare's API reference because no
account or token was available ([provenance](../internal/adapters/cloudflare/testdata/api-v4/2026-10-19/README.md));
they pin field names and vocabularies, not live response behavior.

| Scenario | Regression |
|---|---|
| Each check makes exactly one GET to one of three exact paths; a traversal segment, another path, a lookalike suffix, a second DNS filter parameter or a query on the tunnel read is refused as `api_path_not_allowed` before any request, and a redirect is never followed, so the bearer token cannot be forwarded | `TestReadOnceAllowlist`, `TestReadOnceBuildsEachPath`, `TestReadOnceRefusesRedirect`, `TestRunCloudflareRefusesRedirect`, `TestCollectOneGetPerCheck` |
| Tunnel IDs accept `8-4-4-4-12` ASCII hex UUIDs in either case and legacy 32-hex inputs, while account, zone and pool IDs remain 32 hex characters; malformed IDs are refused before any request, and the original spelling survives configuration round trips and the request path without changing existing measurement contracts | `TestValidateTunnelIDs`, `TestReadOnceAllowlist`, `TestRunCloudflareTunnelID`, `TestCloudflareTunnelIDRoundTripAndContract` |
| Every API failure is a local monitor `error`, never target downtime: a missing token (`cloudflare_token_missing`, stage `setup`, nothing sent), and every other failure at stage `adapter_api`: a connect error or timeout (`api_unavailable`), 401/403 (`authentication_failed`), 429/5xx and any other non-200 (`http_<status>`), a body over budget (`response_too_large`), invalid/over-complex JSON (`unsupported_response_shape`) and HTTP 200 with `success:false` (`api_unavailable`) | `TestCollectMissingToken`, `TestReadOnceStatusMapping`, `TestReadOnceNetworkFailureIsLocal`, `TestReadOnceBudgetsAndShape`, `TestReadOnceExactBudgetBoundary`, `TestReadOnceCancellationIsMonitorError`, `TestCollectSuccessFalseIsMonitorError`, `TestRunCloudflareAuthenticationFailure` |
| API 200 while the business check fails still fails: the business check keeps its own failing state and its service is never green; API 401 while the business check passes creates no downtime and no incident from the monitor source | `TestCloudflareAPIReportDoesNotDecideBusinessHealth`, `TestRunCloudflareReportedRead`, `TestCloudflareIsAdmittedAsReportedEvidence` |
| Each read reports only its documented facts: tunnel status/connections/pending/colos/oldest (connector versions are withheld), the DNS record count/proxied/TTL/content comparison, and pool health counts with `origin.<declared>` keys; an empty connection list beside a `healthy` or `degraded` tunnel is not reported, so no connection fact is emitted and the detail says so, while a populated list is counted whatever the status says; an API base path is composed correctly and the token is sent only after the allowlist check | `TestCollectTunnelFixture`, `TestCollectDNSRecordFixture`, `TestCollectDNSRecordShape`, `TestCollectPoolHealthFixture`, `TestCollectPoolHealthSingleDocumentedShape`, `TestCollectTunnelClosedStatus`, `TestCollectTunnelEmptyConnectionList`, `TestCollectTunnelPopulatedListIsCounted`, `TestCollectKeepsTunnelDetail` |
| Declared expectations are policy, not failed requests: `connections_below_expected`, `colo_outside_expected`, `record_missing`, `record_not_proxied`, `record_proxied_unexpectedly`, `record_content_mismatch` and `origins_below_expected`; a missing value from the platform is not a violation where the policy needs a report, DNS content is compared canonically (an address as parsed, a `CNAME` without case or a trailing dot), and mixed DNS records do not collapse to one reading | `TestCollectDNSRecordContentIsCompared`, `TestCollectTunnelPolicies`, `TestCollectTunnelColoPolicyUsesFullSet`, `TestCollectDNSRecordPolicies`, `TestCollectDNSRecordMultipleRecords`, `TestCollectDNSRecordMissingProxied`, `TestCollectPoolHealthDeclaredOrigins`, `TestCollectPoolHealthAbsentOriginIsPolicyWithoutFact`, `TestCollectPoolHealthMissingOriginHealth` |
| Every response is credential-bearing: the bearer token is echoed into every string field, including tokens embedded in shaped facts and tokens split into short client-version strings (all client versions are withheld), and nothing of it reaches the observation, its facts, its detail or its error; `origin_ip`, connection/client UUIDs, record content, undeclared origin names and `errors[].message` are never stored; facts stay within the observation budget with bounded tokens | `TestBearerTokenCannotEchoIntoObservation`, `TestTunnelNeverExportsClientVersions`, `TestTokenInsideShapedFactsIsRemoved`, `TestScrubTokenFragmentsAndNumbers`, `TestErrorMessageTextIsNeverKept`, `TestCollectPoolHealthFixture`, `TestCollectDNSRecordFixture`, `TestCollectTunnelFixture`, `FuzzParseTunnel`, `FuzzParseDNSRecord`, `FuzzParsePoolHealth` |
| The bearer token can only go to the documented API: outside a literal loopback test address the target must be exactly `api.cloudflare.com/client/v4` with a valid port, so a lookalike host, a different path or an invalid port is refused; the composed request path is asserted for all three reads | `TestValidateTarget`, `TestReadOnceBuildsEachPath`, `TestReadOnceAllowlist` |
| The nested options validate by read, are part of the measurement contract, clone and typed views own their pointers and slices, public redaction strips only `token_env`, and no shipped example carries the field, not even as null | `TestValidateOptions`, `TestValidateTarget`, `TestCloudflareValidation`, `TestCloudflareContractCloneAndJSON`, `TestExampleTopologiesCarryNoCloudflare`, `TestCloudflareAdapterDetails`, `TestEditorCloudflareKindKeepsNestedOptions`, `TestEditorCloudflareCreateFromForm` |

## Local checks and stream evidence (1.5.3)

These cases use synthetic responses and loopback services, including a test CA;
they do not establish compatibility with every proxy application or controller
version.

| Scenario and Invariant | Automated Test Evidence |
|---|---|
| Local checks accept loopback controllers only; HTTPS `localhost` dials loopback while preserving the certificate name through inspect, save and stream reads | `TestNormalizeURLAcceptsOnlyLoopbackControllers`, `TestLocalTargetPinsLoopbackAndPreservesTLSName`, `TestLocalHTTPSKeepsNameForInspectSaveAndStream` |
| Private stores keep secrets separate and version every write; snapshot reads exclude concurrent credential changes and report real credential errors, including during repeated saves and removals | `TestStoreKeepsSecretsPrivateAndVersionsEveryWrite`, `TestSnapshotLocksOutCredentialChanges`, `TestSnapshotReportsRealCredentialErrorsAndDoesNotCreateEmptyStore`, `TestSnapshotAndSavedSecretDuringConcurrentWrites` |
| Local streams run worker-equivalent checks, reload saved configuration and credentials on a new request, publish first evidence promptly and stop when their last handle closes | `TestSessionReadsLikeAWorkerWithLocalThresholds`, `TestLocalStreamRunsChecksReloadsAndStopsWithItsLastHandle`, `TestLocalStreamFirstFrameAndEOF`, `TestLocalStreamReconfiguresDuringConcurrentCredentialChanges` |
| Service assessments retain scoped evidence and expire at its earliest deadline; unknown-reason counts agree with availability coverage | `TestServiceCardAssessment`, `TestServiceAssessmentEvidenceBound`, `TestUnknownReasonsMatchCoverage` |
| A resolved provider chain cannot erase an independent Mihomo unknown or policy violation; missing Cloudflare connection/colo evidence cannot establish a matched policy | `TestMihomoProviderChainPreservesIndependentPolicyResults`, `TestCollectTunnelMissingColoEvidence`, `TestTunnelReadAndPolicyEvidenceRemainDistinct`, `TestAdapterPolicy` |
| Cloudflare collection withholds arbitrary client versions, scrubs token fragments in retained values and removes legacy connector-version facts from viewer snapshots and history | `TestTunnelNeverExportsClientVersions`, `TestTokenInsideShapedFactsIsRemoved`, `TestCloudflareLegacyVersionsWithheldFromViewer` |

## Cloudflare reads, Mihomo reuse and stream continuity (1.5.4)

Cloudflare cases use loopback servers and sanitized captures from the
[2026-11-02 real-account run](acceptance/CLOUDFLARE_LIVE_2026-11-02.md); they
do not exercise upstream 429/5xx behavior on a live account.

| Scenario and Invariant | Automated Test Evidence |
|---|---|
| The dedicated connections read counts nested sessions rather than connectors, treats an explicit empty inventory as zero and absent session lists as errors, never invents a tunnel status, and a link shows the newest status and session count from separate API checks | `TestDedicatedConnections`, `TestTunnelSeparateAPIReadsKeepStatusAndCount` |
| `expected_status` applies only to the tunnel read, changes the measurement contract, takes precedence over missing connection evidence, and is unverified when the status fact is absent or different | `TestTunnelStatusExpectationPrecedesMissingConnections`, `TestCloudflareStatusChangesContract`, `TestCloudflareStatusMissingIsUnverified` |
| Numbered API locations such as `lax12` normalize to their city code for matching and outside colo policies while every session still counts; other location shapes stay unreported | `TestLiveTunnelColoPolicies`, `TestTunnelColoPolicyValidatesWholeLocation` |
| API checks share one per-observer request budget, waiting is cancellable, and 429/5xx and `Retry-After`/`Ratelimit` cooldowns pause requests with `api_rate_limited` until they expire | `TestQuotaSharesBudgetAndCancels`, `TestQuotaCooldownHeadersAndRecovery` |
| A connector whose `/ready` succeeds while `/metrics` fails keeps readiness evidence and the metrics error, without zero-filled counters | `TestPartialMetricsPreservesReadyEvidence` |
| Shared Mihomo controller snapshots keep per-check policies and redactions, expire within one second, honor cancellation and the memory bound, and are bypassed by latency budgets; reference documents accept 4096 members per provider | `TestSnapshotPoliciesIsolationAndExpiry`, `TestSnapshotCancellationAndMemoryBound`, `TestLargeReferenceMembershipBoundary` |
| Paired diagnostic templates are paused and keep platform reports separate from application requests | `TestDiagnosticTemplatesSeparateReportsAndRequests` |
| Renewed evidence deadlines, including nested ones, publish before a reader's last copy expires, while unchanged or distant deadlines keep the display cadence | `TestEvidenceRenewalPrecedesReaderExpiry`, `TestNestedEvidenceRenewalPrecedesReaderExpiry` |
| A missed or timed-out collector read keeps the last valid snapshot with its original clocks until they expire, an authorization rejection withholds it, and `503 connection_rotating` earns one bounded retry | `TestCollectorReadFailureRecoveryAndOwnership`, `TestSnapshotRotationRetryRecovers`, `TestSnapshotBusyRetryBoundedAndSelective` |

## Products mode (1.7.0)

Cases read the products example (`examples/products.json`) and the built-in
preview network on synthetic evidence. They establish what the board, `topo
show products` and `products.list` say, not the behavior of any real platform.

| Scenario and Invariant | Automated Test Evidence |
|---|---|
| Each application is a product and its lines are the services nothing else in it depends on; a dependency in another product hides no line, and a service in no application is in no product | `view.TestProductRootsAreWhatNothingElseInTheProductRestsOn`, `view.TestProductsReadTheExample`, `monitor.TestProductsReadTheBuilderExample` |
| With the origin down behind Cloudflare, the line fails and leads with the failing check, the edge stays up, the machine behind it is unknown by its own state rather than affected, a shared incident counts once, and products that never touch the machine are unchanged | `view.TestProductsOriginDownKeepsEachLayersOwnState`, `monitor.TestProductsOriginDownBehindTheEdge`, `view.TestLeadSaysTheStatusOnlyWhereItFailed` |
| A certificate inside its check's `min_days` window warns the line that reads it while its requests still succeed, and the board names the soonest to expire | `view.TestCertificateWindowIsTheProbes`, `view.TestProductsCertificateIsTheSoonest`, `monitor.TestProductsCertificateInsideItsWindow` |
| A share up is over measured time and never rounded up; each lead check keeps its own deadline, past which its readings go and its identity stays; a cached view reads every product as unknown | `view.TestUptimeIsNeverRoundedUp`, `monitor.TestProductsAgeEachLeadAtItsOwnDeadline`, `view.TestProductsInACachedView` |
| `products.list` reads the history only of checks a line can lead with, and fits its frame budget in every scenario of the built-in network | `monitor.TestProductsHistory`, `monitor.TestProductsInEveryPreviewScenario` |
| `topo show products --json` is the view's board in every scenario the products example offers, and its text says what each line in trouble says | `app.TestShowProductsIsTheBoard` |
| `P` turns the Overview to the board and back, the filter narrows it, a line in trouble opens the row beneath it, and the board fits every terminal size and every simulated device | `tui.TestProductsKeyTogglesTheOverview`, `tui.TestProductsFilterNarrowsTheBoard`, `tui.TestProductsOverviewShowsEveryLine`, `tui.TestProductsOverviewOpensTheLineInTrouble`, `tui.TestProductsOverviewFitsEverySize`, `tui.TestProductsOnEveryDevice` |

## Network rates, swap and load (1.6.0)

Host cases use injected counters and parser fixtures. Adapter cases decode
synthetic upstream responses. The CF-Server-Monitor source has its own table
under [CF-Server-Monitor external source](#cf-server-monitor-external-source).

| Scenario and Invariant | Automated Test Evidence |
|---|---|
| A host network rate needs two consecutive counter samples. The first sample, a counter reset on any interface or a changed interface set reports no rate until a new baseline exists, and a shared runtime sample keeps its rate and time | `TestHostNetworkRatesAcrossCollections` |
| Linux swap comes from `SwapTotal`/`SwapFree`, interface counters exclude loopback and keep full 64-bit values | `TestLinuxSwapAndNetworkCounters` |
| A host observation with every optional metric, with or without Windows load averages, still fits the collector's observation bounds | `TestHostOptionalMetricsStayWithinObservationBounds` |
| Report normalization keeps exact swap bytes and reported zero rates. It refuses negative, negative-zero, infinite and NaN rates and loads, and swap usage above capacity, without aliasing its input | `TestNormalizeOptionalResourceMetrics` |
| Beszel, Komari and CF-Server-Monitor keep missing and invalid optional readings unavailable with field statuses, never zero. They validate upstream wire types and units, and Beszel falls back to legacy MiB/s rates and GiB swap only when the newer tuples are absent | `beszel.TestBeszelOptionalResourceMetrics`, `beszel.TestOptionalMetricsAvailabilityAndWireTypes`, `komari.TestOptionalMetricsAvailabilityAndWireTypes`, `cfservermonitor.TestOptionalMetricsAvailability` |
| `servers.list`, `server.card` and the node and host scalars carry the readings with their own deadlines, the list and card outlive expired nested metrics, and a full 256-server list fits the frame budget | `TestOptionalResourceMetricsInListCardAndScalarRows`, `TestNativeHostOptionalScalars`, `TestServerListWithResourceMetricsFitsFrame` |
| The OrbStack lab refuses host namespaces, privileged containers, published ports, host filesystem or Docker socket mounts and external egress, and allows only container-scoped capabilities | `scripts.test_accept_orbstack.IsolationTests` |

## Geographic map labels (1.2.0)

`TestGeoLabelsCycle` verifies Cards → Locations → Points → Cards, including
retained city labels without node/service card detail and ignored input on
other maps. `TestGeoPlatesKeepClearOfEachOther` covers compact labels at three
viewport sizes, marker clearance and stable placement as selection changes.
`TestGeoLocationsUsesCoordinatesAndMonochromeFocus` covers unnamed sites and
monochrome selection; `TestGeoLocationsClickAndModeControl` covers clickable
labels and label/zoom independence. `TestGeoControlsStayInsideNarrowMap` checks
that controls and click targets stay inside their panel. Browser regression
also exercises the complete three-mode cycle in the WebAssembly viewer.

## Storage ownership, retention and delivery regressions

| Scenario | Regression |
| --- | --- |
| Concurrent history readers own their Facts and Timings; mutations never reach stored evidence | `TestHistoryDetachesEvidence`, `TestConcurrentHistoryReaders` |
| Reloaded state tails release discarded backing arrays; expired history stays released across checkpoints and restart | `TestTailReleasesDiscardedBacking`, `TestReloadAndRestartReleaseExpiredHistory` |
| Incremental row ownership and accounting match retained evidence through late samples, allocation changes, contract changes, expiry and restart | `TestRowOwnershipThroughAllocationAndContractChanges`, `TestAccountingKeptAsItGoesIsWhatIsHeld` |
| Service cards preserve topology-ordered, deduplicated Via references through shared indexes | `TestFleetServiceViaPreservesTopologyOrder`, `BenchmarkFleetCardsWithServices` |
| Expired alerts are dropped before sending after restart or retry backoff | `TestExpiredAlertIsNotSentAfterRestart`, `TestAlertExpiresDuringBackoff` |
| A rollup splits passing samples' first-byte time by the cache class the edge reported (`HIT`/`REVALIDATED`/`STALE`/`UPDATING` cached, `MISS`/`EXPIRED`/`BYPASS`/`DYNAMIC` origin, anything else classified but not reported), counts the cache status of every sample an edge answered (a probe with no edge counts none and carries no `cache`) and every reported colo (at most sixteen named plus `other`), hands readers maps of their own, and bounds the encoded store so what is written never exceeds `Size()`; the reader refuses, as corrupt rather than clamped, a file the writer could not have written: a first-byte list the histogram decoder rejects, or a timestamp before 1970 or after the end of the year 9999; old checkpoints read as unlabelled and old binaries ignore the new keys | `TestCacheClassMapping`, `TestFirstBytePercentilesByCacheClass`, `TestCacheAndPopCountsKeepTheirVocabularies`, `TestPopEvictionKeepsAFrequentLateCode`, `TestWindowKeepsACodeLargeAcrossBuckets`, `TestMergedPopsKeepTheMostFrequentCodes`, `TestWindowLabelsFollowThePartialBucketRule`, `TestFirstByteAndLabelCountsStayWithinBudget`, `TestStoreRoundTripsAndRefusesCorruption`, `TestRollupsKeepVercelCacheAndFirstByteButNotColo`, `TestCacheCountsOnlyEdgeAnswers`, `TestExtraOfSaysWhetherAnEdgeAnswered`, `TestChecksWithNoEdgeCarryNoCacheCounts`, `TestRollupMapsAreNotTheStoresOwn`, `TestFirstByteListsReachTheHistogramDecoder`, `TestFirstByteListsTheReaderAccepts`, `TestTheReaderBoundsMomentsByWhatTimeEncodes`, `FuzzStoreUnmarshalJSON`, `TestRollupWithoutAnEdgeCarriesNoEdgeFields` |
| Colo shares are ordered by the last day's counts; the check evidence adds `first byte cached p50 40 ms · p95 90 ms · origin p50 600 ms · p95 700 ms · 24h` and `colos LAX 92% · HKG 8% · 24h`, the Servers card orders `ANSWERED FROM` by share and falls back to fresh headers without rollups, and the Observers row adds `Edge colos seen (24h): …` while leaving B's trace line as it was | `TestPopShares`, `TestRollupWindow`, `TestEdgeCardOrdersPopsByDayShare`, `TestEdgeCardCapsManyColoChecks`, `TestServerCardTextAndJSONSayColoSource`, `TestCheckEvidenceShowsFirstByteAndColos`, `TestObserverRowShowsDayColos`, `TestRollupFirstBytePopsAndCacheJSON`, `TestShowCheckJSONCarriesFirstByteAndColos` |
| `expected_pops` is policy, not failure: after assertions and `expected_exit` pass, a named colo outside the declared list is stage `edge_assert` code `pop_mismatch` with connectivity preserved; an absent or withheld colo and a Vercel region are not violations; the list is part of the measurement contract | `TestExpectedPopsValidation`, `TestHTTPExpectedPopsPolicy`, `TestExpectedPopsRunsAfterAssertionsAndBeforeTrace`, `TestPopOutside`, `TestExpectedPopsContractAndDefaultJSON`, `TestEditorExpectedPopsRoundTrip`, `TestExampleTopologiesCarryNoExpectedPops` |

`BenchmarkSteadyHistoryPruning` measures saturated history maintenance at 1,000
and 20,000 rows, separately from journal I/O. `BenchmarkFleetCardsWithServices`
uses validated topologies with services and endpoints, exercising actual cards.

## Security scan regression coverage (2026-10-19)

- `TestWindowsPrivateReadRejectsBroadGrant` uses an actual temporary file
  security descriptor on Windows, rejects a grant to Everyone and verifies
  that an atomic replacement has the restricted DACL.

| Scenario | Regression |
| --- | --- |
| Force-tracked dist content is rejected; ignored local ZIPs cannot seed fresh archives; publication rejects unexpected files, traversal, links, extra members and checksum paths | `ReleaseArtifactIntegrity`, `ReleaseTagBindingTests` |
| A 4,000-check topology retains every confirmed failure while cross-observer proof samples and lookups stay bounded; saturated summaries allocate nothing | `TestCounterEvidenceNearLimitKeepsCoreFailures`, `TestResponseProofIndexBoundsAndExclusion`, `BenchmarkCrossObserverCounterEvidence` |
| Bearer, custom header, Host override, query and proxy credentials cannot be reflected through HTTP status or Mihomo numeric history, timestamps, counts and API error codes; public diagnostics remain | `TestPrivateHTTPStatusIsWithheld`, `TestPrivateMihomoNumericTelemetryIsWithheld` |
| Repeating applications.list 127 times beside a scalar cannot retain or publish oversized rich values; external panels and stream frames share the 1 MiB limit | `TestPersistentPanelBudgetBeforeRetention`, `TestPanelAggregateBudgetAndCallerOwnership`, `TestFrameBoundWriteAndFlush` |

## Single-user resource optimizations

| Scenario | Regression coverage |
|---|---|
| Receipt-rate counters preserve exact hour boundaries, clock rollback, expiry and restart; byte counters track growing and shrinking heartbeat telemetry | `TestRecentRateAcrossExpiryRollbackAndRestart`, `TestHeartbeatByteAccountingTracksReplacements`, `TestAccountingKeptAsItGoesIsWhatIsHeld` |
| Explicit batch copies detach evidence maps, sample slices and heartbeat telemetry while preserving nil/empty values | `TestCloneBatchOwnership`, `TestCloneBatchPreservesEmptyAndNil`, `TestDurablePartialAcknowledgementAndOwnership` |
| Recipient indexes preserve delivery order and independent ACKs; batched cleanup preserves failed/unattempted entries and restart recovery on every platform, syncs its successful prefix where directory sync is supported, and retains deletion errors when Windows skips directory sync | `TestPendingIsTheEarliestInOrder`, `TestAckBatchSyncsOnceAndPreservesFailedItems`, `TestAckSyncFailureRetainsBothErrors` |
| Idle heartbeat pacing never delays samples; reload, new boots, clock rollback and short observer freshness retain liveness | `TestIdleCadenceKeepsSamplesPromptAndLivenessIndependent`, `TestIdleHeartbeatIntervalFollowsObserverFreshness`, `TestStorageBackpressureDoesNotStopHeartbeats` |
| Negotiated gzip shares the snapshot cache budget and preserves encoded/decompressed bounds, checksums and deadlines | `TestSnapshotCompressionNegotiationAndCacheBudget`, `TestGzipSnapshotAndDecodedBudget`, `TestCompressedNothingRunsOutTheBudget` |
| Topology reuse is bound to collector and revision, survives caller mutation, refreshes after reload and preserves legacy full snapshots | `TestTopologyCacheNegotiationReloadAndClientOwnership`, `TestOmittedTopologyRequiresMatchingEndpointRevision`, `TestSnapshotViewsRetriesTheWholeGeneration` |
| Adaptive checkpoint cadence counts actual durable bytes, stays within floor/replay ceiling and recovers uncheckpointed journal transactions | `TestAdaptiveCheckpointThresholdAndRecovery`, `TestCheckpointPolicyLimits` |
| Reused state folds preserve time expiry, future-evidence eligibility, rollback, independent ownership, write/reload invalidation and consistent HTTP projections | `TestPreparedEvidenceRemainsTimeSensitiveAndOwnsInputs`, `TestPreparedEvaluationReusesEvidenceAndInvalidatesOnWriteAndReload`, `TestSnapshotCacheDoesNotRepeatStoreWork` |
| A collector clock rollback invalidates the HTTP snapshot capture rather than returning a future timestamp | `TestSnapshotCacheRefreshesAfterClockRollback` |
| Identity-only readers never trigger gzip; later negotiated reads reuse the capture, account compressed bytes, evict within budget and remember unhelpful compression | `TestSnapshotCompressionIsLazyAndReusesIdentityCapture`, `TestLazyCompressionEvictsWithinBudgetAndRemembersNoSavings` |
| Direct and prepared builds match 1,800 pre-optimization snapshots across outcomes, thresholds, carries, paused checks, maintenance, time shifts and observer views | `TestSnapshotPathsMatchPreOptimizationGolden` (frozen SHA-256 fixtures from `a056b9a`; only build version normalized) |

Performance comparisons include cold identity/gzip/dynamic snapshot captures and
late gzip negotiation (`BenchmarkSnapshotRepresentation`), worker-local panels
(`BenchmarkLocalPanelSnapshot`), and both prepared cache hits and preparation
after invalidation (`BenchmarkEngineTopology`). Timing benchmarks are comparative
evidence, not portable pass/fail thresholds or production RSS measurements.

| Scenario | Regression coverage |
|---|---|
| Batched partial ACKs sync once without rewriting payloads; torn tails, compaction, identity reuse and failed journal writes preserve independent recipients | `TestPartialAckBatchOneSyncAndCrashReplay`, `TestAckFailureAndCorruptionFailClosed` |
| Heartbeat-only writes update liveness and contract status without reading or refolding history; clock rollback excludes future beats | `TestHeartbeatUpdatesLivenessWithoutRefoldingChecks` |
| Backfill continues after successful ACKs within paced request/byte/time budgets, and stops immediately on 429 without bypassing backoff | `TestBacklogDrainsWithinRequestBudgetAndStopsOn429` |
| Outbox count limits apply to admission and cold recovery; lazy byte-bounded reads preserve full payloads, caller ownership and corruption detection | `TestOutboxRecordLimitAndLazyPayloadRecovery`, `TestDeliveryCopyHasAByteBudget` |
| Scoped snapshots query Availability only for included checks and cache empty readings across overlapping views | `TestSnapshotAvailabilityIsLazyByView` |
| Background checkpoints allow concurrent reads/ingest; old-WAL crash replay and replaced-WAL suffix recovery preserve observations and rollups; publication failure poisons writes | `TestBackgroundCheckpointPreservesConcurrentJournalTail`, `TestBackgroundCheckpointFailurePoisonsFutureWrites`, `TestCloneOwnsMutablePersistenceState` |

## Multi-probe external observations (2026-10-21)

These cases use test-only synthetic adapters injected through
`probe.NewSourceRuntime(testkit.SyntheticSourceAdapters())`; they are never in
`ProductionSourceAdapters`. The list, counter and status sources run through
`runner.SourceRuntime -> outbox -> api -> store -> engine -> view -> monitor`
against loopback listeners. They are not production-vendor tests.

| Scenario and Invariant | Automated Test Evidence |
|---|---|
| A list read returns several machines, duplicate old samples and partial fields; only the bound stable object IDs become reports, and the newest sample per object wins | `TestSyntheticListCounterStatusThroughPublicChain`, `TestOrderedFallbackAndMissingPrimaryDisk` |
| A realtime counter needs two reads for a rate, handles a reset without inventing 0%, and partitions series per source/epoch | `TestCounterNeedsTwoSamplesAndHandlesReset` |
| An independent status source carries upstream status and 20ms upstream latency; a 500ms API delay never changes that latency aggregate | `TestSyntheticListCounterStatusThroughPublicChain` |
| One source read fans out to 100 bindings; repeated reports over ten runs increase duplicates only, not report samples or confirmation | `TestSyntheticListCounterStatusThroughPublicChain`, `TestRepeatTenTimesCountsOneStatusSample` |
| New identity with identical values is a new sample; same identity with changed content is a conflict; an older identity is late; a new epoch after restart is accepted | `TestSameValueNewListSampleIsAcceptedAndSameIdentityConflictIsNot` |
| Unknown time is unusable rather than fresh; a future report is refused; source parse, auth, response-budget and timeout failures remain collection attempts, not target outages | `TestUnknownTimeIsNotFreshAndParseFailureIsNotOutage`, `TestAPIRejectsClockSkewAndSurvivesAuthTimeoutAndBadAck`, `TestSourceFailureIsolationAndMissingObject`, `TestSourceTimeoutIsAnAttempt`, `TestResponseBudgetIsAnAttemptNotAResource` |
| Ordered resource checks select the primary, fall back only after it expires, recover when a new primary report arrives, and keep a missing primary disk unknown rather than borrowing a fallback volume | `TestOrderedFallbackAndMissingPrimaryDisk` |
| A checkpoint survives history trimming and collector restart; exact outbox replay adds no report side effects; a restarted worker's new observation IDs still deduplicate the same upstream sample | `TestOutboxReplayAndCheckpointDoNotDoubleApply` |
| One bad source does not starve a good source or native work; missing objects are successful contact with no report | `TestSourceFailureIsolationAndMissingObject`, `TestBadSourceDoesNotStarveAnotherSourceOrNativeCheck` |
| Stream `server.card.resources.first` is the selected report, nested resource deadlines hide only numbers, and optional source/time-basis metadata is additive for the bar decoder | `TestSyntheticListCounterStatusThroughPublicChain`, `TestExternalResourceIsFirstServerCardResourceAndExpiresIndependently`, `TestServerCardResourceMetadataIsAdditiveForBar`, `TestClientReadsValidatedExternalSnapshotProjection` |
| Schema 2 native batches/snapshots remain readable; external members require schema 3; schema 4 is refused explicitly | `TestContractSchemasTwoAndThreeRemainReadable`, `TestContractSchemaTwoCannotCarryExternalEvidence`, `TestClientStillReadsSchemaTwoNativeSnapshot`, `TestBatchValidationContract` |
| Budgets measured, not asserted as portable thresholds: 512 external selections, 100-observation fan-out split, and a 256-ID duplicate merge | `BenchmarkSelectResources512External`, `BenchmarkSplitPrepared100`, `BenchmarkMergeBindingDuplicate256Seen` |

Measured on the delivery machine (Apple M6, Go 1.26.10, arm64) with
`go test -bench ... -benchmem -count=1`: selection of 512 external reports was
457,562 ns/op and 1,698,998 B/op (5,197 allocs/op); splitting 100 prepared
fan-out observations was 75,685 ns/op and 177,134 B/op (609 allocs/op); a
duplicate merge against a 256-ID bounded seen set was 895 ns/op and 488 B/op
(6 allocs/op). These are local comparative measurements, not production
latency or memory guarantees. The adjacent bar comparison was read-only; its
local Swift build could not run because the pre-existing `xcstringstool`
helper is not executable, so compatibility is based on its explicit decoder
keys, `resources.first` use and per-resource `valid_until` policy plus the
Topophany-side JSON tests.

## Multi-probe hardening (2026-10-21)

Follow-up lifecycle regressions:

- `TestServeRecoversExternalJournalBeforeAPIInstallsContext` uses synchronized
  diagnostic writers while exercising the real collector startup, allowing
  the recovery test to run under the race detector without a buffer race.

- `TestExternalAPIAndStoreShareRollbackClock` and
  `TestLocalExternalAdmissionAdvancesDuringRollback` advance the same
  collector-owned monotonic high-water mark during wall-clock rollback.
  `TestClockRollbackAdvancesWithoutDoubleCounting` prevents delayed clock
  readings from expanding the admission window twice; far-future evidence
  remains refused without changing report state.

- `TestRejectedReportsPreserveConfirmedPolicyAfterGap` and
  `TestPolicyConfirmationSurvivesRestartAndUnchangedRules` keep confirmation
  flags stable through rejected reports, journal/checkpoint recovery and
  unrelated reloads. Only an effective policy-threshold edit rejudges the
  stored policy run.

- `TestExternalMigrationWaitsForNativeBackgroundCheckpoint` pauses a native
  background checkpoint while the first external transaction arrives. The
  transaction waits, installs the format barrier, and survives restart without
  a stale journal boundary or an older snapshot overwriting the barrier.

- `TestAutomaticCheckpointPreservesExternalStateAndFormat` and
  `TestExternalBackgroundCheckpointPreservesConcurrentTail` preserve the
  external cursor, counters and format through automatic checkpoints and
  concurrent journal writes. `TestOldBinaryRefusesNewExternalData` also
  exercises the old reader after automatic checkpoint installation.

These are the review's ten reproduced failures plus the documentation check.
Each row names the repository regression that now runs without `/tmp`
fixtures. The store downgrade test builds the actual `74db358` reader from git
into a temporary directory when the full history is available; otherwise it
skips with that reason instead of passing a guessed format.

| Scenario and Invariant | Automated Test Evidence |
|---|---|
| A status report cannot carry resource/disk field statuses and a resource report cannot carry status fields; empty, double, unknown, illegal and empty-nested payloads are refused without panic; bounded fuzzed input re-normalizes idempotently | `TestNormalizeFieldStatusIsPayloadSpecific`, `TestNormalizeMalformedPayloadsDoNotPanic`, `FuzzNormalize`, `TestRuntimeRejectsForeignPayloadFieldWithoutPanic`, `TestClientRejectsForeignPayloadFieldInExternalSnapshotWithoutPanic`, `TestExternalAdmissionRejectsForgedEvidenceAndSchema/foreign_status_field` |
| The API and a direct local collector share one live admission decision for envelope time, attempt time, report time and live-read relations; a rejected report leaves cursor, deadline, Seen and diagnostics unchanged; journal replay is not judged against a later clock | `TestExternalAdmissionTimeRelations`, `TestExternalAdmissionAcceptsLiveReportAndOwnsIt`, `TestLocalCollectorRejectsFutureReportWithoutMovingCursor`, `TestExternalJournalReplayIsNotRejectedByLaterLiveClock`, `TestAPIAndLocalAdmissionAgreeOnExternalTimeBounds` |
| The production collector installs bindings, sources, contracts and thresholds before `Store.Open`; an uncheckpointed external journal restarts through the real `serve` path; removed bindings and changed contracts do not block startup or enter current state | `TestServeRecoversExternalJournalBeforeAPIInstallsContext`, `TestRecoverySkipsRemovedBindingAndChangedContract` |
| No external record is acknowledged before a schema 2 checkpoint is durable; a real `74db358` reader refuses the directory after the first external write, after checkpoint, and after source removal; native-only data stays schema 1; a failed/interrupted barrier is retried without ACK | `TestOldBinaryRefusesNewExternalData`, `TestExternalFormatBarrierFailureLeavesNoAck`, `TestLegacyExternalJournalUpgradesBeforeNextAck`, `TestExternalJournalSyncFailureLeavesNoCursor` |
| Duplicate, conflict, late and unusable reports change only diagnostics; conflict with a different basis cannot clear confirmed policy; only a new valid basis report resets runs and counts its first sample | `TestMergeRejectedVerdictsPreserveAcceptedState`, `TestMergeStatusConfirmationOnlyFromNewValidReports`, `TestMergeDuplicateReplayIsIdempotent` |
| A newly accepted epoch resets down/up/policy runs and confirmations before counting its first report; evidence older than the exclusive data deadline restarts runs without faking recovery; retired epochs cannot switch state back, including after restart | `TestMergeNewEpochResetsFailureAndRecoveryConfirmation`, `TestMergeEvidenceGapRestartsConfirmationWithoutFakeRecovery`, `TestMergePolicyGapAndEpochLifecycle`, `TestExternalEpochAndRetiredEpochSurviveRestart` |
| The external private contract contains the resolved ordered proxy chain and route/TLS fields; path rename or presentation metadata does not reset it; public contracts are recomputed from the redacted topology; route reload invalidates old snapshots and refuses old outbox batches | `TestExternalContractIncludesResolvedRoute`, `TestExternalPublicContractUsesRedactedRouteOnly`, `TestExternalStateResetsWhenOnlyTheSourceRouteChanges`, `TestRouteReloadInvalidatesOldExternalSnapshotsAndOutbox`, `TestRouteReloadRejectsAnOldExternalOutboxBatch` |
| Source requests and results are keyed by object and report type; one object can supply resource and status in one read; duplicate report type, unexpected type, missing type and unsupported type are explicit; 100 bindings still share one read | `TestRuntimeCollectsResourceAndStatusForOneObject`, `TestRuntimeRejectsAmbiguousReportRequestsAndResults`, `TestSourceSameObjectResourceAndStatusShareOneRead`, `TestSourceMissingReportTypeIsAnAttemptNotAnEntityOrOutage`, `TestSameObjectResourceAndStatusReportsCoexist` |
| A returned snapshot owns every mutable report member: CPU, memory, disks, field status, sequence and report pointer; mutating a snapshot cannot change the prepared cache, persisted state or a heartbeat-refreshed build; concurrent builds and mutations are race-free | `TestExternalSnapshotOwnsEveryMutableReportMember`, `TestExternalSnapshotBuildConcurrentMutation` |
| A native `Store.Put` does not visit, clone or serialize external state; an external transaction clones only affected source/binding values and accounts encoded bytes incrementally; one source among several cannot consume the whole budget | `TestNativePutDoesNotCloneExternalState`, `TestExternalMergeClonesOnlyAffectedState`, `TestExternalSourceShareCannotConsumeTheWholeBudget` |
| One resource selection serves every scalar `resource.*` row and `server.card` in a frame with the same snapshot and clock; 512 nodes with 128 rows stays far below the review's 261 MB frame and the 16 MiB initial allocation target | `TestResourcePanel128RowsAllocationBudget`, `TestResourceScalarAndServerCardUseTheSameFrameSelection`, `BenchmarkResourcePanel512` |

Measured on the delivery machine (Apple M6, Go 1.26.10, darwin/arm64) with
`-benchmem -count=1`:

- `BenchmarkNativeStorePutWithExternalState` at 0/128/512 bindings with 64
  Seen IDs each: 2.99/2.72/2.82 ms/op, 6,832/6,847/6,935 B/op and 31/32/32
  allocs/op. The review measured 5.35 MB in the external merge step alone at
  512 bindings; the complete native Put is now about 6.9 KB and does not grow
  with Seen.
- `BenchmarkExternalMergeAffectedBinding` at 1/128/512 bindings:
  23/44/76 µs/op and 18/107/375 KB/op. The remaining growth is the top-level
  map copy, not a clone of every binding's Seen slice.
- `BenchmarkResourcePanel512` with 512 nodes and 1/32/128 rows:
  0.69/0.76/0.89 ms/op and 1.64/2.03/3.22 MB/op. The review measured
  95 ms and 261 MB for 128 rows.

These are local comparative measurements, not portable latency or RSS
guarantees; B/op is allocation volume, not resident memory.

## Audit recovery regressions (2026-10-22)

These regressions cover recovery ordering, original evidence deadlines, mutable
data ownership, and bounded resource use.

| Boundary | Regression |
| --- | --- |
| Reload checkpoint before WAL budget checks | `TestExternalReloadPrunesCheckpointBeforeJournalReplay` |
| Returned external observations own nested data | `TestEvaluationViewOwnsExternalAttemptsAndReports`, `TestEvaluationViewExternalMutationDoesNotRaceReaders` |
| Unchanged evidence and heartbeat allocation budgets | `TestUnchangedExternalEvaluationAllocationBudget`, `TestExternalHeartbeatRefreshAllocationBudget` |
| Disabled/maintenance external checks before first report | `TestExternalInactiveChecksBeforeFirstReport` |
| Missing Cloudflare region readings vs explicit false/empty | `TestCollectPoolRejectsEmptyRegionReports` |
| External status, original deadlines, missing clocks or binding records | `TestExternalCheckStatusUsesReportEvidence`, `TestExternalMonitorRowsKeepReportDeadlines`, `TestExternalStatusMissingEvidenceCannotBeFresh` |
| Native summary expiry and missing observation records | `TestSummaryStatusKeepsOriginalNativeEvidenceDeadline`, `TestSummaryStatusMissingNativeEvidenceCannotBeFresh` |
| API heartbeat refresh retains reports without renewing their evidence | `TestExternalEvidenceSurvivesHeartbeatRefreshWithoutExtendingDeadlines` |
| Development bridge absolute read deadlines and timer races | `scripts.test_serve_site` |
| Verifier timeout reclaims ordinary POSIX child processes | `scripts.test_verify.VerifyCommandTests` |

Active verification additionally includes `FuzzParseTunnel`, `FuzzParseDNSRecord`, and `FuzzParsePoolHealth`.

## Beszel direct D1

| Scenario and invariant | Regression coverage |
|---|---|
| Config API uses isolated roots, strict auth unions, safe JSON envelopes and no secret reflection; save CAS and IDs remain stable | TestSourcesRealCommandEnvelopesAndSecrets, TestProfileAtomicIdentityAndAuth, TestInputStrictAndBounded |
| Discovery is bounded, empty is independent of auth, MFA/401/403/TLS keep conservative codes | TestDiscoveryAndFailures, TestSelectionConflictRemoveStorage |
| Credentials survive pre-publication failures, refresh is coordinated across processes and fenced against removal | TestRefreshTwoProcessesAndStorageFailure, TestRefreshAndDeleteSerialized |
| A renewable token renews only within its one-minute window; a nonrenewable token stays usable until it expires | TestCredentialExpiryWindows |
| Twenty objects reserve twenty GET pages; no default disk guessing or alarm thresholds | TestGeneratedProfileBudgets, TestSessionRealRuntime20ObjectsAndNoTickRequests |
| Repeated samples never renew data; Session and Store agree; publication does not increment confirmation | TestSessionMatchesStoreAndDoesNotRenewOldData |
| Source errors retain valid data, isolate other sources and eventually expire; bounded batch rejection is atomic | TestSessionFailureIsolatesAndExpires, TestSessionBudgetsAtomicBatchAndClose |
| Retry does not overlap or bypass Retry-After; 401 renews once and 403 never becomes token expiry | TestSessionScheduleRetryAndFirstFailures, Test401RefreshOnceAnd403DoesNotRefresh, TestRetryAfterCannotBeBypassed |
| Reprojection shares its session; only affected source settings reconfigure and late generations are refused | TestDirectManagerOwnsProjectionAndRejectsConflicts, TestReconfigureOnlyAffectedSourceAndRejectLateResults |
| Snapshot/status/show keep their shapes, history explicitly refuses, file monitors restart/stop and TUI identifies resource telemetry | TestDirectCurrentStateCommandsKeepTheirShapes, TestDirectMonitorFilesAndTUIProjection |
| Fixed-clock status states/counts/deadlines and origin share production serialization with Bar fixtures | TestD1SourceStatesCountsAndClocks, TestDirectContractFixtures |
| Concurrent Snapshot/Record/Close owns published values | TestSessionConcurrentSnapshotRecordClose and go test -race |
| Real subprocess configuration/stream source changes, budgets, retry and EOF | scripts/direct-contract.py |

Additional D1 confirmation and recovery cases: `TestActualRulesAndBudgetFailurePreserveAcceptedEvidence`
checks actual configured thresholds and atomic refusal after prior evidence;
`TestLiveBudgetFailureHasScopedDiagnostic` checks a visible state_budget source;
`TestLocalCandidateFailureRetainsOldConfig` rejects invalid local TLS configuration;
`TestRemovalWinsAgainstLateNetworkRefresh` removes a source while its HTTP refresh
is in flight; `TestAuthRetryAfterPersistsAcrossProcesses` preserves authentication
cooldown across credential readers; `TestReconfigureNeverOverlapsSourcePoll` checks
one source's cancellation gate across execution generations;
`TestRetryReplayHistoryIsBoundedAndIdempotent` retains replay identities within an
explicit nonce budget; `TestPrivateCredentialPermissionsAndInvisibleSelection`
checks credential file permissions, malformed credential storage and a
well-shaped inaccessible selection.

## Komari external source (2026-10-22)

The adapter is pinned to the Komari 1.6.0 recent-report schema. Synthetic
fixtures and production loopback integration tests are separate from the
opt-in official-binary harness; neither claims a user's live deployment
was exercised. See [protocol and fixture provenance](../internal/adapters/komari/testdata/README.md)
and the [adapter guide](../internal/adapters/komari/README.md).

| Scenario and invariant | Regression coverage |
| --- | --- |
| One GET per configured UUID, exact Bearer header, optional anonymous public reads, strict base URL and no unsafe loopback route | `TestKomariReadOnlyProtocolAndAuthoritativeMapping`, `TestKomariPublicSourceDoesNotResolveOrSendCredentials`, `TestKomariSourceValidation` |
| Resource-only requests, complete object/page/response budgets and cancellation checked before I/O; later node failure discards all results | `TestKomariCompleteRequestBudgetCheckedBeforeIO`, `TestKomariResponseBudgetCancellationAndAtomicMultiObjectFailure`, `TestKomariRuntimeEnforcesNormalizedReportBudget` |
| CPU omitted zero is known zero; explicit null/missing remains missing; invalid percentages and core counts do not become zero | `TestKomariCPUZeroMissingInvalidAndCores`, `TestKomariCPUZeroAndMissingRemainDistinctInMonitor` |
| Signed-int64 wire byte counters stay exact above 2^53, derived percentages require a valid pair, aggregate disk is not a root mount | `TestKomariExactByteCountersAndDerivedPercentages`, `TestKomariExactBytesSurviveCollectorHTTPAndMonitorWire` |
| Latest sample selected independently of array order; every UUID/time is validated; equal instants have stable identity; contradictory same-time latest samples fail | `TestKomariLatestSampleIdentityAndConflictRules`, `TestKomariSampleTimeStrictnessAndNormalization`, `TestKomariRejectsMalformedEnvelopeAndForeignSchemas` |
| Duplicate JSON keys, case aliases, malformed Unicode, excessive depth/strings/members/arrays/containers/recent records cannot change interpretation or exceed budgets | `TestKomariCaseAliasesCannotOverrideCanonicalProtocolFields`, `TestKomariJSONRepresentationAndRecentWindowBudgets`, `TestValidJSONUnicodePreservesRepresentation`, `FuzzKomariResourceDecode` |
| Fixed errors never expose tokens or upstream labels; 404 is an unavailable API, not an empty sample; source errors never imply a target outage | `TestKomariCredentialAndFailureBoundaries`, `TestKomariCredentialsAndUnmappedTextNeverLeaveAdapter`, `TestKomariSourceFailureAndEmptyHistoryDoNotRefreshResourceEvidence` |
| A credential shaped like a legal timestamp, integer or closed basis string, including escaped JSON, cannot escape through a report; a later reflection discards earlier reports | `TestKomariCredentialShapedLikeReportDataCannotEscape`, `TestKomariLaterCredentialReflectionDiscardsSuccessfulPrefix`, `TestKomariCredentialGuardUsesJSONEscaping`, `TestKomariValidMetricCredentialReflectionCannotReachCollector` |
| Production registry, real HTTP, runner/outbox/collector/store/view/monitor and mirrored bindings use one sample/read | `TestKomariProductionRegistryThroughRunnerOutboxAPIStoreAndMonitor` |
| Repeat, conflict, late sample, checkpoint and replay preserve original sample time/deadline; expired evidence disappears while display leases remain valid | `TestKomariRepeatedNewConflictingAndLateSamplesKeepUpstreamTime`, `TestKomariCheckpointOutboxReplayAndResourceExpiry` |
| Redirects, oversized bodies, wrong content type, unsupported status and in-flight cancellation remain bounded failures | `TestKomariProductionTransportRefusalsAndUnsupportedStatus`, `TestKomariProductionTransportCancelsAnOutstandingRead` |
| Full runtime cost measured for 1/60/600-record windows, with actual normalized values checked before timing | `BenchmarkKomariRuntimeCollect` |
| Pinned official server, actual Agent v2 reports and compiled CLI; CPU zero, upstream integer rounding, authentication, anonymous reads and atomic failure | `scripts/accept_komari.py` |
| Collector-free Komari API-key/environment/anonymous profiles, saved auth, exact resource bytes, aggregate disk, expiry and source-scoped 401 without token refresh | `direct.TestKomariDirectCredentialModesAndResourceSession` |
| Saved credentials cannot cross adapters or URLs; changed environment keys require explicit save; mixed Beszel/Komari profiles retain both sources | `direct.TestKomariDirectSavedCredentialBoundariesAndMixedProfile` |
| Protected raw admin discovery verifies keys independently of public nodes; public discovery sends no credential; malformed identities, duplicate keys, page budgets and cancellation fail without fallback | `komari.TestDiscoveryReadOnlyAuthenticationAndProjection`, `komari.TestDiscoveryRejectsInvalidResponsesWithoutFallback` |
| Komari inspect/save/list/remove, snapshot/status/server views, TUI source label and monitor stream work without a collector; inspect creates no files and private metadata never reaches output | `app.TestKomariDirectCommandLifecycle` |
| Acceptance assertions reject a source error mislabeled as a target failure or fresh contact; RFC3339Nano order preserves variable fractions and single nanoseconds | `scripts.test_accept_komari.FailedCollectionTests`, `scripts.test_accept_komari.SampleInstantTests` |

## CF-Server-Monitor external source

| Scenario | Automated coverage |
| --- | --- |
| Worker detail requests stay within the configured path and UUID, with anonymous or Bearer JWT authentication. Invalid requests fail before I/O and a later failed read discards the collection. | `TestCFServerMonitorWorkerEndpointAndAuthentication`, `TestCFServerMonitorRequestPreflight`, `TestCFServerMonitorCollectionDiscardsPartialResults` |
| CPU, memory and aggregate disk retain the persisted sample time and units. Malformed and absent metrics never become zero, while a reported zero CPU remains valid. | `TestCFServerMonitorResourceMapping`, `TestCFServerMonitorUnavailableAndInvalidMetrics`, `FuzzCFServerMonitorResource` |
| Production collection, delivery and monitor rendering retain the sample's original deadline across repeated reads and authentication failure. | `TestCFServerMonitorThroughWorkerCollectorAndMonitor` |
| Direct discovery verifies the JWT even on a public Worker, sanitizes the list and respects discovery limits. | `TestCFServerMonitorAuthenticatedDiscovery`, `TestCFServerMonitorDiscoveryRepresentation` |
| An anonymous source can be configured through setup and rendered in the collector-free TUI. A private profile keeps its JWT private and polls new samples without extending their upstream deadlines. | `TestCFServerMonitorDirectSetupAndViewer`, `TestCFServerMonitorDirectPollsSavedWorker` |

## Shared external-source safety (2026-10-22)

- `TestNezhaInventoryReportsOnlyBoundFreshResources` uses the production
  source transport with a synthetic Dashboard. One authenticated inventory
  read publishes the selected server's agent receive time and exact byte
  counters, ignores unbound and never-seen servers, and preserves absent or
  inconsistent counters as unavailable.

Beszel and Komari share safety mechanisms without sharing their protocol
mapping. All regression credentials below are synthetic; numeric/timestamp
fixtures do not establish that PocketBase issues or accepts such tokens.

| Scenario and invariant | Regression coverage |
| --- | --- |
| Both adapters reject ambiguous URLs, unsafe plaintext routes and invalid credential references; only Komari permits an anonymous source | `sourceutil.TestAdaptersShareURLSafetyWithoutChangingCredentialPolicy` |
| Raw header bounds retain each vendor's minimum and prefix budget | `sourceutil.TestVendorCredentialLengthAndCharacterBoundaries` |
| Full object/read plans and already consumed pages stay within limits before credentials or network I/O | `sourceutil.TestCompleteSourceBudgetsAndConsumedPages`, `TestRequestAndPageBudgetsArePreflighted`, `TestKomariCompleteRequestBudgetCheckedBeforeIO` |
| Duplicate keys and invalid Unicode cannot change JSON interpretation; each vendor keeps its structural limits | `sourceutil.TestJSONBudgetPreservesRepresentationAndVendorLimits`, `TestJSONComplexityUTF8AndFilesystemKeyBoundaries`, `TestKomariJSONRepresentationAndRecentWindowBudgets` |
| Common reads honor cancellation and byte bounds, admit only closed IO errors and leave HTTP status interpretation to adapters | `sourceutil.TestControlledReadCancellationBoundsAndClosedErrors` |
| Full raw/escaped credentials, valid integers and normalized times cannot leave either adapter; encoding failures stay failures | `sourceutil.TestGuardReportRawEscapedNumericAndEncodingFailures`, `TestBeszelCredentialShapedLikeReportDataCannotEscape`, `TestKomariCredentialShapedLikeReportDataCannotEscape` |
| A later Beszel object or status credential reflection discards the entire successful prefix, while ignored metadata does not block safe metrics | `TestBeszelLaterCredentialReflectionDiscardsResourceAndStatusPrefix`, `TestBeszelUnmappedCredentialTextStillAllowsSafeMetrics` |
| Production runner/outbox/collector/store never retains a reflected Beszel credential, source contact or target outage | `TestBeszelValidMetricCredentialReflectionCannotReachCollector` |
| Official Komari auth/hidden-node acceptance requires the scenario's exact error code on every observation; unrelated parse/config errors cannot satisfy it | `scripts.test_accept_komari.FailedCollectionTests` |

## CI shutdown and installation regressions (2026-10-22)

- `TestWindowsServiceRejectsUnsupervisedCommands` checks the native service
  command's help and constrains SCM startup to a named worker or collector.

- `TestNamedWorkerBundlesBindDistinctServicesAndDirectories` reviews two
  observers' generated bundles, verifies separate service identities and
  refuses to replace a named worker's outbox during an update.

| Scenario and invariant | Regression coverage |
| --- | --- |
| Cancellation racing a frame acknowledgment still joins the source and attempts one empty, expired `stopped` frame with the same stream identity; final write errors are not retried and unrelated output failures remain failures | `stream.TestCancellationDuringEmitStillStopsAndJoinsSource`, `stream.TestCanceledStreamDoesNotRetryFailedFinalFrame`, `stream.TestCancellationDoesNotHideUnrelatedOutputFailure`, `app.TestMonitorStreamProtocol/SIGTERM` |
| Installation subprocesses honor both caller deadlines and their own operation budget, preserve nonzero exit status and never publish command output; Windows ACL work has a separate bounded cold-start allowance while retaining every permission check | `TestCommandReportsParentCancellation`, `TestCommandOperationBudgetAndSuccessfulExit`, `TestCommandKeepsExitStatusWithoutPrivateOutput`, `TestWindowsInstallationReplacesExplicitACLs`, `TestWindowsACLVerificationRejectsExplicitGrant`, `TestServerBundleScopesKeysAndCertificates` |

## Main-path review regressions (2026-10-22)

| Scenario and invariant | Regression coverage |
| --- | --- |
| Rejecting one observation inside a durable fan-out item preserves its valid neighbors across delivery restart and quarantines only the refused member | `TestFanoutRejectionKeepsValidMembersAcrossRestart` |
| A silent primary cannot consume the entire monitor deadline without attempting its healthy backup | `TestMonitorDeadlineReservesBackupAttempt` |
| Scoped and global snapshots fail over together when only one view is available from the primary | `TestScopedPairFailsOverAsAUnit` |
| An offline recipient cannot exhaust record capacity reserved for healthy destinations, including after restart | `TestRecipientRecordReservationsSurviveRestart`, `TestRecordBudgetMustCoverRecipients` |
| Beszel discovery rejects passwords reflected through object IDs before deriving fallback names or publishing systems | `TestDiscoveryRejectsPasswordInObjectIdentity` |
| A full 256-object direct profile continues collecting after every binding fills its 256-ID deduplication window | `TestFullFleetRetainsCompleteDeduplicationWindow` |
| Direct collection copies and encodes only changed reports; old prepared views and returned snapshots retain independent ownership | `TestSourceUpdateSharesOnlyUnchangedEvidence`, `TestPreparedExternalDeltaOwnsChangedEvidence`, `BenchmarkDirectSourceUpdate` |
| Worker panels retain external report state, deduplicate repeated reports, expire original evidence and drop changed contracts | `TestWorkerLocalExternalEvidence` |
| Collector, direct and worker display paths share immutable external state transactions and threshold rules; durable storage retains observer quotas and commit-before-publication | `TestExternalMergeClonesOnlyAffectedState`, `TestSessionMatchesStoreAndDoesNotRenewOldData`, `TestWorkerLocalExternalEvidence` |
| A viewer remains online through a busy retry even when collector wall time moves backward; refresh is identified by the controlled response, not timestamp ordering | `TestRemoteSnapshotBusyDoesNotFlashOffline` |
| Source attempts release transports on success, adapter failure, invalid reports and cancellation during TLS; detached handshakes cannot accumulate | `TestRuntimeClosesIOOnEveryExit`, `TestSourceCancellationClosesUnfinishedTLS` |
| Collector fleets retain full replay windows; impossible global/observer allocations are refused before startup/reload and runtime errors preserve capacity classification | `TestCollectorFleetReachesReplayWindow`, `TestExternalReplayCapacityPreflight`, `TestExternalBudgetErrorsRemainCapacityErrors` |
| Authorization failures preserve pending single/fan-out samples through restart, without quarantine; credential repair resumes delivery | `TestAuthorizationOutageRetainsPendingSamples`, `TestDeliveryFailureActions` |
| Adapter-invalid source reloads are refused before retiring the active worker/collector scheduler; a subsequent valid reload still succeeds | `TestInvalidSourceReloadPreservesProcess` |
| Direct automatically recovers from HTTP 408 and the entire 5xx class, including 520/522/524; public retry flags match session policy | `TestDirectGatewayFailuresRecoverWithoutManualRetry`, `TestFailureRetryFlagMatchesSessionPolicy`, `TestHTTPFailureClassification` |
| Komari discovery, which owns IO outside the collection runtime, also closes detached TLS work on cancellation | `TestKomariDiscoveryReleasesCanceledTLS` |
| Unchanged direct profiles reuse prepared evidence with zero allocations; content edits still apply even with an unchanged revision and retain ownership | `TestUnchangedProfileRetainsPreparedEvidence`, `BenchmarkProjectionReplacement` |
| Typed storage transaction stages preserve sync-before-publication, conflict admission, migration ordering and background checkpoint recovery | `TestExternalStatePersistsDeduplicatesAndDoesNotRefreshDeadline`, storage sync-lock, admission, downgrade and background-checkpoint regressions |
| Explicit observer-scope rejection of a removed check still isolates that payload; authorization failures remain pending | `TestFanoutRejectionKeepsValidMembersAcrossRestart/removed_check`, `TestDeliveryFailureActions` |
| Collector alert settling captures startup configuration before launching its goroutine, so an immediate reload cannot race that read | `TestInvalidSourceReloadPreservesProcess` under `-race` |

- Connection rotation: a POST already authenticated at the two-minute boundary
  finishes within a 15-second drain; HTTP/1.1 advertises close, HTTP/2 sends
  GOAWAY, and a deduplicated EOF retry preserves all sample IDs and timestamps.
  Covered by `TestTwoMinuteRotationDrainsPOST` and
  `TestPostRotationRetryPreservesSamplesAndIsBounded`.

- Delivery diagnostics distinguish DNS/TCP/TLS and response timeouts, connection
  closure, HTTP throttling with bounded Retry-After, authorization, configuration,
  storage backpressure and acknowledgement format/identity failures. Packet loss
  during a local TLS handshake is `tls_timeout`; a 429 heartbeat budget is
  `rate_limited`, never collector health. Reports use the same vocabulary in
  snapshots, CLI/TUI evidence and worker logs; arbitrary peer strings are omitted.

- Authenticated collector aliases: independent stores have persistent distinct
  `collector_id` values even with the same display name. Worker enrollment
  groups URLs that authenticate as one store into `alternate_urls`, with one
  outbox recipient and ordered address failover; existing URL receipts migrate
  without changing samples. Different identities in an explicit alternate group
  fail closed. Offline startup with multiple targets needs previously verified
  `collector_id` pins; an unverified target requires enrollment before probing.
  Covered by `TestAuthenticatedAliasesDeliverOnceAndFailOver` and
  `TestIndependentCollectorsWithSameDisplayNameRemainReplicas`.

- Running viewer sessions: `topo sessions --json` lists live local viewers;
  `topo diagnose --session ID --json` reads the model that paints that viewer,
  including observer, filters, selected collector, snapshot/cache state, transient
  notices and history errors. Error/retry/recovery events survive successful
  refreshes for up to 30 minutes (64 events). Files are private, writes atomic,
  leases expire after 10 seconds, and normal exit removes the session. Tests:
  `TestDiagnosticsRetainErrorsAfterScreenRecovers`,
  `TestDiagnoseReadsExactViewerStateAndRetainedHistory`.

- Service evidence scope: a WSL access failure plus a passing S2 loopback HTTP
  health check reads `ACCESS FAIL`, with availability up, path down and worker
  online reported separately. A single remote failure leaves application
  availability unknown and gives a configuration quality hint. Set an HTTP
  check's `availability_scope` to `local`, `remote` or `user_entry` to declare
  its role; local requires an observer on the service host without a remote
  path. Loopback checks on that host infer local scope. Scoped/cached views do
  not borrow unseen or stale evidence. Aggregation/alert rules stay unchanged.
  Tests: `TestServiceSeparatesAvailabilityPathAndWorker`,
  `TestSingleRemoteCheckWarnsAndDoesNotConfirmOutage`.

- Safe transport diagnostics preserve stage, stable error/server codes, HTTP
  status, elapsed time, connection reuse and bounded retry outcome. Successful
  delivery retains its most recent failure for 30 minutes; a recovered rotation
  logs an informational recovery. Read clients retain 64 request records and
  publish them through session diagnostics without tokens or payloads. Enriched
  telemetry stays within the existing heartbeat byte budget. Ingress reports
  rolling-window counts from TLS connection state and typed error categories.
  Diagnostic logs include only the stable category. Tests:
  `TestRateLimitRecoveryDiagnosticsReachSnapshotCLIAndTUI`,
  `TestReadDiagnosticsRetainFailureWithoutSecrets`,
  `TestRecoveredRotationIsInformationalAndStructured`,
  `TestIngressKindsUseTypedErrorsAndExpire`, `TestCollectorCountsTLSHandshakeFailures`.

- Collector address failover retries gateway 5xx responses through an authenticated
  alias while retaining sample IDs and timestamps. POST authorization, throttling,
  configuration and storage-budget rejections do not switch addresses. Covered by
  `TestAliasGatewayFailoverPreservesRecipientRejections`.

- Viewer session files are optional: failure to open the diagnostics cache
  produces a notice while remote and terminal viewers continue fetching live
  evidence. Covered by `TestRemoteContinuesWithoutSessionCache` and
  `TestTerminalContinuesWithoutSessionCache`.

- Service assessments keep adapter telemetry and policy violations in reported
  scope, without treating them as application responses or measured path failures.
  Separate HTTP evidence still establishes availability. Covered by
  `TestServiceRuntimeReportsDoNotEstablishReachability` and
  `TestServiceMihomoPolicyKeepsReportedScope`.

- A local HTTP failure below its confirmation threshold and a local check still
  recovering both retain `HEALTH WARN`. Confirmed local failure reads `LOCAL FAIL`;
  completed recovery reads `UP`. Cached, stale and unseen checks cannot supply
  these states. Covered by
  `TestLocalServiceWarningSurvivesConfirmationAndRecovery`.

- Collector address retries retain the most recent failed request through a
  successful alias and later healthy rounds. Total request/address attempts and
  bounded elapsed time describe the whole round; recovery logs distinguish
  address failover from connection rotation. Retained failures expire after
  30 minutes even without another attempt, and enriched heartbeats stay within
  their wire budget. Covered by `TestAliasFailoverRetainsFailedAddressDiagnostics`,
  `TestFailedAliasesKeepBoundedAttemptCounts`,
  `TestCombinedAttemptDurationStaysWithinWireBudget`,
  `TestRecoveredFailoverIsInformationalAndPreservesCause` and
  `TestTransportAddressAttemptsAreBoundedAndBackwardCompatible`.

- Direct local CA isolation: a missing or malformed CA file reports `tls_error`
  on its own source during startup and reconfiguration. Other sources retain
  their polling loops and current samples; fixing the affected configuration
  restores its reads. Structurally invalid candidates still preserve the old
  profile. Covered by `TestSessionLocalTLSFailureIsIsolated` and
  `TestLocalCandidateFailureRetainsOldConfig`.

- Direct expired samples with healthy contact: when every source is connected
  but no selected resource is current and at least one sample has expired,
  `sources.status` adds `reason: samples_stale`. Source contact, counts and
  deadlines retain their own meaning; the TUI says `RESOURCE SAMPLES EXPIRED`.
  Expired contact does not receive that reason. Covered by
  `TestD1SourceStatesCountsAndClocks` and the `stream-expired` contract fixture.

### Concurrent topology editors retain external changes

Open the same valid topology in two editors. Save a name change in the first,
then attempt to save the second draft. The second save is refused, its draft
remains intact, and the first file is unchanged. A formatting-only external
edit and creation at an initially missing path are also conflicts. Batch edits
require both the target and candidate revisions from review. Named regressions:
`TestEditorRefusesExternalChangesAndKeepsDraft`,
`TestEditorRefusesFileCreatedAfterOpening`, and
`TestBatchEditRequiresBothReviewedRevisions`.

### Recent usability regression boundaries

- `TestCLIHelpFollowsLanguageWithoutRenamingOptions` uses `TOPO_LANG` for
  root and login help and a Japanese language flag for history help. Option
  names remain valid CLI input.

- `TestLocalizedAlertsKeepIncidentIdentity` renders grouped notifications
  in Chinese and Japanese with the same idempotency key and incident record.

- `TestNativePreferencesAndEditorLabelsAreLocalized` renders startup settings
  and the topology editor in Chinese and Japanese and preserves probe IDs and
  option values in the draft.

- `TestEscalationRequiresFreshFailureAndPairsClosures` escalates an open
  incident only after its threshold and with fresh evidence. It sends one
  open and one closure for that route while silent, short outages stay out.

- `TestEditorRenamesReferencesAndTogglesCheck` verifies that node references
  follow a renamed ID, rejects duplicate IDs without a partial draft change
  and undoes a check's enable action.

- `TestEditorAddressAndProxyHopEditing` adds a shared address, binds it from
  a proxy hop, refuses deletion while referenced and removes the hop.

- `TestEditorExternalBindingUsesSourceTransportAndSchedule` adds an external
  source in the local editor, converts a network check to a resource binding,
  updates the inherited schedule and refuses to delete a referenced source.

- Structured CLI errors never include the flag parser's rejected values or
  usage text; explicit command help remains available. Covered by
  `TestStructuredErrorsSuppressFlagParserValues`.
- Private JSON assertion values use the same private-file permission rules as
  literal request credentials, including when replacing an existing shared
  topology. Covered by `TestJSONAssertionsRequirePrivateTopology`.
- SSH imports combine repeated exact Host declarations using the first value
  for each option. A proxy restriction in any matching block prevents a direct
  probe candidate. Covered by
  `TestSSHRepeatedHostsMergeDeclarationsAndRouteRestrictions`.
- Fixed history windows retain fractional RFC3339 timestamps through the HTTP
  query and response check, without misidentifying a current collector as too
  old. Covered by `TestComparisonPinsWindowsAndRejectsIgnoredAnchor`.
- Related incidents share a declared node only when every contributing check
  names that node. Inline or unresolved targets keep their incident separate.
  Covered by `TestProblemsDoNotInferTargetsForUnboundChecks`.

### Storage, transport and resource regressions

- `TestSecretTopologyChecksAccessOnRootAndFragments` loads a private topology,
  then grants another user read access. Both a standalone file and an included
  fragment must pass the private-file permission or Windows DACL check.
- `TestConfigCloneDetachesEveryMutableField` changes the CPU, memory and disk
  thresholds in a topology copy and verifies the original values survive.
- `TestWeightedPruningKeepsNewestRowsInOrder` expires old samples while
  reducing one observer's share. Interleaved rows of other observers retain
  their order, counts and storage accounting.
- `TestReloadRejectsOldAuthorityForEvidenceReads` checks that history,
  rollups and product status require fresh authorization when a reload
  occurs between request admission and evidence capture.
- `TestViewerRejectionsSurviveUnreadableBodies` preserves an explicit
  authorization failure across snapshot, history and rollup reads.
  `TestViewerErrorReadsHaveTheirOwnBudget` bounds optional error diagnostics.
- `TestEnrollmentRejectionsKeepQueuedSamplesAndStopAliasRetries` retains
  samples through enrollment refusal and delivers them after repair.
  `TestPostDoesNotReplayExplicitRejectionWithCutOffBody` keeps the HTTP
  refusal when an observation POST receives an incomplete error body.
- `TestSourceRejectionsPreserveStatusWithoutReadingErrorPages` keeps the
  upstream status and retry delay when an external source's error body
  cannot be read.
- `TestSourcePagesReuseConnectionsOnlyWithinOneCollection` reads two
  pages per collection and counts one connection for each collection.
- `TestKumaOrdinarySourceRequiresPublishedMembershipAndUpstreamTime` checks
  that removing the selected monitor from a published Uptime Kuma page skips
  the heartbeat download even when other public monitors remain.
- `test_bridge_credentials_must_be_private_regular_and_bounded` checks
  credential files opened by the local browser bridge, including symlinks,
  excessive sizes and shared permissions.
- `test_bridge_directory_indexes_stay_in_the_site_root` applies the local
  bridge's static file boundary to both supported directory index names.
- `test_static_head_sends_headers_without_copying_the_asset` keeps static
  asset size information on bridge HEAD responses and skips body transfer.
- `TestHistoryAndRollupsShareDeadlineAcrossReplicas` completes an unpinned
  history or rollup read from a healthy replica when the primary stalls
  after sending response headers.
- `TestHTTPRedirectKeepsConfiguredVirtualHost` keeps a credentialed check's
  Host override on an allowed absolute redirect to the same transport origin.
- The homepage visibility regression in `site/tests/browser.mjs` keeps one
  pending globe animation frame across repeated visibility notifications.
- `TestSourceIOUsesBoundCredentialAndResponseBudget` checks that a source's
  configured credential and response limit govern every adapter page read.
- `TestSavedAuthBindsTrustedCAPath` checks saved Beszel and bearer credentials
  against the direct source's configured CA path before opening a connection.
- `TestCollectorReadFailureRecoveryAndOwnership` verifies that a monitor stream
  stays unavailable through an outage following a denied read. A fresh
  authorized snapshot restores its evidence.
- `TestClientSourceProjectGuardAndObserverScope` counts one request for a
  scoped summary and a matched pair for a stream showing observer verdicts.
- `TestPrivateSessionLeaseAndLifecycle` verifies that publishing a private
  viewer diagnostics file performs zero file or directory syncs.
- `TestDirectLockWaitsOnlyForContention` returns a storage error immediately
  for an invalid lock path. A canceled edit leaves an absent store untouched.
- `TestBeszelDiscoveryReusesAndClosesHubConnection` completes authentication
  and three discovery pages on one connection, then observes its closure.
- `TestManagementTrustFollowsOpenedPolicy` checks the open file's permissions
  and identity across a policy replacement.
- `TestManagementPathsCheckEveryNamedDirectory` covers parent components in
  paths supplied to management reads, writes and directory creation.
- `TestProfileEditPreservesLastReadableCredentials` verifies that an edit over
  the JSON object limit leaves the previous credentials readable.
  `TestJSONFileLimitIncludesFinalNewline` covers the on-disk byte boundary.
- `TestInvalidLocalAddPreservesExistingChecks` tries an invalid target and an
  invalid interval through the CLI. The saved checks and revision survive both.
- `TestLocalRollupRequestsSkipProbes` counts zero target requests for local
  rollups and one request for a supported raw history read.
- `TestHistoryRejectsConflictingModesBeforeConnection` reports mixed raw
  sample and rollup flags even when the collector has no saved credentials.
- `TestEnrollmentVerificationChecksTLSProjectAndObserver` verifies the
  credential and CA bytes captured from the bundle after its payload
  directory is moved. It and `TestManagementRefusalDoesNotWaitForErrorBody`
  also cover a peer that sends refusal headers while holding the body open.
