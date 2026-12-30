"""Check IAM HTTP and RPC bindings, compiled declarations and host wiring offline."""

import argparse
import json
import re
from collections import Counter, defaultdict
from pathlib import Path

SERVICES = {"Authing": "auth", "Unitable": "unitable", "File": "file"}
RETIRED = {
    "login": ("sign_in", "sessions"),
    "active_user": ("activate_account", "activations"),
    "update_password": ("change_password", "password_changes"),
}


def compare(label, actual, expected):
    got, want = Counter(actual), Counter(expected)
    if got != want:
        raise SystemExit(f"{label} mismatch\nmissing {want - got}\nunexpected {got - want}")


def inventory(root):
    rows = defaultdict(list)
    doc = (root / "docs/iam/Armory_IAM_现有接口授权清单.md").read_text()
    for line in doc.splitlines():
        header = re.match(r"## armory\.\w+\.v1\.(\w+)", line)
        if header:
            service = header[1]
        row = re.match(r"\| `(\w+)` \| ([^|]+) \|", line)
        if row:
            for verb, path in re.findall(r"`([A-Z]+) ([^`]+)`", row[2]):
                rows[service].append((row[1], verb, path))
    compare("inventory RPCs", [len({r[0] for r in rows[s]}) for s in SERVICES], [39, 32, 3])
    compare("inventory bindings", [len(rows[s]) for s in SERVICES], [47, 33, 4])
    return rows


def mojo_routes(source):
    pending = []
    for line in source.splitlines():
        route = re.match(r'\s*@http\.(\w+)\("([^"]+)"\)', line)
        if route:
            pending.append((route[1].upper(), route[2]))
        method = re.match(r"\s+(\w+)\(", line)
        if method:
            for verb, path in pending:
                yield method[1], verb, path
            pending.clear()


def openapi_routes(source):
    for line in source.splitlines():
        if line.startswith("  /"):
            path = line.strip()[:-1]
        if re.match(r"    (get|post|patch|put|delete|head|options):$", line):
            verb = line.strip()[:-1].upper()
        if line.startswith("      operationId: "):
            yield line.split()[-1], verb, path


def field_contract(method, phase3):
    read = {"rows", "fields", "mask", "filter", "sort", "count"}
    if method in {"get_row", "batch_get_row"} or (method == "list_row" and not phase3):
        return "unitable.columns.v1", read
    if not phase3:
        return None
    if method in {"delete_row", "batch_delete_rows"}:
        return None, {"rows", "fields", "mask", "delete"}
    if method in {"preview_file", "download_file"}:
        return None, {"rows", "fields", method.split("_")[0]}
    v2 = {
        "list_row": read | {"query", "relation"},
        "run_db_query": read | {"query", "relation"},
        "export_row": read | {"export"},
        "get_row_stat": {"rows", "fields", "filter", "count", "aggregate"},
        "create_row": {"rows", "fields", "mask", "create"},
        "update_row": {"rows", "fields", "mask", "update"},
        "batch_create_rows": {"rows", "fields", "mask", "create"},
        "batch_update_rows": {"rows", "fields", "mask", "update"},
    }
    if method in v2:
        return "unitable.columns.v2", v2[method]


def check(root, baseline):
    rows = inventory(root)
    if not baseline:
        auth = rows["Authing"]
        compare("retired aliases", [r[0] for r in auth if r[0] in RETIRED], list(RETIRED) * 2)
        rows["Authing"] = [r for r in auth if r[0] not in RETIRED] + [
            (method, "POST", "/armory/auth/v1/" + suffix) for method, suffix in RETIRED.values()
        ]
    manifests = root / "service-go/iam"
    if not baseline and manifests.exists():
        compare("manifests", [p.stem for p in manifests.glob("*.json")],
                [f"armory.{pkg}.v1.{svc}" for svc, pkg in SERVICES.items()])
        additions = {"save_identity_domain", "save_org_unit", "save_employee", "save_position",
                     "save_assignment", "save_application", "save_admission", "save_delegation",
                     "save_attribute_definition", "get_directory", "get_my_directory", "preview_scope",
                     "leave_company", "preview_users", "import_users", "enter_application"}
        managed = (root / "service-go/pkg/authing-service/svc/iam.go").exists()
        if managed:
            additions.update({"begin_authentication","verify_authentication","complete_authentication",
                              "cancel_authentication","get_my_sessions","revoke_session","switch_company",
                              "open_work_item","get_work_item","claim_work_item","submit_work_item","release_work_item"})
        if "get_my_notices()" in (root / "mojo/armory/auth/v1/authing.mojo").read_text():
            additions.update({"get_my_notices", "read_my_notice"})
        phase2 = (root / "mojo/armory/auth/agent.mojo").exists()
        if phase2:
            additions.update({"begin_step_up", "verify_step_up", "set_agent_access", "preview_agent_access",
                              "list_my_agents", "issue_agent", "rotate_agent", "revoke_agent", "revoke_all_credentials",
                              "probe_agent", "save_data_policy", "get_data_policy", "preview_data_policy",
                              "publish_data_policy", "disable_data_policy"})
        if (root / "mojo/armory/auth/knowledge.mojo").exists():
            additions.update({"resolve_knowledge","resolve_knowledge_agent","delegate_knowledge_task","resolve_knowledge_task"})
        phase3 = (root / "mojo/armory/auth/audit.mojo").exists()
        if phase3:
            additions.update({"send_code", "begin_security_factor", "issue_recovery_codes", "approve_recovery",
                              "managed_directory", "directory_history", "preview_directory_change", "apply_directory_change",
                              "inspect_catalog", "revise_policy", "simulate_policy", "query_audit", "export_audit",
                              "purge_audit", "batch_revoke_agents"})
        for service, package in SERVICES.items():
            full = f"armory.{package}.v1.{service}"
            manifest = json.loads((manifests / (full + ".json")).read_text())
            methods = manifest["methods"]
            old = {r[0] for r in rows[service]}
            extra = additions if service == "Authing" else set()
            if phase3 and service == "File":
                extra = {"preview_file", "download_file"}
            expected = sorted(old | extra)
            if (manifest["version"] != 1 or manifest["service"] != full or
                    [m["rpc"] for m in methods] != [f"/{full}/{method}" for method in expected]):
                raise SystemExit(f"invalid or incomplete IAM manifest for {full}")
            if managed:
                stem = service.lower()
                host = (root / f"service-go/internal/{stem}-server/run.go").read_text()
                unified = (root / "service-go/internal/server/run.go").read_text()
                if ("svc.SecureEndpoints(" not in host or "ValidateIAM(service)" not in host
                        or f"{stem}_server.ValidateIAM(" not in unified):
                    raise SystemExit(f"IAM assembly missing for {service}")
                table = (root / f"service-go/pkg/{stem}-service/svc/iam.go").read_text()
                # Match every field including aliases, not only the RPC count.
                compiled = [tuple(re.findall(r'"([^"]*)"', line)) for line in table.splitlines()
                            if line.strip().startswith("{Name:")]
                compare(full + " compiled descriptors", compiled, [
                    (m["rpc"].rsplit("/", 1)[1], m["rpc"], m["access"], m["credential"],
                     m["requirement"], *m["http"]) for m in methods
                ])
            if phase2:
                fields = json.loads((manifests / "fields" / (full + ".json")).read_text())
                if fields["version"] != 1 or fields["service"] != full:
                    raise SystemExit(f"invalid field manifest for {full}")
                compare(full + " field declarations", [(x["rpc"], x["requirement"]) for x in fields["methods"]],
                        [(x["rpc"], x["requirement"]) for x in methods])
                for row in fields["methods"]:
                    method = row["rpc"].split("/")[-1]
                    expected_fields = field_contract(method, phase3)
                    if expected_fields and (row.get("dynamic"), set(row.get("capabilities", []))) != expected_fields:
                        raise SystemExit(f"missing data execution requirements for {row['rpc']}")
                    for field in row["fields"]:
                        if field["path"].split(".")[-1] in {"password", "secret", "otp", "proof", "token", "qr_code", "challenge", "task_token", "device_token", "codes", "export_data", "destination"} and not field["sensitive"]:
                            raise SystemExit(f"unprotected field in {row['rpc']}")
            current = []
            for m in methods:
                method = m["rpc"].split("/")[-1]
                credential = {"resolve_knowledge_agent":"pat", "resolve_knowledge_task":"task", "probe_agent":"pat","sign_in":"none","begin_authentication":"none","activate_account":"activation",
                              "send_code":"challenge","verify_authentication":"challenge","cancel_authentication":"challenge",
                              "complete_authentication":"challenge"}.get(method, "session")
                if (not m["http"] or sorted(m["http"]) != m["http"] or not m["requirement"]
                        or m["access"] == "unmapped" or m["credential"] != credential):
                    raise SystemExit(f"invalid IAM declaration for {method}")
                for alias in m["http"]:
                    current.append((method, *alias.split(" ", 1)))
            compare(full + " phase 0 compatibility", [r for r in current if r[0] in old], rows[service])
            rows[service] = current
    for service, package in SERVICES.items():
        name = service.lower()
        routes = rows[service]
        methods = {r[0] for r in routes}
        full = f"armory.{package}.v1.{service}"
        stem = f"armory/{package}/v1/{name}"
        compare(full + " IDL", mojo_routes((root / f"mojo/{stem}.mojo").read_text()), routes)
        proto = (root / f"protobuf/{stem}.proto").read_text()
        compare(full + " protobuf", re.findall(r"^\s*rpc (\w+)\(", proto, re.M), methods)
        grpc = (root / f"go/pkg/{stem}_grpc.pb.go").read_text()
        compare(full + " gRPC", re.findall(r'FullMethodName\s*=\s*"/' + re.escape(full) + r'/(\w+)"', grpc), methods)
        server = (root / f"service-go/pkg/{name}-service/svc/transport_http.go").read_text()
        found = re.findall(r'router\.Methods\("(\w+)"\)\.Path\("([^"]+)"\).*?addTracerOption\("(\w+)"\)', server, re.S)
        compare(full + " HTTP", [(rpc, verb, path) for verb, path, rpc in found], routes)
        client = (root / f"client-go/pkg/{name}-client/http_client.go").read_text()
        plain = [(rpc, verb, path.replace("{name:.+}", "{name}")) for rpc, verb, path in routes]
        compare(full + " client", re.findall(r'escapedPath := "([^"]+)"', client), [p for _, _, p in plain])
        api = (root / f"openapi/{stem}.yaml").read_text()
        if baseline and service == "Authing":
            # The old generator reused a PathItem across aliases. These two
            # documentation-only entries were never registered on the server.
            path = "/armory/auth/v1/domains/{domain}/users/{id}"
            plain += [("get_user", "GET", path), ("delete_user", "DELETE", path)]
            print("baseline only: also checking two obsolete OpenAPI operations")
        compare(full + " OpenAPI", openapi_routes(api), plain)
        if service == "Authing" and not baseline:
            for method, _ in RETIRED.values():
                operation = api.split("operationId: " + method + "\n", 1)[1].split("\n  /", 1)[0]
                if "requestBody:" not in operation or "parameters:" in operation:
                    raise SystemExit(f"{method} must use only a body")
        print(f"{full}   RPC {len(methods)}   HTTP {len(routes)}")
    print(f"total RPC {sum(len(set(r[0] for r in routes)) for routes in rows.values())}   HTTP {sum(map(len, rows.values()))}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[1])
    parser.add_argument("--baseline", action="store_true", help="check the original P0/P1 snapshot")
    args = parser.parse_args()
    check(args.root, args.baseline)
