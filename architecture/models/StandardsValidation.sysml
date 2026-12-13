package StandardsValidation {
    doc /* SkyView validation boundary. Published OMG specifications govern language meaning;
        the official release supplies pinned libraries, examples and a version-matched pilot checker.
        SkyView's workbench presents the model while published OMG specifications govern its meaning.
        Native checking does not establish complete language, graphical or API conformance. */
    private import ScalarValues::*;
    part def ValidationRun {
        attribute toolchainVerified : Boolean;
        attribute completeSnapshotChecked : Boolean;
        attribute originalSourcesPreserved : Boolean;
        attribute failuresReported : Boolean;
        attribute evidenceMatchesInputs : Boolean;
        attribute versionMatchesInstalledInputs : Boolean;
        attribute previewRequiresOptIn : Boolean;
        attribute projectPinVerified : Boolean;
        attribute updateLookupIndependent : Boolean;
    }
    part def CalculationRun {
        attribute boundOperandsPreserved : Boolean;
        attribute failedEvaluationReported : Boolean;
    }
    part def ProjectSnapshot {
        doc /* Collect bounded UTF-8 SysML/KerML sources within one project, with a draft overlay
            when checking an unsaved browser document. Do not combine independent projects.
            Filesystem notices queue saved snapshots. Periodic scans reconcile missing notices. */
    }
    part def OfficialChecker {
        doc /* Run the pinned pilot with official release libraries in an isolated Java process.
            Verify the publisher's checker before assembling its runtime with pinned dependency updates.
            Verify the runtime checksum before checking models.
            Parse and index all project files before validating. Validation does not execute calculations.
            Explicit calculation requests use the official evaluator on the validated snapshot.
            Realization extraction returns resolved named model subjects, metadata classifiers,
            literal properties and native source locations from the same validated snapshot.
            The adapter verifies the canonical metadata definitions against the optional library source.
            Time out, cancel and bound concurrent processes; failures never become a clean result.
            Prepare saved-file indexes in the background for registered projects. Queue bundled
            examples when opened so unopened examples do not use the native checker. Give newly
            opened and changed source a turn between background projects while keeping one
            background native preparation at a time. The official pilot
            establishes a project-wide name catalogue. Changed resources, affected lookups and their
            dependent resources regenerate semantic fragments. Unaffected fragments are reused from
            a bounded on-disk index. Reassemble the project's references for the chosen file. Verify
            the source snapshot and selected toolchain before publishing new native results.
            Keep draft indexes transient. An editor may stop waiting while a saved-file run continues.
            Report queueing, native execution, index processing and publication separately. A timed-out
            saved-file run stays unavailable for its inputs until explicit retry or an input change.
            Restore navigation in the open editor when the current saved index is ready. Index
            availability is independent of the model's native validation result. */
    }
    part def StandardsCatalogue {
        doc /* Resolve the project's portable bundle lock from operator-provisioned tools.
            Report exact language editions separately from the bundle and the application release.
            External update discovery is advisory and independent of selecting or verifying local tools. */
    }
    part def ValidationService {
        part sources : ProjectSnapshot;
        part checker : OfficialChecker;
        part catalogue : StandardsCatalogue;
        doc /* Shared Go capability used by the application and CLI/CI. Return source hash,
            release provenance and per-file diagnostics. The existing Go parser supplies only
            a partial rendering projection. Its findings remain separately identifiable. */
    }
    part service : ValidationService;
    dependency checkProject from ValidationService::sources to ValidationService::checker;
    package Intent {
        requirement reproducibleInputs {
            subject run : ValidationRun;
            doc /* SV-01: Every reported native result shall identify its release and exact
                source snapshot, using checksum-verified official validator and library inputs.
                The footer and machine-readable identity shall distinguish a verified installed release
                from a missing or mismatched installation. The lock and adapter hashes identify the build. */
            require constraint { run.toolchainVerified and run.evidenceMatchesInputs and run.versionMatchesInstalledInputs }
        }
        requirement publishedBuildDefault {
            subject run : ValidationRun;
            doc /* SV-05: Normal builds shall select an explicitly published OMG language baseline.
                Preview standards require the latest channel; locked builds use the recorded release offline.
                Downloads remain local build outputs, while only their identity lock is source-controlled. */
            require constraint { run.previewRequiresOptIn }
        }
        requirement projectSemantics {
            subject run : ValidationRun;
            doc /* SV-02: Native validation shall resolve the selected project's complete source
                snapshot without leaking declarations from a previous or sibling project. */
            require constraint { run.completeSnapshotChecked }
        }
        requirement projectBundleSelection {
            subject run : ValidationRun;
            doc /* SV-06: A project may pin a configured bundle after its complete saved snapshot
                passes validation against the candidate. Missing or mismatched pins are unavailable.
                Offline update discovery does not change project pins or native tool availability. */
            require constraint { run.projectPinVerified and run.updateLookupIndependent }
        }
        requirement preserveSource {
            subject run : ValidationRun;
            doc /* SV-03: Validation shall preserve saved source files and shall not save a draft. */
            require constraint { run.originalSourcesPreserved }
        }
        requirement honestOutcome {
            subject run : ValidationRun;
            doc /* SV-04: Missing or changed tools, timeout, invalid source and checker failure
                shall not be reported as a passing native check. Edited drafts invalidate displayed evidence.
                Findings inherited from official libraries remain visible separately; strict-library mode
                also fails the result on those dependency defects, without modifying release files. */
            require constraint { run.failuresReported }
        }
        requirement calculationOutcome {
            subject run : CalculationRun;
            doc /* SV-07: Preserve bound operands across nested predicates in explicit scalar
                evaluations. An unevaluated integer sum must remain an evaluation error inside
                a comparison. A successful comparison may legitimately return false. */
            require constraint { run.boundOperandsPreserved and run.failedEvaluationReported }
        }
    }
    package Scenarios {
        use case checkDraft {
            subject system : ValidationService = service;
            objective { doc /* Open a project, edit without saving, explicitly run the official
                checker, inspect per-file messages, correct a defect and rerun. */ }
        }
        use case buildWithStandard {
            subject system : ValidationService = service;
            objective { doc /* Choose published, latest or locked. Resolve and checksum-pin the official
                release, build SkyView with that lock, install matching tools locally, and display their
                verified identity in the footer. Failure must not silently substitute another release. */ }
        }
        use case gateRelease {
            subject system : ValidationService = service;
            objective { doc /* Install verified release tools; check all first-party model projects,
                all pinned unmodified official example projects and negative controls. Retain the newest report,
                including failed attempts. Use the same gate locally, in GitHub and in GitLab. */ }
        }
        verification buildSelection { subject run : ValidationRun; objective { verify Intent::publishedBuildDefault; } }
        verification provenance { subject run : ValidationRun; objective { verify Intent::reproducibleInputs; } }
        verification crossFileIsolation { subject run : ValidationRun; objective { verify Intent::projectSemantics; } }
        verification sourceIntegrity { subject run : ValidationRun; objective { verify Intent::preserveSource; } }
        verification failureCases { subject run : ValidationRun; objective { verify Intent::honestOutcome; } }
        verification bundleSelection { subject run : ValidationRun; objective { verify Intent::projectBundleSelection; } }
        verification calculationResults { subject run : CalculationRun; objective { verify Intent::calculationOutcome; } }
    }
}
