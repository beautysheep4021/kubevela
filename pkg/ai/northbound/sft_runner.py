import argparse
import datetime
import fcntl
import json
import os
from pathlib import Path
import re
import subprocess
import sys


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def write_status(data_dir, record):
    # 先写临时文件，再替换，避免查询时读到半份 JSON。
    temporary = data_dir / "status.json.tmp"
    temporary.write_text(
        json.dumps(record, ensure_ascii=False, indent=2),
        encoding="utf-8",
    )
    os.replace(temporary, data_dir / "status.json")


def run(run_id):
    if not re.fullmatch(r"sft-\d{8}-\d{6}-[0-9a-f]{16}", run_id):
        raise ValueError("运行编号格式不正确")

    data_dir = Path("/app/data") / run_id
    output_dir = Path("/app/saves") / run_id

    if not data_dir.is_dir() or not output_dir.is_dir():
        raise ValueError("运行目录尚未准备")
    if data_dir.resolve() != data_dir or output_dir.resolve() != output_dir:
        raise ValueError("运行目录不能通过符号链接指向其他位置")

    # 独占创建标记。即使 Go 后端重启，同一编号也不能重复启动。
    # 此处失败时不能覆盖该运行已有的状态。
    with (data_dir / "start.claim").open("x", encoding="utf-8") as marker:
        marker.write(now())

    record = {
        "runId": run_id,
        "status": "starting",
        "startedAt": now(),
        "finishedAt": None,
        "exitCode": None,
        "message": "",
    }

    try:
        write_status(data_dir, record)

        # 同一容器中的平台训练共用一把锁。
        with Path("/app/saves/.kubevela-sft.lock").open("a") as lock:
            fcntl.flock(lock.fileno(), fcntl.LOCK_EX | fcntl.LOCK_NB)

            # 已有产物时拒绝启动，避免自动恢复旧 checkpoint。
            if any(output_dir.iterdir()):
                raise ValueError("输出目录非空，请准备新的运行")

            config_path = data_dir / "train.yaml"
            if not config_path.is_file():
                raise ValueError("缺少 train.yaml")

            # 确认配置仍指向本次运行目录。
            import yaml

            config = yaml.safe_load(config_path.read_text(encoding="utf-8"))
            if not isinstance(config, dict):
                raise ValueError("train.yaml 必须为配置对象")
            if config.get("dataset_dir") != str(data_dir):
                raise ValueError("数据目录与运行编号不一致")
            if config.get("output_dir") != str(output_dir):
                raise ValueError("输出目录与运行编号不一致")

            env = os.environ.copy()
            env["HF_HUB_OFFLINE"] = "1"
            env["PYTHONUNBUFFERED"] = "1"

            with (data_dir / "train.log").open("w", encoding="utf-8") as log:
                # 将锁传给训练子进程。
                # 即使本脚本意外退出，仍在运行的训练进程也会持有锁。
                with subprocess.Popen(
                    ["llamafactory-cli", "train", str(config_path)],
                    stdout=log,
                    stderr=subprocess.STDOUT,
                    env=env,
                    pass_fds=(lock.fileno(),),
                ) as process:
                    record["status"] = "running"
                    write_status(data_dir, record)
                    record["exitCode"] = process.wait()

            if record["exitCode"] != 0:
                record["status"] = "failed"
                record["message"] = "训练进程异常退出，请查看 train.log"
            else:
                required = [
                    "adapter_model.safetensors",
                    "adapter_config.json",
                    "train_results.json",
                ]
                missing = [
                    name for name in required
                    if not (output_dir / name).is_file()
                ]
                if missing:
                    record["status"] = "failed"
                    record["message"] = "缺少训练产物：" + ", ".join(missing)
                else:
                    record["status"] = "succeeded"

            record["finishedAt"] = now()
            write_status(data_dir, record)

    except Exception as error:
        record["status"] = "failed"
        record["message"] = str(error)
        record["finishedAt"] = now()
        write_status(data_dir, record)
        raise

    return 0 if record["status"] == "succeeded" else 1


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("run_id")
    args = parser.parse_args()

    try:
        sys.exit(run(args.run_id))
    except Exception as error:
        print(f"SFT runner failed: {error}", file=sys.stderr)
        sys.exit(1)