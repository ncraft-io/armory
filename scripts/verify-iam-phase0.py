"""Build the IAM toolchain and regenerate a disposable source snapshot."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

ARMORY = Path(__file__).resolve().parents[1]
MODULES = ("go", "client-go", "service-go")


def run(cwd, *cmd, **kwargs):
    print(f"[{cwd.name}]", *cmd, flush=True)
    subprocess.run(cmd, cwd=cwd, check=True, env={**os.environ, "GOWORK": "off"}, **kwargs)


def snapshot(root, dest, paths):
    names = subprocess.check_output(
        ["git", "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", *paths],
        cwd=root,
    )
    for name in names.split(b"\0"):
        if not name:
            continue
        path = Path(os.fsdecode(name))
        if (root / path).is_file():
            (dest / path).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(root / path, dest / path)


def digest(path):
    with path.open("rb") as stream:
        result = hashlib.sha256()
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            result.update(block)
    return result.hexdigest()


def inventory(root):
    return {p.relative_to(root): digest(p) for p in root.rglob("*") if p.is_file()}


def verify(tmp, mojo, ncraft):
    armory = tmp / "armory"
    snapshot(ARMORY, armory, [*MODULES, "mojo", "package.mojo", "openapi", "protobuf",
                              "document", "scripts/test-iam-console.cjs", "docs/iam/Armory_IAM_现有接口授权清单.md"])
    if ncraft is not None:
        snapshot(ncraft, tmp / "ncraft", ["go"])
        for name in MODULES:
            run(armory / name, "go", "mod", "edit", "-replace=github.com/ncraft-io/ncraft/go=../../ncraft/go")
            run(armory / name, "go", "mod", "tidy")
    if mojo is None:
        # Build the exact compiler recorded in the API module, including its
        # embedded IDL packages. A sibling source checkout is optional.
        info = subprocess.check_output(
            ["go", "mod", "download", "-json", "github.com/mojo-lang/mojo/go"],
            cwd=armory / "go", env={**os.environ, "GOWORK": "off"},
        )
        module = json.loads(info)
        mojo_go = Path(module["Dir"])
        print("Mojo module", module["Version"], flush=True)
    else:
        mojo_go = mojo / "go"
    cli = tmp / "mojo"
    run(mojo_go, "go", "build", "-mod=readonly", "-trimpath", "-o", cli, "./cmd/mojo")
    print("Mojo SHA-256", digest(cli), flush=True)
    check = ARMORY / "scripts/check-iam-phase0.py"
    run(armory, sys.executable, check, "--root", armory)
    for name in MODULES:
        run(armory / name, "go", "test", "-mod=readonly", "-count=1", "./...")
    before = inventory(armory)
    with tempfile.TemporaryFile() as log:
        try:
            run(armory, cli, "build", "-t", "api,go,service,client", ".", stdout=log, stderr=subprocess.STDOUT)
        except subprocess.CalledProcessError:
            log.seek(0)
            sys.stderr.buffer.writelines(log.readlines()[-30:])
            raise
    after = inventory(armory)
    changed = {p for p in before.keys() | after.keys() if before.get(p) != after.get(p)}
    # Report the existing model template upgrade and table ordering separately.
    # New or missing generated files are always failures.
    secondary = {Path("document/armory/unitable/v1/unitable.md")}
    legacy_models = ("column", "db_query", "group", "permission",
                     "resource", "role", "subject", "table", "user")
    secondary.update(Path(f"service-go/pkg/model/{name}_model.go") for name in legacy_models)
    secondary.intersection_update(before)
    secondary.intersection_update(after)
    for path in sorted(changed & secondary):
        print("Review separately:", path)
    if changed - secondary:
        raise SystemExit("Unexpected regeneration changes: " + ", ".join(map(str, sorted(changed - secondary))))
    run(armory, sys.executable, check, "--root", armory)
    # First pass tested published module boundaries. Now explicitly exercise
    # the regenerated sources, never an older client or API in the module cache.
    for name in ("client-go", "service-go"):
        run(armory / name, "go", "mod", "edit", "-replace=github.com/ncraft-io/armory/go=../go")
    run(armory / "service-go", "go", "mod", "edit", "-replace=github.com/ncraft-io/armory/client-go=../client-go")
    for name in MODULES:
        run(armory / name, "go", "build", "-mod=readonly", "./...")
    run(armory / "service-go", "go", "test", "-mod=readonly", "-count=1", "./...")
    if (armory / "service-go/iam").exists():
        run(mojo_go, "go", "run", "-mod=readonly", "./cmd/iam-diff",
            ARMORY / "service-go/iam", armory / "service-go/iam")
        if (armory / "mojo/armory/auth/audit.mojo").exists():
            print("Phase 3A/3B generation and Armory modules verified. "
                  "Run the browser and ArcKnowledge integration tests separately.")
        elif (armory / "mojo/armory/auth/knowledge.mojo").exists():
            print("Phase 2C generation and Armory modules verified. "
                  "For the joint pilot, run scripts/verify-iam-2c.py.")
        elif (armory / "service-go/iam/fields").is_dir():
            print("Phase 2A/2B verified")
        elif (armory / "service-go/pkg/authing-service/svc/iam.go").exists():
            print("Phase 1B verified")
        else:
            print("Phase 1A verified")
    else:
        print("Phase 0 verified")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--mojo", type=Path, help="build an explicit Mojo checkout instead of the pinned compiler")
    parser.add_argument("--ncraft", type=Path, help="test against an explicit NCraft checkout instead of the pinned module")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="armory-iam0-") as directory:
        verify(Path(directory), args.mojo and args.mojo.resolve(), args.ncraft and args.ncraft.resolve())
