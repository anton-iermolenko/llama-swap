"""Build-time patch for QEngine 2.0.0's four DeepSeek-only timing gates."""

import ast
from pathlib import Path
import sys


def patch(source):
    lines = source.splitlines(keepends=True)
    tree = ast.parse(source)
    gates = []
    for node in ast.walk(tree):
        if not isinstance(node, ast.If) or node.orelse or len(node.body) != 1:
            continue
        assignment = node.body[0]
        if not isinstance(assignment, ast.Assign) or len(assignment.targets) != 1:
            continue
        target, value = assignment.targets[0], assignment.value
        if not (
            isinstance(target, ast.Subscript)
            and isinstance(target.value, ast.Name)
            and target.value.id in {"last", "out", "md"}
            and isinstance(target.slice, ast.Constant)
            and target.slice.value == "timings"
            and isinstance(value, ast.Call)
            and ast.unparse(value) == "timings(st)"
        ):
            continue
        condition = ast.unparse(node.test)
        if condition not in {
            "dsv4",
            "getattr(getattr(gen, 'profile', None), 'is_dsv4', False)",
        }:
            continue
        if assignment.lineno != node.lineno + 1 or assignment.end_lineno != assignment.lineno:
            raise ValueError("Unexpected multiline timing gate; review the upstream source")
        gates.append((node, assignment))
    if len(gates) != 4:
        raise ValueError(f"Expected four DeepSeek timing gates, found {len(gates)}; review the upstream version")

    for node, assignment in gates:
        lines[node.lineno - 1] = ""
        line = lines[assignment.lineno - 1]
        lines[assignment.lineno - 1] = " " * node.col_offset + line.lstrip(" ")
    result = "".join(lines)
    ast.parse(result)
    return result


if __name__ == "__main__":
    path = Path(sys.argv[1])
    result = patch(path.read_text(encoding="utf-8"))
    path.write_text(result, encoding="utf-8")
    print("QEngine: enabled exact timings for all models on four API response paths")
