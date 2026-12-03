import unittest

from capacity_benchmark import make_request_id


class RequestIDTests(unittest.TestCase):
    def test_ids_are_unique_across_levels_and_runs(self):
        first_run = {
            make_request_id("run-1", level, sequence)
            for level in range(1, 6)
            for sequence in range(1, 51)
        }
        repeated_run = {
            make_request_id("run-2", level, sequence)
            for level in range(1, 6)
            for sequence in range(1, 51)
        }

        self.assertEqual(len(first_run), 250)
        self.assertTrue(first_run.isdisjoint(repeated_run))


if __name__ == "__main__":
    unittest.main()
