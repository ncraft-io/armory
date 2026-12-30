"""Test IAM against a disposable PostgreSQL cluster with no TCP listener."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile


def verify(arc):
    root = Path(__file__).resolve().parents[1]
    # Ignore developer connection defaults and service files.
    env = {k: v for k, v in os.environ.items() if not k.startswith("PG")}
    with tempfile.TemporaryDirectory(prefix="iam-pg-", dir="/tmp") as d:
        data = Path(d) / "pg"
        subprocess.run(["initdb", "-D", data, "--no-locale", "-E", "UTF8",
                        "--auth-local=trust", "--auth-host=reject"], check=True, env=env,
                       stdout=subprocess.DEVNULL)
        ctl = ["pg_ctl", "-D", data, "-w"]
        subprocess.run([*ctl, "-l", Path(d) / "postgres.log", "-o",
                        f"-c listen_addresses='' -k {d}", "start"], check=True, env=env)
        try:
            env.update(GOWORK="off", ARMORY_TEST_PG_SOCKET=d)
            run = ["go", "test", "-mod=readonly", "-count=1", "-v", "-run"]
            expected = {"TestPostgresScope", "TestPublishedScopeAcrossServices", "TestDataOperations"}
            pattern = "^(" + "|".join(sorted(expected)) + ")$"
            result = subprocess.run([*run, pattern, "-json", "./pkg/unitable-service/handlers"],
                                    env=env, cwd=root / "service-go", text=True, stdout=subprocess.PIPE)
            expected.add("TestDataOperations/versioned_delete")
            for line in result.stdout.splitlines():
                event = json.loads(line)
                if event["Action"] == "pass":
                    expected.discard(event.get("Test"))
                if "Output" in event:
                    print(event["Output"], end="")
            if result.returncode or expected:
                raise SystemExit(f"Failed, missing or skipped PostgreSQL gates: {sorted(expected)}")
            if arc:
                binary = Path(d) / "arcknowledge"
                subprocess.run(["go", "build", "-mod=readonly", "-o", binary, "./service-go/cmd/api"],
                               cwd=arc, env=env, check=True)
                env.pop("ARCKNOWLEDGE_BROWSER_TEST", None)
                env.pop("ARCKNOWLEDGE_IAM_CONFIG", None)
                env.update(ARCKNOWLEDGE_API_BIN=str(binary), ARMORY_IAM_ENTRY="cloud")
                subprocess.run([*run, "^TestArcKnowledgeJointPilot$", "./pkg/authing-service/handlers"],
                               env=env, cwd=root / "service-go", check=True)
        finally:
            subprocess.run([*ctl, "-m", "fast", "stop"], check=True, env=env)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--arcknowledge", type=Path, help="ArcKnowledge src module")
    verify(parser.parse_args().arcknowledge)
