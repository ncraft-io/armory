"""IAM cutover and optional P1 fault/load and P2 data operation tests. Only synthetic SQLite databases and loopback endpoints."""

import argparse
import json
import os
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[1]
TESTS = {
    "cmd/auth-admin": [
        "TestLegacySQLiteCutover", "TestOfflineMigration",
    ],
    "pkg/dispatch": [
        "TestAuditLostAck", "TestLeaseAndFailureRecovery", "TestHandoffAndReassignment",
        "TestConcurrentNoticeAndRestart", "TestRejectUnsafeRoutesAndRedirect",
        "TestLegacyHandoffRequiresReconciliation",
    ],
    "pkg/authing-service/handlers": [
        "TestStartupAndMigrationRollback", "TestOfflinePolicyConversionAndConflict",
        "TestT23ForwardRollback", "TestPersonalInbox", "TestAgentIdempotentIssueAndExpiry",
        "TestSuccessorClaimAfterExit", "TestNamedEmployeeSubmissions", "TestGovernancePolicyTrail", "TestGovernanceHandoff",
        "TestGovernanceDelivery", "TestGovernanceCompanyTransferAtomic",
        "TestRetiredAndMalformedHTTP", "TestRetiredRPCsAndAmbiguousCredentials",
        "TestAuditDelegationRetentionAndBatch",
    ],
    "pkg/unitable-service/handlers": [
        "TestScopedReadBlocksLegacyAccess", "TestPublishedScopeAcrossServices",
    ],
}


P1 = {
    "pkg/authing": ["TestVendorAcceptance"],
    "pkg/authing-service/handlers": [
        "TestChannelFailureExpiryAndFallback", "TestAgentPermissionLossAndFailure",
        "TestAuditFailureRollsBack", "TestConnectionLimitAndApplicationManager", "TestIAMCapacity",
    ],
    "pkg/dispatch": ["TestMonitoringSnapshot"],
    "pkg/file-service/handlers": ["TestRecordConfiguration", "TestFileRecordDelivery"],
    "pkg/file-service/storage": ["TestReadOnlyRecords"],
}


P2 = {
    "pkg/authing": ["TestDeleteOperationPolicy"],
    "pkg/unitable-service/handlers": [
        "TestDataOperations", "TestDeleteVersionTransport", "TestDeleteQueryParameters",
        "TestDeleteLegacyCompatibility",
    ],
}


def verify(race, p1=False, p2=False):
    tests = {name: entries.copy() for name, entries in TESTS.items()}
    for enabled, group in [(p1, P1), (p2, P2)]:
        if enabled:
            for name, entries in group.items():
                tests.setdefault(name, []).extend(entries)
    expected = {(path, test) for path, names in tests.items() for test in names}
    pattern = "^(" + "|".join(sorted(name for _, name in expected)) + ")$"
    if p2:
        expected.add(("pkg/unitable-service/handlers", "TestDataOperations/versioned_delete"))
    cmd = ["go", "test", "-mod=readonly", "-count=1", "-json"]
    if race:
        cmd.append("-race")
    cmd.extend(["-run", pattern, *("./" + path for path in tests)])
    env = {**os.environ, "GOWORK": "off"}
    env.pop("ARMORY_TEST_COMMAND", None)
    if p1:
        env.setdefault("ARMORY_IAM_CAPACITY", "256")
    result = subprocess.run(cmd, cwd=ROOT / "service-go", env=env, text=True, stdout=subprocess.PIPE)
    for line in result.stdout.splitlines():
        event = json.loads(line)
        if event["Action"] == "pass" and "Test" in event:
            package = event["Package"].removeprefix("github.com/ncraft-io/armory/service-go/")
            expected.discard((package, event["Test"]))
        elif event.get("Test") == "TestIAMCapacity" and "requests=" in event.get("Output", ""):
            print(event["Output"].strip())
        elif event["Action"] in {"build-output", "output"} and result.returncode:
            print(event.get("Output", ""), end="")
    if expected or result.returncode:
        raise SystemExit(f"Failed, missing or skipped IAM gates: {sorted(expected)}")
    print(f"Passed {sum(map(len, tests.values()))} IAM gates (synthetic data, race={race}).")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--race", action="store_true")
    parser.add_argument("--p1", action="store_true", help="include vendor, quota, monitoring and file tests")
    parser.add_argument("--p2", action="store_true", help="include versioned delete and batch rollback tests")
    args = parser.parse_args()
    verify(args.race, args.p1, args.p2)
