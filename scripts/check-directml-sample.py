"""Compare the default dashboard training result with a local reference calculation."""
import hashlib
import json
import math
import sys
from pathlib import Path
from uuid import UUID


def unique(pairs):
    result = dict(pairs)
    if len(result) != len(pairs):
        raise ValueError("duplicate key")
    return result


def agrees(actual, slope):
    # Recompute the four-row example independently, without PyTorch or a GPU.
    x = (1, 2, 3, 4)
    w = b = 0.0
    for _ in range(20):
        errors = [w * v + b - slope * v for v in x]
        w -= 0.01 * 2 * sum(v * e for v, e in zip(x, errors)) / len(x)
        b -= 0.01 * 2 * sum(errors) / len(x)
    loss = sum((w * v + b - slope * v) ** 2 for v in x) / len(x)
    return all(type(a) in (float, int) and math.isfinite(a) and abs(a - ref) <= 0.001
               for a, ref in zip(actual, (w, b, loss)))


def validate(data):
    result = json.loads(data, object_pairs_hook=unique)
    if type(result) is not dict or set(result) != {
        "schemaVersion", "device", "epochs", "weights", "bias", "meanSquaredError"
    }:
        return False
    if (type(result["schemaVersion"]) is not int or result["schemaVersion"] != 1
            or type(result["epochs"]) is not int or result["epochs"] != 20
            or result["device"] != "directml"
            or type(result["weights"]) is not list or len(result["weights"]) != 1):
        return False
    return agrees([result["weights"][0], result["bias"], result["meanSquaredError"]], 2)


def validate_batch(data):
    result = json.loads(data, object_pairs_hook=unique)
    if type(result) is not dict or set(result) != {"batchId", "fits", "meanSquaredError"}:
        return False
    if type(result["batchId"]) is not str or str(UUID(result["batchId"])) != result["batchId"]:
        return False
    fits = result["fits"]
    if type(fits) is not list or not 2 <= len(fits) <= 4:
        return False
    for i, fit in enumerate(fits, start=1):
        if (type(fit) is not dict or set(fit) != {"number", "weight", "bias", "meanSquaredError"}
                or type(fit["number"]) is not int or fit["number"] != i
                or not agrees([fit["weight"], fit["bias"], fit["meanSquaredError"]], i)):
            return False
    mean = math.fsum(f["meanSquaredError"] for f in fits) / len(fits)
    return (type(result["meanSquaredError"]) in (int, float)
            and math.isclose(result["meanSquaredError"], mean, abs_tol=1e-10))


if __name__ == "__main__":
    batch = len(sys.argv) == 3 and sys.argv[1] == "--batch"
    if not batch and len(sys.argv) != 2:
        raise SystemExit("Usage: python check-directml-sample.py [--batch] result.json")
    try:
        with Path(sys.argv[-1]).open("rb") as f:
            data = f.read(32769)
        valid = len(data) <= 32768 and (validate_batch(data) if batch else validate(data))
    except (OSError, ValueError, OverflowError, RecursionError):
        valid = False
    if not valid:
        raise SystemExit("CHECK FAILED. Use --batch for a combined report, or select the original 20-epoch sample.")
    print("PASS: sample and reference agree within 0.001. This does not attest GPU usage.")
    print("Result SHA-256:", hashlib.sha256(data).hexdigest())
