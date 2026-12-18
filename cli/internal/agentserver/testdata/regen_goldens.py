"""Regenerate the goldens the agentserver tests compare the Go port against.

The goldens are what the Python LangGraph CLI prints, so they are made by
running it. From a checkout of langchain-ai/langgraph at the commit doc.go
names:

    uv run --python 3.13 --project <langgraph>/libs/cli python regen_goldens.py <langgraph>/libs/cli

Python 3.13 is part of the recipe: other versions word a few of the errors
the goldens hold differently.

The script first copies the Python CLI's example projects and test fixtures
into testdata/projects, which is what both implementations are then run on.
Only the files a CLI reads are copied whole (the configuration, the dependency
files, .dockerignore). Source files are copied empty, since only their presence
is read, and everything else is left out. A large lockfile is replaced by a
one-line stand-in: it is only checked for being there and for Git URLs holding
credentials.

Output that depends on the machine is replaced before it is written: the
directory a case runs in becomes <DIR>, and PyPI's list of langgraph-api
releases and the installed Docker's versions are the fixed ones below.
"""

from __future__ import annotations

import json
import os
import pathlib
import shutil
import sys
import tempfile

os.environ["LANGGRAPH_CLI_NO_ANALYTICS"] = "1"

import langgraph_cli
import langgraph_cli.config
import langgraph_cli.docker
from click.testing import CliRunner
from langgraph_cli.cli import cli
from langgraph_cli.config import (
    config_to_compose,
    config_to_docker,
    validate_config_file,
)

HERE = pathlib.Path(__file__).parent

# The langgraph.json files in the Python CLI's tree: its example projects and
# the fixtures its tests read.
TREE_CONFIGS = [
    "examples/langgraph.json",
    "examples/graphs/langgraph.json",
    "examples/graphs_reqs_a/langgraph.json",
    "examples/graphs_reqs_b/langgraph.json",
    "examples/graph_prerelease_reqs/langgraph.json",
    "examples/graph_prerelease_reqs_fail/langgraph.json",
    "js-examples/langgraph.json",
    "js-monorepo-example/apps/agent/langgraph.json",
    "python-monorepo-example/apps/agent/langgraph.json",
    "uv-examples/simple/langgraph.json",
    "uv-examples/monorepo/apps/agent/langgraph.json",
    "tests/unit_tests/test_config.json",
    "tests/unit_tests/cli/langgraph.json",
]


# What the example projects and fixtures are copied from, relative to libs/cli.
TREES = [
    "examples",
    "js-examples",
    "js-monorepo-example",
    "python-monorepo-example",
    "uv-examples",
    "tests/unit_tests/test_config.json",
    "tests/unit_tests/pipconfig.txt",
    "tests/unit_tests/agent.py",
    "tests/unit_tests/graphs",
    "tests/unit_tests/multiplatform",
    "tests/unit_tests/cli/langgraph.json",
]
SKIPPED_DIRS = {"node_modules", ".venv", "__pycache__", ".git"}
LOCKFILES = {"yarn.lock", "uv.lock", "package-lock.json", "pnpm-lock.yaml"}
LOCKFILE_STAND_IN = (
    "# Left out of the test fixture: only the lockfile's presence is read.\n"
)
# The files whose contents either CLI reads: the configuration, what names a
# project's dependencies, and what shapes its build context.
READ_NAMES = {
    "langgraph.json",
    "test_config.json",
    "package.json",
    "pyproject.toml",
    "setup.py",
    "setup.cfg",
    "requirements.txt",
    "pipconf.txt",
    "pipconfig.txt",
    ".dockerignore",
} | LOCKFILES
# Source files are copied empty: a graph, app or package is found by its
# file's presence, never by what is in it.
SOURCE_SUFFIXES = {".py", ".ts", ".mts"}

# Dockerfile cases run on the copied projects: the config, the options
# config_to_docker is given, and the options of each config_to_compose call.
TREE_DOCKER_CASES = [
    ("examples/langgraph.json", {}, [{}, {"watch": True}]),
    ("examples/graphs/langgraph.json", {}, [{}]),
    (
        "examples/graphs_reqs_a/langgraph.json",
        {},
        [{}, {"engine_runtime_mode": "distributed"}],
    ),
    ("examples/graphs_reqs_b/langgraph.json", {}, [{}]),
    ("examples/graph_prerelease_reqs/langgraph.json", {}, [{}]),
    ("examples/graph_prerelease_reqs_fail/langgraph.json", {}, [{}]),
    ("js-examples/langgraph.json", {}, [{}, {"watch": True}]),
    ("js-monorepo-example/apps/agent/langgraph.json", {}, [{}]),
    (
        "js-monorepo-example/apps/agent/langgraph.json",
        {
            "build_context": "js-monorepo-example",
            "install_command": "yarn install",
            "build_command": "yarn turbo build",
        },
        [],
    ),
    ("python-monorepo-example/apps/agent/langgraph.json", {}, [{}, {"watch": True}]),
    ("uv-examples/simple/langgraph.json", {}, [{}, {"watch": True}]),
    ("uv-examples/monorepo/apps/agent/langgraph.json", {}, [{}]),
    ("tests/unit_tests/test_config.json", {}, [{}]),
    (
        "tests/unit_tests/test_config.json",
        {"base_image": "langchain/langgraph-api", "api_version": "0.2.74"},
        [],
    ),
]

# Dockerfile cases written out as files: docker_cases.json for projects with
# `dependencies`, uv_lock_cases.json for ones built from a uv lockfile.
DOCKER_CASE_FILES = ["docker_cases.json", "uv_lock_cases.json"]

PYPI_VERSIONS = [
    "0.10.0",
    "0.11.0",
    "0.11.1",
    "0.11.2.post1",
    "0.11.5",
    "0.11.6rc1",
    "0.12.0.dev1",
    "0.12.0.dev2",
    "0.12.0.dev3",
    "0.12.0rc1",
    "0.12.0rc2",
    "0.13.0.dev1",
    "0.13.0.dev2",
    "0.99.0",
    "1.0.0",
    "1.1.0rc1",
    "not-a-version",
]
langgraph_cli.config._get_pypi_versions = lambda package_name: list(PYPI_VERSIONS)


def copy_projects(cli_root: pathlib.Path) -> pathlib.Path:
    projects = HERE / "projects"
    shutil.rmtree(projects, ignore_errors=True)
    for tree in TREES:
        source = cli_root / tree
        files = [source] if source.is_file() else sorted(source.rglob("*"))
        for path in files:
            relative = path.relative_to(cli_root)
            if not path.is_file() or SKIPPED_DIRS & set(relative.parts):
                continue
            # Only what a CLI reads is kept: no README, licence, editor or
            # test configuration, prompt text or image.
            source_file = path.suffix in SOURCE_SUFFIXES and not path.name.endswith(
                ".test.ts"
            )
            if path.name not in READ_NAMES and not source_file:
                continue
            target = projects / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            if source_file and path.name != "setup.py":
                target.write_text("", encoding="utf-8")
            elif path.name in LOCKFILES and path.stat().st_size > 20_000:
                target.write_text(LOCKFILE_STAND_IN, encoding="utf-8")
            else:
                shutil.copyfile(path, target)
    return projects.resolve()


def invoke(args: list[str]):
    try:
        runner = CliRunner(mix_stderr=False)
    except TypeError:  # click >= 8.2 always keeps the streams apart
        runner = CliRunner()
    return runner.invoke(cli, args)


def validate_case(text: str, package_json: str | None) -> dict:
    with tempfile.TemporaryDirectory() as tmp:
        directory = pathlib.Path(tmp).resolve()
        config_path = directory / "langgraph.json"
        config_path.write_text(text, encoding="utf-8")
        if package_json is not None:
            (directory / "package.json").write_text(package_json, encoding="utf-8")

        def clean(output: str) -> str:
            return output.replace(str(directory), "<DIR>")

        result = invoke(["validate", "--config", str(config_path)])
        try:
            validated = json.dumps(validate_config_file(config_path))
        except Exception:  # noqa: BLE001 - any failure of the Python CLI is the result
            validated = None
        return {
            "exit_code": result.exit_code,
            "stdout": clean(result.stdout),
            "stderr": clean(result.stderr),
            "validated": validated,
        }


def outcome(run, clean) -> dict:
    try:
        return run()
    except Exception as exc:  # noqa: BLE001 - the error is the golden
        return {"error": clean(str(exc)), "error_type": type(exc).__name__}


def docker_case(
    root: pathlib.Path,
    config_path: pathlib.Path,
    options: dict,
    compose: list[dict],
    mark: str,
) -> dict:
    def clean(output: str) -> str:
        return output.replace(str(root), mark)

    docker_options = dict(options)
    if "build_context" in docker_options:
        docker_options["build_context"] = str(root / docker_options["build_context"])

    def dockerfile() -> dict:
        config = validate_config_file(config_path)
        text, contexts = config_to_docker(config_path, config, **docker_options)
        return {
            "dockerfile": clean(text),
            "contexts": [[name, clean(path)] for name, path in contexts.items()],
        }

    def compose_output(variant: dict):
        def run() -> dict:
            config = validate_config_file(config_path)
            return {"output": clean(config_to_compose(config_path, config, **variant))}

        return run

    return {
        "options": options,
        "result": outcome(dockerfile, clean),
        "compose": [
            {"options": variant, **outcome(compose_output(variant), clean)}
            for variant in compose
        ],
    }


def docker_goldens(projects: pathlib.Path) -> list[dict]:
    cases = []
    for relative, options, compose in TREE_DOCKER_CASES:
        name = relative + (" " + json.dumps(options) if options else "")
        cases.append(
            {
                "name": name,
                "project": True,
                "config_path": relative,
                **docker_case(projects, projects / relative, options, compose, "<DIR>"),
            }
        )
    written = [
        case
        for name in DOCKER_CASE_FILES
        for case in json.loads((HERE / name).read_text(encoding="utf-8"))
    ]
    for case in written:
        with tempfile.TemporaryDirectory() as tmp:
            # A fixed name: the Dockerfile names the project's directory.
            root = pathlib.Path(tmp).resolve() / "project"
            relative = case.get("config_path", "langgraph.json")
            files = {**case["files"], relative: json.dumps(case["config"])}
            for name, content in files.items():
                (root / name).parent.mkdir(parents=True, exist_ok=True)
                (root / name).write_text(content, encoding="utf-8")
            cases.append(
                {
                    "name": case["name"],
                    "project": False,
                    "config_path": relative,
                    "files": files,
                    **docker_case(
                        root,
                        root / relative,
                        case.get("options", {}),
                        case.get("compose", []),
                        "<DIR>",
                    ),
                }
            )
    return cases


# The Docker the goldens pretend is installed. The Go tests put a docker on
# PATH that reports the same versions.
CAPABILITIES = langgraph_cli.docker.DockerCapabilities(
    version_docker=langgraph_cli.docker.Version(26, 1, 1),
    version_compose=langgraph_cli.docker.Version(2, 27, 0),
    healthcheck_start_interval=True,
    compose_type="plugin",
)
langgraph_cli.docker.check_capabilities = lambda runner: CAPABILITIES

# `dockerfile` runs: the config, under testdata/projects, the arguments after
# the save path, and whether a .env is already beside the Dockerfile.
DOCKERFILE_COMMAND_CASES = [
    ("examples/langgraph.json", [], False),
    ("examples/graphs/langgraph.json", ["--add-docker-compose"], False),
    ("examples/graphs/langgraph.json", ["--add-docker-compose"], True),
    (
        "examples/graphs_reqs_a/langgraph.json",
        ["--add-docker-compose", "--base-image", "langchain/langgraph-server:0.2"],
        False,
    ),
    (
        "examples/graphs_reqs_b/langgraph.json",
        ["--engine-runtime-mode", "distributed"],
        False,
    ),
    (
        "examples/graphs_reqs_b/langgraph.json",
        ["--engine-runtime-mode", "distributed", "--base-image", "my/image"],
        False,
    ),
    (
        "js-examples/langgraph.json",
        ["--api-version", "0.3", "--add-docker-compose"],
        False,
    ),
    ("python-monorepo-example/apps/agent/langgraph.json", [], False),
    ("uv-examples/simple/langgraph.json", [], False),
    ("tests/unit_tests/test_config.json", [], False),
    (
        "examples/graph_prerelease_reqs/langgraph.json",
        ["--api-version", "~=9.1.0"],
        False,
    ),
]

# compose() calls: the capability that changes its output, then its keyword
# arguments.
COMPOSE_CASES = [
    (False, {"port": 8123}),
    (True, {"port": 8123}),
    (False, {"port": 8123, "postgres_uri": "custom_postgres_uri"}),
    (True, {"port": 2024, "postgres_uri": "custom_postgres_uri"}),
    (True, {"port": 8123, "image": "my-image:latest"}),
    (False, {"port": 8123, "engine_runtime_mode": "distributed"}),
    (
        True,
        {
            "port": 8123,
            "engine_runtime_mode": "distributed",
            "postgres_uri": "custom_postgres_uri",
        },
    ),
    (
        True,
        {"port": 8123, "engine_runtime_mode": "combined_queue_worker", "image": "x"},
    ),
]

DOCKER_VERSIONS = [
    "1.2.3",
    "v1.2.3",
    "1.2.3-alpha",
    "1.2.3+1",
    "1.2.3-alpha+build",
    "1.2",
    "1",
    "v28.1.1+1",
    "2.0.0-beta.1+exp.sha.5114f85",
    "v3.4.5-rc1+build.123",
    "2.27.0\n",
    "25.0.3-desktop.1",
]


def dockerfile_command_goldens(projects: pathlib.Path) -> list[dict]:
    cases = []
    for relative, args, has_env in DOCKERFILE_COMMAND_CASES:
        with tempfile.TemporaryDirectory() as tmp:
            out = pathlib.Path(tmp).resolve() / "out"
            out.mkdir()
            if has_env:
                (out / ".env").write_text("MINE=1\n", encoding="utf-8")

            def clean(output: str, out: pathlib.Path = out) -> str:
                return output.replace(str(projects), "<DIR>").replace(str(out), "<OUT>")

            result = invoke(
                [
                    "dockerfile",
                    str(out / "Dockerfile"),
                    "--config",
                    str(projects / relative),
                    *args,
                ]
            )
            error = None
            if result.exception is not None and not isinstance(
                result.exception, SystemExit
            ):
                error = {
                    "error": clean(str(result.exception)),
                    "error_type": type(result.exception).__name__,
                }
            cases.append(
                {
                    "name": " ".join(
                        [relative, *args, *(["(.env exists)"] if has_env else [])]
                    ),
                    "config_path": relative,
                    "args": args,
                    "has_env": has_env,
                    "exit_code": result.exit_code,
                    "stdout": clean(result.stdout),
                    "stderr": clean(result.stderr),
                    "exception": error,
                    "files": {
                        path.name: clean(path.read_text(encoding="utf-8"))
                        for path in sorted(out.iterdir())
                    },
                }
            )
    return cases


def compose_goldens() -> list[dict]:
    cases = []
    for start_interval, kwargs in COMPOSE_CASES:
        capabilities = CAPABILITIES._replace(healthcheck_start_interval=start_interval)
        cases.append(
            {
                "name": json.dumps([start_interval, kwargs]),
                "healthcheck_start_interval": start_interval,
                "options": kwargs,
                "output": langgraph_cli.docker.compose(capabilities, **kwargs),
            }
        )
    for version in DOCKER_VERSIONS:
        cases.append(
            {
                "name": "version " + version.strip(),
                "version": version,
                "parsed": list(langgraph_cli.docker._parse_version(version)),
            }
        )
    return cases


def validate_goldens(cli_root: pathlib.Path) -> list[dict]:
    cases = []
    for case in json.loads((HERE / "validate_cases.json").read_text(encoding="utf-8")):
        text = case["text"] if "text" in case else json.dumps(case["config"])
        cases.append(
            {
                "name": case["name"],
                "text": text,
                "package_json": case.get("package_json"),
            }
        )
    for relative in TREE_CONFIGS:
        config_path = cli_root / relative
        package_json_path = config_path.parent / "package.json"
        cases.append(
            {
                "name": relative,
                "text": config_path.read_text(encoding="utf-8"),
                "package_json": package_json_path.read_text(encoding="utf-8")
                if package_json_path.is_file()
                else None,
            }
        )
    return [
        {**case, **validate_case(case["text"], case["package_json"])} for case in cases
    ]


# ---------------------------------------------------------------------------
# deploy
# ---------------------------------------------------------------------------

LISTENER_A = {
    "id": "l-a",
    "compute_id": "cluster-a",
    "compute_config": {"k8s_namespaces": ["agents"]},
}
LISTENER_B = {
    "id": "l-b",
    "compute_id": "cluster-b",
    "compute_config": {"k8s_namespaces": ["dev", "prod"]},
}
LISTENER_EMPTY = {
    "id": "l-none",
    "compute_id": "cluster-c",
    "compute_config": {"k8s_namespaces": []},
}
LISTENER_BARE = {"id": "l-bare"}

DEPLOY_INPUTS: list[dict] = [
    *(
        {"kind": "control_plane", "host_url": host_url, "endpoint": endpoint}
        for host_url, endpoint in [
            (None, None),
            ("", ""),
            ("https://api.host.langchain.com", None),
            ("https://eu.api.host.langchain.com/", None),
            ("https://langsmith.example.com/api-host", None),
            ("https://langsmith.example.com/api-host/", "https://other.example.com"),
            ("http://localhost:8080", None),
            ("http://localhost:1980/api-host", None),
            (None, "https://api.smith.langchain.com"),
            (None, "https://api.smith.langchain.com/"),
            (None, "https://eu.api.smith.langchain.com"),
            (None, "https://aws.api.smith.langchain.com/api/v1"),
            (None, "https://dev.api.smith.langchain.com"),
            (None, "https://smith.langchain.com"),
            (None, "https://langsmith.example.com"),
            (None, "https://langsmith.example.com/"),
            (None, "https://langsmith.example.com/api/v1"),
            (None, "https://langsmith.example.com/api"),
            (None, "https://langsmith.example.com/prefix/api/v1"),
            (None, "http://localhost:1984"),
            (None, "http://127.0.0.1:1984/api/v1"),
            (None, "HTTPS://API.SMITH.LANGCHAIN.COM"),
        ]
    ),
    *(
        {
            "kind": "for_workspace",
            "data_plane_url": data_plane_url,
            "endpoint": endpoint,
        }
        for data_plane_url, endpoint in [
            (None, None),
            (None, "https://eu.api.smith.langchain.com"),
            ("https://dp.customer.example", None),
            ("https://dp.customer.example/", "https://api.smith.langchain.com"),
            (
                "https://dp.customer.example/base",
                "https://langsmith.example.com/api/v1",
            ),
            ("http://dp.customer.example", None),
            ("http://localhost:9000", None),
            ("dp.customer.example", None),
        ]
    ),
    *(
        {"kind": "langsmith_api_url", "endpoint": endpoint}
        for endpoint in [
            None,
            "",
            "https://api.smith.langchain.com",
            "https://eu.api.smith.langchain.com/",
            "https://langsmith.example.com",
            "https://langsmith.example.com/api/v1",
            "https://langsmith.example.com/api",
            "https://langsmith.example.com/api/v1/",
            "http://localhost:1984",
        ]
    ),
    *(
        {"kind": "normalize_name", "value": value}
        for value in [
            None,
            "",
            "My Agent",
            "my_agent.v2",
            "--x--",
            "ÉCOLE agent",
            "___",
            "a--b",
            "Agent/Server 01",
            "İstanbul",
        ]
    ),
    *(
        {"kind": "normalize_image_tag", "value": value}
        for value in [
            "",
            "latest",
            "v1.2.3",
            "a_b-c.d",
            "bad tag",
            "v1:2",
            "tag\n",
            "é",
        ]
    ),
    *(
        {"kind": "image_reference", "reference": reference, "digests": digests}
        for reference, digests in [
            ("repo", ["repo@sha256:abc", "other@sha256:abc", "repo:tag"]),
            ("repo:tag", ["repo@sha256:abc"]),
            (
                "registry.example.com:5000/team/app",
                ["registry.example.com:5000/team/app@sha256:1"],
            ),
            (
                "registry.example.com:5000/team/app:v1",
                [
                    "registry.example.com:5000/team/app@sha256:1",
                    "registry.example.com:5000/team/app2@sha256:1",
                ],
            ),
            ("localhost:5000/app", []),
            ("repo@sha256:abc", []),
            ("registry.example.com/app:v1@sha256:abc", []),
            ("", []),
            ("repo:", []),
        ]
    ),
    *(
        {"kind": "push_reference", "push_to": push_to, "tag": tag}
        for push_to, tag in [
            ("registry.example.com/app", None),
            ("registry.example.com/app", "v2"),
            ("registry.example.com/app:v1", None),
            ("registry.example.com/app:v1", "v2"),
            ("registry.example.com/app@sha256:abc", None),
            ("registry.example.com:5000/app", "bad tag"),
            ("registry.example.com/app", ""),
        ]
    ),
    *(
        {"kind": "validate_image_uri", "image_uri": image_uri}
        for image_uri in [
            "",
            "   ",
            "repo:tag",
            " repo@sha256:abc ",
            "registry.example.com/app:v1@sha256:abc",
        ]
    ),
    {
        "kind": "table",
        "table": "deployments",
        "resources": [
            {
                "id": "d-1",
                "name": "alpha",
                "source_config": {"custom_url": "https://alpha.example.com"},
            },
            {"id": "d-2", "name": "", "source_config": {"custom_url": ""}},
            {
                "id": "d-3-long-identifier",
                "name": "a-much-longer-name",
                "source_config": None,
            },
            {"id": 4, "name": "numeric"},
        ],
    },
    {"kind": "table", "table": "deployments", "resources": [{"name": "no id"}]},
    {"kind": "table", "table": "deployments", "resources": []},
    {
        "kind": "table",
        "table": "listeners",
        "resources": [LISTENER_A, LISTENER_B, LISTENER_EMPTY, LISTENER_BARE],
    },
    {"kind": "table", "table": "listeners", "resources": [{"compute_id": "x"}]},
    {
        "kind": "table",
        "table": "revisions",
        "resources": [
            {"id": "r-4", "status": "BUILDING", "created_at": "2026-03-08T04:00:00Z"},
            {"id": "r-3", "status": "DEPLOYED", "created_at": "2026-03-08T03:00:00Z"},
            {
                "id": "r-2",
                "status": "BUILD_FAILED",
                "created_at": "2026-03-08T02:00:00Z",
            },
            {"id": "r-1", "status": "DEPLOYED", "created_at": "2026-03-08T01:00:00Z"},
            {"id": "r-0", "status": "DEPLOYED", "created_at": None},
        ],
    },
    *(
        {"kind": "log_entry", "entry": entry}
        for entry in [
            {"timestamp": 1772928000000, "level": "INFO", "message": "started"},
            {"timestamp": 1772928000123.9, "message": "no level"},
            {"timestamp": "2026-03-08T00:00:00Z", "level": "ERROR", "message": "boom"},
            {"level": "WARNING", "message": "no timestamp"},
            {"message": "bare"},
            {"timestamp": 0, "level": "INFO", "message": "epoch"},
            {"timestamp": None, "level": "", "message": ""},
            {},
        ]
    ),
    *(
        {
            "kind": "placement",
            "listener_id": listener_id,
            "k8s_namespace": namespace,
            "listeners": listeners,
        }
        for listener_id, namespace, listeners in [
            (None, None, []),
            ("l-a", None, []),
            (None, "agents", []),
            (None, None, [LISTENER_A]),
            (None, "agents", [LISTENER_A]),
            (None, "other", [LISTENER_A]),
            (None, None, [LISTENER_B]),
            (None, "prod", [LISTENER_B]),
            (None, None, [LISTENER_EMPTY]),
            (None, None, [LISTENER_A, LISTENER_B]),
            (
                None,
                None,
                [
                    {
                        "id": f"l-{n}",
                        "compute_id": f"c-{n}",
                        "compute_config": {"k8s_namespaces": ["ns"]},
                    }
                    for n in range(12)
                ],
            ),
        ]
    ),
    *(
        {
            "kind": "ensure_unchanged",
            "listener_id": listener_id,
            "k8s_namespace": namespace,
            "image_pull_secrets": secrets,
            "resource": resource,
        }
        for listener_id, namespace, secrets, resource in [
            (None, None, [], {"source": "external_docker"}),
            ("l-a", None, [], {"source": "external_docker"}),
            (
                "l-a",
                None,
                [],
                {"source": "external_docker", "source_config": {"listener_id": None}},
            ),
            (
                "l-a",
                "agents",
                [],
                {"source": "external_docker", "source_config": {"listener_id": "l-a"}},
            ),
            (
                "l-a",
                None,
                [],
                {"source": "external_docker", "source_config": {"listener_id": "l-a"}},
            ),
            (
                "l-a",
                "agents",
                [],
                {
                    "source": "external_docker",
                    "source_config": {
                        "listener_id": "l-a",
                        "listener_config": {"k8s_namespace": "agents"},
                    },
                },
            ),
            (
                "l-b",
                "agents",
                [],
                {
                    "source": "external_docker",
                    "source_config": {
                        "listener_id": "l-a",
                        "listener_config": {"k8s_namespace": "agents"},
                    },
                },
            ),
            (
                None,
                "other",
                [],
                {
                    "source": "external_docker",
                    "source_config": {
                        "listener_id": "l-a",
                        "listener_config": {"k8s_namespace": "agents"},
                    },
                },
            ),
            (
                "l-a",
                None,
                [],
                {"source": "external_docker", "source_config": {"listener_id": 7}},
            ),
            (None, None, ["regcred"], {"source": "external_docker"}),
            (
                None,
                None,
                ["regcred"],
                {"source": "external_docker", "source_config": {"resource_spec": None}},
            ),
            (
                None,
                None,
                ["regcred"],
                {
                    "source": "external_docker",
                    "source_config": {
                        "resource_spec": {"image_pull_secrets": [{"name": "regcred"}]}
                    },
                },
            ),
            (
                None,
                None,
                ["b", "a"],
                {
                    "source": "external_docker",
                    "source_config": {
                        "resource_spec": {
                            "image_pull_secrets": [
                                {"name": "a"},
                                {"name": "b"},
                                {"other": 1},
                            ]
                        }
                    },
                },
            ),
            (
                None,
                None,
                ["a"],
                {
                    "source": "external_docker",
                    "source_config": {
                        "resource_spec": {
                            "image_pull_secrets": [{"name": "z"}, {"name": "b"}]
                        }
                    },
                },
            ),
            (
                None,
                None,
                ["a"],
                {
                    "source": "external_docker",
                    "source_config": {"resource_spec": {"image_pull_secrets": "nope"}},
                },
            ),
            (
                None,
                None,
                ["a"],
                {
                    "source": "external_docker",
                    "source_config": {"resource_spec": "nope"},
                },
            ),
        ]
    ),
    *(
        {
            "kind": "create_only",
            "image_pull_secrets": secrets,
            "listener_id": listener_id,
            "push_to": push_to,
            "image_uri": image_uri,
        }
        for secrets, listener_id, push_to, image_uri in [
            ([], None, None, None),
            (["regcred"], None, None, None),
            ([], "l-a", None, None),
            (["regcred"], "l-a", "registry.example.com/app", None),
            (["regcred"], None, None, "repo@sha256:abc"),
            (["Bad_Name"], None, "registry.example.com/app", None),
            (["a" * 254], None, "registry.example.com/app", None),
            (["ok.name-1", "-bad"], None, "registry.example.com/app", None),
        ]
    ),
    *(
        {"kind": "discover_target", "workspaces": workspaces, "tenant_id": tenant_id}
        for workspaces, tenant_id in [
            ([], None),
            ([], "ws-1"),
            ([{"id": "ws-1", "data_plane_url": None}], None),
            ([{"id": "ws-1", "data_plane_url": "https://dp.example"}], None),
            (
                [
                    {"id": "ws-1", "data_plane_url": "https://dp.example"},
                    {"id": "ws-2", "data_plane_url": "https://dp.example"},
                ],
                None,
            ),
            (
                [
                    {"id": "ws-1", "data_plane_url": "https://dp.example"},
                    {"id": "ws-2", "data_plane_url": None},
                ],
                None,
            ),
            (
                [
                    {"id": "ws-1", "data_plane_url": "https://dp.example"},
                    {"id": "ws-2", "data_plane_url": None},
                ],
                "ws-1",
            ),
            (
                [
                    {"id": "ws-1", "data_plane_url": "https://dp.example"},
                    {"id": "ws-2", "data_plane_url": None},
                ],
                "ws-2",
            ),
            (
                [
                    {"id": "ws-1", "data_plane_url": "https://dp.example"},
                    {"id": "ws-2", "data_plane_url": "https://dp2.example"},
                ],
                None,
            ),
            ([{"id": "ws-1", "data_plane_url": None}], "ws-9"),
            (
                [
                    {
                        "id": "0190A5C2-7C4F-7E7A-9A3E-0D4F5A6B7C8D",
                        "data_plane_url": "https://dp.example",
                    }
                ],
                "0190a5c27c4f7e7a9a3e0d4f5a6b7c8d",
            ),
        ]
    ),
    *(
        {
            "kind": "source_config",
            "flags": flags,
            "agent_server_type": agent_server_type,
        }
        for flags in [
            None,
            {"scale_to_zero": True, "dedicated": True, "cli_builds": True},
            {"scale_to_zero": False, "dedicated": True, "cli_builds": True},
            {"scale_to_zero": True, "dedicated": False, "cli_builds": True},
            {"scale_to_zero": False, "dedicated": False, "cli_builds": True},
        ]
        for agent_server_type in [None, "serverless", "dedicated", "dev", "prod"]
    ),
    *(
        {"kind": "secrets", "env": env}
        for env in [
            [],
            [
                ["OPENAI_API_KEY", "sk-1"],
                ["LANGSMITH_API_KEY", "lsv2"],
                ["EMPTY", ""],
                ["LANGSMITH_DEPLOYMENT_NAME", "x"],
                ["PATH", "/bin"],
                ["B", "2"],
            ],
        ]
    ),
    *(
        {
            "kind": "dotenv",
            "content": content,
            "environ": {
                "HOME": "/home/me",
                "SHELL_SECRET": "s3cret",
                "EMPTY_IN_SHELL": "",
            },
        }
        for content in [
            "",
            "A=1\nB=2\n",
            "A=1",
            "﻿A=1\r\nB=2\rC=3\n",
            "PW=pa$word1\nURL=postgres://u:p$ss@h/db\nPW2=\"pa$word2\"\nPW3='pa$word3'\n",
            "A=${HOME}/x\nB=\"${HOME}\"\nC='${HOME}'\nD=${MISSING}\nE=${MISSING:-fallback}\nF=${HOME:-fallback}\n",
            "A=${EMPTY_IN_SHELL:-fallback}\nB=${:-x}\nC=${}\nD=${HOME:x}\nE=${HOME\nF=$HOME ${HOME\n",
            "A=1\nB=${A}2\nA=3\nC=${A}\n",
            "HOME=/file\nA=${HOME}\n",
            "A\nB=${A:-d}\nA=1\nC\n",
            "SHELL_SECRET\nA=${SHELL_SECRET:-d}\n",
            "LANGSMITH_API_KEY=${SHELL_SECRET}\n",
            "export A=1\nexport  B = 2\nexport=3\nexport\n",
            "'quoted key'=1\n''=2\n'open=3\nB=4\n",
            "A = 1 \nB= 2\nC =3\nD=\nE= \nF=   # comment\nG=#notcomment\nH= #comment\n",
            "A=1 # comment\nB=1# not comment\nC=a b  c \t# x\nD=a\t#b #c\n",
            "# comment\n  # indented\n\n\nA=1\n#A=2\n",
            "A=\"multi\nline\"\nB='multi\nline'\nC=1\n",
            "A=\"esc \\n \\t \\\" \\' \\\\ \\x \\a\\b\\f\\r\\v\"\nB='esc \\n \\' \\\\ \\\"'\n",
            'A="unterminated\nB=2\n',
            "A='unterminated\nB=2\n",
            'A="x" trailing\nB=2\n',
            "A=\"x\"  # comment\nB='y'#c\nC=\"\"\nD=''\n",
            'A="ends with backslash\\\\"\nB=2\n',
            'A="\\"\nB=2\n',
            "not a binding\nA=1\n=novalue\nB=2\n",
            'A=1\r\nB=two words\r\n\r\nC="q"\r\n',
            "bad line\rA=1\r\nB=2\n",
            "A=héllo wörld ✓ 🎉\nÜ=1\n",
            "A=1 \nB= 2 \nC=x # c\n",
            "A=a\x0bb\x0c\nB=1\x1c\n",
            "A.B-C=1\nA:B=2\n1A=3\n",
            'A=a=b=c\nB==\nC="a=b"\n',
            "A='it''s'\nB=\"a\"\"b\"\n",
            "A=${B}\nB=1\n",
            "A=${HOME}${SHELL_SECRET}$${HOME}}\n",
            "A=${HO\nME}\nB=1\n",
            'A="${HOME:-a}b}"\nB=${X:-${HOME}}\n',
        ]
    ),
    *(
        {"kind": "set_key", "content": content, "value": value}
        for content, value in [
            (None, "my-agent"),
            ("", "my-agent"),
            ("A=1\n", "my-agent"),
            ("A=1", "my-agent"),
            ("A=1\nLANGSMITH_DEPLOYMENT_NAME=old\nB=2\n", "my-agent"),
            ("export LANGSMITH_DEPLOYMENT_NAME='old'\n", "new"),
            ("# LANGSMITH_DEPLOYMENT_NAME=commented\nA=1\n", "new"),
            (
                '  LANGSMITH_DEPLOYMENT_NAME = "old" # note\nLANGSMITH_DEPLOYMENT_NAME_2=x\n',
                "new",
            ),
        ]
    ),
    *(
        {"kind": "select_source", "flags": flags}
        for flags in [
            {"image_uri": "repo@sha256:abc", "push_to": "registry.example.com/app"},
            {"image_uri": "repo@sha256:abc", "image": "local:tag"},
            {"image_uri": "repo@sha256:abc", "tag": "v1"},
            {"image_uri": "repo@sha256:abc", "remote_build_flag": True},
            {"image_uri": "repo@sha256:abc", "remote_build_flag": False},
            {"image_uri": "repo:tag"},
            {"image_uri": "repo@sha256:abc"},
            {
                "image_uri": "repo@sha256:abc",
                "listener_id": "l-a",
                "k8s_namespace": "agents",
                "image_pull_secrets": ["regcred"],
            },
            {"push_to": "registry.example.com/app", "remote_build_flag": True},
            {
                "push_to": "registry.example.com/app:v1",
                "tag": "v2",
                "image": "local:tag",
            },
            {"push_to": "registry.example.com/app", "image": "local:tag", "tag": "v3"},
            {"image": "local:tag", "remote_build_flag": True},
            {"image": "local:tag", "tag": "bad tag"},
            {"image": "local:tag", "tag": "v9", "image_name": "custom"},
            {"listener_id": "l-a"},
            {"k8s_namespace": "agents"},
            {"image_pull_secrets": ["regcred"]},
        ]
    ),
    *(
        {
            "kind": "metrics",
            "summary": summary,
            "start_time": start_time,
            "end_time": end_time,
        }
        for summary, start_time, end_time in [
            (False, "2026-10-28T00:00:00Z", "2026-10-28T01:00:00Z"),
            (True, "2026-10-28T00:00:00Z", "2026-10-28T01:00:00Z"),
            (False, "2026-10-28T00:00:00+02:00", "2026-10-28T01:00:00.250000"),
        ]
    ),
    *(
        {"kind": "archive", "config": config}
        for config in [
            "examples/langgraph.json",
            "js-examples/langgraph.json",
            "python-monorepo-example/apps/agent/langgraph.json",
            "js-monorepo-example/apps/agent/langgraph.json",
            "uv-examples/monorepo/apps/agent/langgraph.json",
        ]
    ),
    *(
        {"kind": "tracked_packages", "dependencies": dependencies, "files": files}
        for dependencies, files in [
            (["."], {}),
            (["."], {"requirements.txt": "google-adk==1.2.3\nlanggraph\n"}),
            (["."], {"requirements.txt": "google-adk>=1.0\n"}),
            (
                ["."],
                {"requirements.txt": "not-google-adk==1.0\ngoogle-adk-extra==2.0\n"},
            ),
            (
                ["."],
                {
                    "pyproject.toml": '[project]\ndependencies = ["google-adk==0.5.0", "x"]\n'
                },
            ),
            (
                ["."],
                {"pyproject.toml": '[project]\ndependencies = ["thing[google-adk]"]\n'},
            ),
            (
                ["."],
                {
                    "uv.lock": '[[package]]\nname = "google-adk"\nversion = "1.4.2"\n',
                    "pyproject.toml": '[project]\ndependencies = ["google-adk"]\n',
                },
            ),
            (["./sub", ".."], {"sub/requirements.txt": "Google_ADK == 3.0.1\n"}),
            (None, {"requirements.txt": "google-adk\n"}),
            (["pkg-name"], {"requirements.txt": "google-adk==9.9.9\n"}),
        ]
    ),
    {
        "kind": "emitter",
        "calls": [
            ["note", "Note: beta."],
            ["step", 1, "Looking up Agent Server 'x'"],
            ["info", "Found existing Agent Server (ID: d-1)"],
            ["warn", "No Agent Server found. Will create."],
            ["error", "Last build log lines:"],
            ["log", "pip install ..."],
            ["status_url", "https://smith.langchain.com/o/t/host/deployments/d-1"],
            ["status_change", "BUILDING", 5.9],
            ["status_change", "DEPLOYING", 65.2],
            ["status_change", "QUEUED", 3600],
            [
                "result",
                "succeeded",
                "d-1",
                "https://x.example",
                "https://status.example",
            ],
            ["result", "succeeded", "d-1", None, None],
            ["result", "failed", "d-1", None, "https://status.example"],
            ["result", "timed_out", "d-1", None, "https://status.example"],
            ["result", "timed_out", "d-1", None, None],
        ],
    },
]


def deploy_case(case: dict, projects: pathlib.Path, cli_root: pathlib.Path) -> dict:
    import contextlib
    import io
    import logging
    import tarfile
    from unittest import mock

    import click
    import dotenv
    from langgraph_cli import deploy as d
    from langgraph_cli import host_backend as hb
    from langgraph_cli.archive import create_archive
    from langgraph_cli.dependency_tracking import find_tracked_packages
    from langgraph_cli.deployment_metrics import compact_deployment_metrics
    from langgraph_cli.image_reference import ImageReference

    kind = case["kind"]

    def endpoints(value: hb.ControlPlaneEndpoints) -> dict:
        return {
            "control_plane_url": value.control_plane_url,
            "dashboard_url": value.dashboard_url,
            "info_url": value.info_url,
            "is_cloud": value.is_cloud,
        }

    def run() -> object:
        if kind == "control_plane":
            return endpoints(
                hb.ControlPlaneEndpoints.resolve(case["host_url"], case["endpoint"])
            )
        if kind == "for_workspace":
            return endpoints(
                hb.ControlPlaneEndpoints.for_workspace(
                    case["data_plane_url"], case["endpoint"]
                )
            )
        if kind == "langsmith_api_url":
            return hb.langsmith_api_url(case["endpoint"])
        if kind == "normalize_name":
            return d.normalize_name(case["value"])
        if kind == "normalize_image_tag":
            return d.normalize_image_tag(case["value"])
        if kind == "image_reference":
            reference = ImageReference.parse(case["reference"])
            return {
                "repository": reference.repository,
                "tag": reference.tag,
                "text": str(reference),
                "with_tag": str(reference.with_tag("new")),
                "matches": [
                    reference.matches_digest(digest) for digest in case["digests"]
                ],
            }
        if kind == "push_reference":
            return str(d._push_reference(case["push_to"], case["tag"]))
        if kind == "validate_image_uri":
            return d._validate_image_uri(case["image_uri"])
        if kind == "table":
            resources = case["resources"]
            if case["table"] == "deployments":
                return d.DEPLOYMENTS_TABLE.render(
                    [d.DeploymentRow.from_resource(r) for r in resources]
                )
            if case["table"] == "listeners":
                return d.LISTENERS_TABLE.render(
                    [d.Listener.from_resource(r) for r in resources]
                )
            return d.REVISIONS_TABLE.render(d._with_replaced_status(resources))
        if kind == "log_entry":
            return d.format_log_entry(case["entry"])
        if kind == "placement":
            requested = d.RequestedPlacement(case["listener_id"], case["k8s_namespace"])
            placement = requested.among(
                [d.Listener.from_resource(r) for r in case["listeners"]]
            )
            return {
                "summary": placement.summary,
                "source_config": placement.source_config(),
            }
        if kind == "ensure_unchanged":
            settings = d.CreateOnlySettings(
                d.RequestedPlacement(case["listener_id"], case["k8s_namespace"]),
                tuple(case["image_pull_secrets"]),
            )
            settings.ensure_unchanged(
                d.ExistingDeployment.from_resource("d-1", case["resource"])
            )
            return "unchanged"
        if kind == "create_only":
            settings = d.CreateOnlySettings(
                d.RequestedPlacement(case["listener_id"], None),
                tuple(case["image_pull_secrets"]),
            )
            settings.ensure_creatable(case["push_to"], case["image_uri"])
            return {"resource_spec": d._resource_spec(settings.image_pull_secrets)}
        if kind == "discover_target":
            target = d._discover_target(
                [
                    hb.Workspace(w["id"], w["data_plane_url"])
                    for w in case["workspaces"]
                ],
                case["tenant_id"],
            )
            return {
                "tenant_id": target.tenant_id,
                "data_plane_url": target.data_plane_url,
            }
        if kind == "source_config":
            flags = hb.InstanceFlags(**case["flags"]) if case["flags"] else None
            return d._new_deployment_source_config(flags, case["agent_server_type"])
        if kind == "secrets":
            printed = io.StringIO()
            with contextlib.redirect_stdout(printed):
                secrets = d._secrets_from_env(
                    d._env_without_deployment_name(dict(case["env"]))
                )
            return {"secrets": secrets, "printed": printed.getvalue()}
        if kind == "dotenv":
            unparsed: list[int] = []

            class Unparsed(logging.Handler):
                def emit(self, record: logging.LogRecord) -> None:
                    unparsed.append(int(record.args[0]))

            handler = Unparsed()
            logging.getLogger("dotenv.main").addHandler(handler)
            try:
                with mock.patch.dict(os.environ, case["environ"], clear=True):
                    values = dotenv.dotenv_values(stream=io.StringIO(case["content"]))
            finally:
                logging.getLogger("dotenv.main").removeHandler(handler)
            return {
                "values": [[k, v] for k, v in values.items() if v is not None],
                "unparsed": unparsed,
            }
        if kind == "set_key":
            with tempfile.TemporaryDirectory() as tmp:
                path = pathlib.Path(tmp) / ".env"
                if case["content"] is not None:
                    path.write_text(case["content"], encoding="utf-8")
                dotenv.set_key(str(path), "LANGSMITH_DEPLOYMENT_NAME", case["value"])
                return path.read_text(encoding="utf-8")
        if kind == "select_source":
            flags = case["flags"]
            # Docker is taken to be missing, so that only the choices that do
            # not depend on the machine are recorded.
            original = d.can_build_locally
            d.can_build_locally = lambda: (False, "Docker is not installed.")
            printed = io.StringIO()
            try:
                with contextlib.redirect_stdout(printed):
                    source = d._select_source(
                        push_to=flags.get("push_to"),
                        image=flags.get("image"),
                        image_uri=flags.get("image_uri"),
                        image_name=flags.get("image_name"),
                        tag=flags.get("tag"),
                        remote_build_flag=flags.get("remote_build_flag"),
                        placement=d.RequestedPlacement(
                            flags.get("listener_id"), flags.get("k8s_namespace")
                        ),
                        image_pull_secrets=tuple(flags.get("image_pull_secrets", ())),
                    )
            finally:
                d.can_build_locally = original
            described: dict = {"type": type(source).__name__}
            if isinstance(source, d.ManagedRegistrySource):
                described.update(
                    prebuilt_image=source.prebuilt_image,
                    image_name=source.image_name,
                    tag=source.tag,
                )
            if isinstance(source, d.CustomerRegistrySource):
                if isinstance(source.image, d.PublishedImage):
                    described.update(image_uri=source.image.image_uri)
                else:
                    described.update(
                        reference=str(source.image.reference),
                        prebuilt_image=source.image.prebuilt_image,
                    )
            return described
        if kind == "metrics":
            response = json.loads(
                (cli_root / "tests/unit_tests/deployment_metrics.json").read_text()
            )
            return json.dumps(
                compact_deployment_metrics(
                    response,
                    "deployment-id",
                    start_time=case["start_time"],
                    end_time=case["end_time"],
                    summary=case["summary"],
                ),
                separators=(",", ":"),
            )
        if kind == "archive":
            config_path = projects / case["config"]
            config = validate_config_file(config_path)
            printed = io.StringIO()
            with (
                contextlib.redirect_stdout(printed),
                contextlib.redirect_stderr(printed),
                create_archive(config_path, config) as (
                    archive_path,
                    _size,
                    config_rel,
                ),
                tarfile.open(archive_path) as archive,
            ):
                members = sorted(
                    f"{member.name}{'/' if member.isdir() else ''}"
                    for member in archive.getmembers()
                )
            return {"config_rel": config_rel, "members": members}
        if kind == "tracked_packages":
            with tempfile.TemporaryDirectory() as tmp:
                root = pathlib.Path(tmp).resolve() / "project"
                root.mkdir()
                for name, content in case["files"].items():
                    (root / name).parent.mkdir(parents=True, exist_ok=True)
                    (root / name).write_text(content, encoding="utf-8")
                config = (
                    {}
                    if case["dependencies"] is None
                    else {"dependencies": case["dependencies"]}
                )
                return find_tracked_packages(root / "langgraph.json", config)
        if kind == "emitter":
            emitter = d._Emitter(json_mode=False)
            printed = io.StringIO()
            with contextlib.redirect_stdout(printed):
                for name, *args in case["calls"]:
                    if name == "result":
                        status, deployment_id, url, status_url = args
                        emitter.result(
                            status,
                            deployment_id=deployment_id,
                            url=url,
                            status_url=status_url,
                            fallback_status_message="Check status in the LangSmith Agent Server dashboard.",
                        )
                    else:
                        getattr(emitter, name)(*args)
            return printed.getvalue()
        raise ValueError(kind)

    try:
        return {**case, "output": run()}
    except click.ClickException as err:
        return {
            **case,
            "error": err.message,
            "usage": isinstance(err, click.UsageError),
        }
    except ValueError as err:
        return {**case, "error": str(err), "usage": False}


def deploy_goldens(projects: pathlib.Path, cli_root: pathlib.Path) -> list[dict]:
    # The response the metrics cases reshape is the Python tests' fixture.
    shutil.copyfile(
        cli_root / "tests/unit_tests/deployment_metrics.json",
        HERE / "deployment_metrics.json",
    )
    return [deploy_case(case, projects, cli_root) for case in DEPLOY_INPUTS]


def write(name: str, cases: list[dict]) -> None:
    golden = {
        "langgraph_cli_version": langgraph_cli.__version__,
        "pypi_versions": PYPI_VERSIONS,
        "cases": cases,
    }
    (HERE / name).write_text(
        json.dumps(golden, indent=1, ensure_ascii=False) + "\n", encoding="utf-8"
    )


def main() -> None:
    if len(sys.argv) != 2:
        raise SystemExit(__doc__)
    cli_root = pathlib.Path(sys.argv[1]).resolve()
    projects = copy_projects(cli_root)
    write("validate_golden.json", validate_goldens(projects))
    write("docker_golden.json", docker_goldens(projects))
    write("dockerfile_command_golden.json", dockerfile_command_goldens(projects))
    write("compose_golden.json", compose_goldens())
    write("deploy_golden.json", deploy_goldens(projects, cli_root))


if __name__ == "__main__":
    main()
