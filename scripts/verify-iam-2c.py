"""Run the Armory and ArcKnowledge joint pilot against disposable local data."""

import argparse
import os
from pathlib import Path
import subprocess
import tempfile


def verify(src, race):
    armory = Path(__file__).resolve().parents[1]
    if not (src / "service-go/pkg/pilot").is_dir() or not (src / "go.mod").is_file():
        raise SystemExit("Expected the ArcKnowledge src directory with the 2C pilot")
    env = {**os.environ, "GOWORK": "off"}
    env.pop("ARCKNOWLEDGE_BROWSER_TEST", None)
    env.pop("ARCKNOWLEDGE_ARMORY_KEY", None)
    env.pop("ARCKNOWLEDGE_IAM_CONFIG", None)
    flags = ["-mod=readonly"] + (["-race"] if race else [])
    with tempfile.TemporaryDirectory(prefix="armory-iam-2c-") as tmp:
        binary = Path(tmp) / "arcknowledge"
        subprocess.run(["go", "test", *flags, "-count=1", "./service-go/pkg/pilot"],
                       cwd=src, env=env, check=True)
        subprocess.run(["go", "build", *flags, "-o", binary, "./service-go/cmd/api"],
                       cwd=src, env=env, check=True)
        env["ARCKNOWLEDGE_API_BIN"] = str(binary)
        for mode in ("", "iam"):
            env["ARMORY_IAM_ENTRY"] = mode
            subprocess.run(["go", "test", *flags, "-count=1", "-v", "-run",
                            "^(TestKnowledgeTrustAndCeilings|TestArcKnowledgeJointPilot)$",
                            "./pkg/authing-service/handlers"],
                           cwd=armory / "service-go", env=env, check=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--arcknowledge", type=Path, required=True, help="ArcKnowledge src module")
    parser.add_argument("--race", action="store_true")
    args = parser.parse_args()
    verify(args.arcknowledge.resolve(), args.race)
