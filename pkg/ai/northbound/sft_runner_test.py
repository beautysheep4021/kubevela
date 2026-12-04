import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import sft_runner


class SFTRunnerFailureTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix="kubevela-sft-test-")
        self.addCleanup(temporary.cleanup)

        self.root = Path(temporary.name)
        self.run_id = "sft-20261204-000000-0123456789abcdef"
        self.data_dir = self.root / "data" / self.run_id
        self.output_dir = self.root / "saves" / self.run_id
        self.data_dir.mkdir(parents=True)
        self.output_dir.mkdir(parents=True)

        # 将脚本中的 /app 路径映射到测试专用临时目录。
        def test_path(value):
            value = str(value)
            if value.startswith("/app/"):
                return self.root / value[len("/app/"):]
            raise AssertionError("意外访问测试范围外路径：" + value)

        paths = patch.object(sft_runner, "Path", side_effect=test_path)
        paths.start()
        self.addCleanup(paths.stop)

        # 即使测试逻辑出错，也不允许真正启动训练进程。
        processes = patch.object(
            sft_runner.subprocess,
            "Popen",
            side_effect=AssertionError("本测试禁止启动训练"),
        )
        self.popen = processes.start()
        self.addCleanup(processes.stop)

    def read_status(self):
        return json.loads(
            (self.data_dir / "status.json").read_text(encoding="utf-8")
        )

    def test_invalid_run_id(self):
        with self.assertRaisesRegex(ValueError, "运行编号格式不正确"):
            sft_runner.run("../other")

        self.assertFalse((self.data_dir / "start.claim").exists())
        self.popen.assert_not_called()

    def test_missing_config_records_failure(self):
        with self.assertRaisesRegex(ValueError, "缺少 train.yaml"):
            sft_runner.run(self.run_id)

        status = self.read_status()
        self.assertEqual(status["status"], "failed")
        self.assertIsNone(status["exitCode"])
        self.assertIsNotNone(status["finishedAt"])
        self.assertIn("缺少 train.yaml", status["message"])
        self.popen.assert_not_called()

    def test_existing_output_is_preserved(self):
        existing = self.output_dir / "existing-result.txt"
        existing.write_text("keep", encoding="utf-8")

        with self.assertRaisesRegex(ValueError, "输出目录非空"):
            sft_runner.run(self.run_id)

        self.assertEqual(existing.read_text(encoding="utf-8"), "keep")
        self.assertEqual(self.read_status()["status"], "failed")
        self.popen.assert_not_called()

    def test_duplicate_start_preserves_previous_status(self):
        # 第一次因缺少配置而失败，留下启动标记和失败记录。
        with self.assertRaises(ValueError):
            sft_runner.run(self.run_id)

        previous = (self.data_dir / "status.json").read_bytes()

        # 再次启动必须被标记拦截，不能覆盖第一次的状态。
        with self.assertRaises(FileExistsError):
            sft_runner.run(self.run_id)

        self.assertEqual(
            (self.data_dir / "status.json").read_bytes(),
            previous,
        )
        self.popen.assert_not_called()


if __name__ == "__main__":
    unittest.main()