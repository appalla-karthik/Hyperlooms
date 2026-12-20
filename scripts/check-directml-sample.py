"""Compare the default dashboard training result with a local reference calculation."""
import hashlib
import json
import math
import sys
from pathlib import Path


def unique(pairs):
    result = dict(pairs)
    if len(result) != len(pairs):
        raise ValueError("duplicate key")
    return result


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
    # Recompute the four-row example independently, without PyTorch or a GPU.
    x = (1, 2, 3, 4)
    w = b = 0.0
    for _ in range(20):
        errors = [w * v + b - 2 * v for v in x]
        w -= 0.01 * 2 * sum(v * e for v, e in zip(x, errors)) / len(x)
        b -= 0.01 * 2 * sum(errors) / len(x)
    loss = sum((w * v + b - 2 * v) ** 2 for v in x) / len(x)
    actual = [result["weights"][0], result["bias"], result["meanSquaredError"]]
    return all(type(a) in (float, int) and math.isfinite(a) and abs(a - ref) <= 0.001
               for a, ref in zip(actual, (w, b, loss)))


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("Usage: python check-directml-sample.py result.json")
    try:
        with Path(sys.argv[1]).open("rb") as f:
            data = f.read(32769)
        valid = len(data) <= 32768 and validate(data)
    except (OSError, ValueError, OverflowError, RecursionError):
        valid = False
    if not valid:
        raise SystemExit("CHECK FAILED. Select the downloaded JSON for the unchanged 20-epoch DirectML sample.")
    print("PASS: sample and reference agree within 0.001. This does not attest GPU usage.")
    print("Result SHA-256:", hashlib.sha256(data).hexdigest())
