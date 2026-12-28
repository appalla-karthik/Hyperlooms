import json
import unittest
from unittest.mock import Mock
from uuid import UUID

from hyperlooms_sdk import LinearStudy, RequesterApiError, RequesterClient


RECIPE = str(UUID(int=501))


class StudyTests(unittest.TestCase):
    def setUp(self):
        self.client = Mock(spec=RequesterClient)
        self.client.get.return_value = {"state": "SUCCEEDED", "recipeId": RECIPE}
        self.client.linear_result.return_value = {"epochs": 20, "bias": 0.0, "weights": [2.0]}
        self.features = [[1], [2], [3], [4], [5]]
        self.study = LinearStudy(RECIPE, self.features, [2, 4, 6, 8, 12], "weather", folds=2)

    def test_resume_preserves_snapshot_order_and_row_weighting(self):
        self.features[0][0] = 800
        first, second = str(UUID(int=1)), str(UUID(int=2))
        upload = self.client._submit_snapshot
        upload.side_effect = [{"jobId": first}, RequesterApiError("timeout"), {"jobId": second}]
        with self.assertRaises(RequesterApiError):
            self.study.submit(self.client)
        self.assertEqual({1: first}, self.study.jobs)
        with self.assertRaises(RequesterApiError):
            self.study.score(self.client)
        self.assertEqual({1: first, 2: second}, self.study.submit(self.client))
        a, b, retry = upload.call_args_list
        self.assertEqual(b, retry)
        self.assertNotEqual(a.args[2], b.args[2])
        self.assertEqual([[2], [4]], json.loads(a.args[1])["features"])
        self.assertEqual([[1], [3], [5]], json.loads(b.args[1])["features"])
        self.assertEqual({"folds": 2, "rows": 5, "predictions": [2, 4, 6, 8, 10],
                          "meanSquaredError": 0.8}, self.study.score(self.client))

    def test_rejects_duplicate_jobs_and_inconsistent_responses(self):
        self.client._submit_snapshot.return_value = {"jobId": str(UUID(int=1))}
        with self.assertRaises(RequesterApiError):
            self.study.submit(self.client)
        self.client._submit_snapshot.return_value = {"jobId": str(UUID(int=2))}
        self.study.submit(self.client)
        self.client.get.return_value["state"] = "RUNNING"
        with self.assertRaises(RequesterApiError):
            self.study.score(self.client)
        self.client.linear_result.assert_not_called()
        self.client.get.return_value["state"] = "SUCCEEDED"
        self.client.linear_result.return_value["weights"] = [2, 2]
        with self.assertRaises(RequesterApiError):
            self.study.score(self.client)

    def test_preflights_every_fold(self):
        for folds in [1, 5, True, 2.0]:
            with self.assertRaises(ValueError):
                LinearStudy(RECIPE, self.features, [1]*5, "test", folds=folds)
        with self.assertRaises(ValueError):
            LinearStudy(RECIPE, [[1], [2], [3]], [1, 2, 3], "tiny", folds=2)

    def test_result_contract(self):
        client = RequesterClient("https://hyperlooms.example", "test")
        result = {"schemaVersion": 1, "device": "cuda", "epochs": 20, "weights": [2],
                  "bias": 0, "meanSquaredError": 0}
        client._request = Mock(return_value=result)
        self.assertEqual(result, client.linear_result(UUID(int=4)))
        for field, bad in [("weights", [True]), ("device", "cpu"), ("meanSquaredError", -1),
                           ("bias", float("inf")), ("epochs", 0), ("schemaVersion", True)]:
            client._request.return_value = {**result, field: bad}
            with self.assertRaises(RequesterApiError):
                client.linear_result(UUID(int=4))
