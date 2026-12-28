"""Private k-fold regression on public data. This does not submit to Preview Circle."""

from __future__ import annotations

import json
import math
from uuid import UUID

from .requester import RequesterApiError, RequesterClient, _KEY


class LinearStudy:
    """Independent training jobs with local, row-weighted held-out scoring.

    Keep this object across retries. Reconstruct it with the same ordered data
    and key to resume after a restart. A transport failure never auto-cancels
    accepted jobs. The private scheduler decides which GPUs actually run them.
    """

    def __init__(self, recipe_id: str | UUID, features: list[list[float]],
                 targets: list[float], key: str, *, folds: int = 2,
                 epochs: int = 20, learning_rate: float = 0.01):
        self._recipe = UUID(str(recipe_id))
        if type(key) is not str or not _KEY.fullmatch(key) or len(key) > 180:
            raise ValueError("invalid study key")
        data = json.loads(RequesterClient._linear_snapshot(features, targets, epochs, learning_rate))
        self._x, self._y = data["features"], data["targets"]
        if type(folds) is not int or not 2 <= folds <= min(4, len(self._y)):
            raise ValueError("expected 2–4 non-empty folds")
        self._epochs = epochs
        self._key = key
        self._snapshots = []
        self._jobs: dict[int, str] = {}
        for fold in range(folds):
            train = [i for i in range(len(self._y)) if i % folds != fold]
            self._snapshots.append(RequesterClient._linear_snapshot(
                [self._x[i] for i in train], [self._y[i] for i in train], epochs, learning_rate))

    @property
    def jobs(self) -> dict[int, str]:
        """One-based fold numbers mapped to confirmed private job IDs."""
        return self._jobs.copy()

    def submit(self, client: RequesterClient) -> dict[int, str]:
        """Resume unconfirmed submissions using the original per-fold keys."""
        for number, snapshot in enumerate(self._snapshots, start=1):
            if number in self._jobs:
                continue
            job = client._submit_snapshot(self._recipe, snapshot,
                                          f"{self._key}:cv{len(self._snapshots)}:{number}")
            job_id = str(UUID(job["jobId"]))
            if job_id in self._jobs.values():
                raise RequesterApiError("duplicate job ID across study folds")
            self._jobs[number] = job_id
        return self.jobs

    def score(self, client: RequesterClient) -> dict:
        """Return predictions in input order only when every fold completed."""
        n = len(self._snapshots)
        if len(self._jobs) != n:
            raise RequesterApiError("study has unconfirmed submissions")
        predictions = [0.0] * len(self._y)
        for number, job_id in self._jobs.items():
            job = client.get(job_id)
            if job["state"] != "SUCCEEDED" or job.get("recipeId") != str(self._recipe):
                raise RequesterApiError(f"fold {number} has no successful matching job")
            fit = client.linear_result(job_id)
            weights = fit["weights"]
            if len(weights) != len(self._x[0]) or fit["epochs"] != self._epochs:
                raise RequesterApiError("result dimensions or rounds do not match the study")
            for row in range(number - 1, len(self._y), n):
                predictions[row] = fit["bias"] + math.fsum(
                    a * b for a, b in zip(weights, self._x[row], strict=True))
        loss = math.fsum((v - y) ** 2 for v, y in zip(predictions, self._y, strict=True))
        return {"folds": n, "rows": len(self._y), "predictions": predictions,
                "meanSquaredError": loss / len(self._y)}
