"""Run the 2.7i.3a reachability probes from the pinned Ferret worktree."""
import json
import os
from pathlib import Path
import subprocess
import tempfile

EVIDENCE = Path(__file__).resolve().parent
ROOT = Path(subprocess.check_output(
    ["git", "rev-parse", "--show-toplevel"], text=True
).strip())


def split_file(files, tmp, path, edits):
    original = ROOT / path
    source = original.read_text()
    for old, new in edits:
        if source.count(old) != 1:
            raise ValueError(f"expected one occurrence of {old!r} in {path}")
        source = source.replace(old, new)
    changed = tmp / original.name
    changed.write_text(source)
    files[str(original)] = str(changed)


def run(tmp, split_first, split_native):
    files = {
        str(ROOT / "pkg/vm/research_embedded_test.go"): str(EVIDENCE / "embedded_test.go.txt"),
        str(ROOT / "pkg/engine/research_native_test.go"): str(EVIDENCE / "native_test.go.txt"),
        str(ROOT / "test/integration/vm/research_retained_test.go"):
            str(EVIDENCE / "retained_call_test.go.txt"),
    }
    if split_first:
        split_file(files, tmp, "pkg/vm/cleanup_route.go", [
            ("r.slots = owned.first[:]", "r.slots = make([]hostAttempt, 1)"),
        ])
    if split_native:
        split_file(files, tmp, "pkg/engine/internal/session/execution.go", [
            ("run.bind(&run.exec, e.extendContext(ctx))",
             "cleanup.WithScope(e.extendContext(ctx), &run.scope)"),
            ("run.bind(&run.materialize, ctx)", "cleanup.WithScope(ctx, &run.scope)"),
        ])
    overlay = tmp / "overlay.json"
    overlay.write_text(json.dumps({"Replace": files}))
    cmd = ["go", "test", "-race", "-v", "-count=5", f"-overlay={overlay}", "-run",
           "^Test(ResearchEmbeddedAttemptReachability|ResearchNativeSiblingReachability|"
           "ResearchRetainedContextDuringNextCall|RunAfterFuncSurvivesExecutionAndMaterialization|"
           "HostAttemptScopeIdentity)$", "./pkg/vm", "./pkg/engine", "./test/integration/vm"]
    env = dict(os.environ, FERRET_SPLIT_FIRST=str(int(split_first)),
               FERRET_SPLIT_NATIVE=str(int(split_native)))
    print(f"split_first={split_first} split_native={split_native}", flush=True)
    subprocess.run(cmd, cwd=ROOT, env=env, check=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        for split_first in (False, True):
            for split_native in (False, True):
                run(Path(directory), split_first, split_native)
