"""IAM P0 cutover gates. Only synthetic SQLite databases and loopback endpoints."""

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


def verify(race):
    expected = {(path, test) for path, tests in TESTS.items() for test in tests}
    pattern = "^(" + "|".join(sorted(name for _, name in expected)) + ")$"
    cmd = ["go", "test", "-mod=readonly", "-count=1", "-json"]
    if race:
        cmd.append("-race")
    cmd.extend(["-run", pattern, *("./" + path for path in TESTS)])
    env = {**os.environ, "GOWORK": "off"}
    env.pop("ARMORY_TEST_COMMAND", None)
    result = subprocess.run(cmd, cwd=ROOT / "service-go", env=env, text=True, stdout=subprocess.PIPE)
    for line in result.stdout.splitlines():
        event = json.loads(line)
        if event["Action"] == "pass" and "Test" in event:
            package = event["Package"].removeprefix("github.com/ncraft-io/armory/service-go/")
            expected.discard((package, event["Test"]))
        elif event["Action"] in {"build-output", "output"} and result.returncode:
            print(event.get("Output", ""), end="")
    if expected or result.returncode:
        raise SystemExit(f"Failed, missing or skipped IAM gates: {sorted(expected)}")
    print(f"Passed {sum(map(len, TESTS.values()))} IAM P0 gates (synthetic data, race={race}).")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--race", action="store_true")
    verify(parser.parse_args().race)
