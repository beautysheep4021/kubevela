package training

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestBuildSmokeBundle(t *testing.T) {
	raw, err := os.ReadFile("examples/qwen25-smoke/config.json")
	if err != nil {
		t.Fatal(err)
	}

	config, err := DecodeJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}

	// 模拟网页把训练轮数改成 2。
	config.Parameters.Epochs = 2

	paths := LLaMAFactoryPaths{
		DatasetDir: "/app/data/sft-test",
		TrainFile:  "alpaca.json",
		OutputDir:  "/app/saves/sft-test",
	}

	files, err := BuildSmokeBundle(config, paths)
	if err != nil {
		t.Fatal(err)
	}

	// 四个文件必须齐全且非空。
	for _, name := range []string{
		"config.json",
		"train.yaml",
		"dataset_info.json",
		"alpaca.json",
	} {
		if len(files[name]) == 0 {
			t.Fatalf("文件缺失或为空: %s", name)
		}
	}

	// 检查实际生成的 YAML 参数和路径。
	var train struct {
		Epochs     float64 `yaml:"num_train_epochs"`
		DatasetDir string  `yaml:"dataset_dir"`
		OutputDir  string  `yaml:"output_dir"`
	}
	if err := yaml.Unmarshal(files["train.yaml"], &train); err != nil {
		t.Fatal(err)
	}
	if train.Epochs != 2 {
		t.Fatalf("训练轮数应为 2，实际为 %v", train.Epochs)
	}
	if train.DatasetDir != paths.DatasetDir ||
		train.OutputDir != paths.OutputDir {
		t.Fatalf("生成的路径不正确: %+v", train)
	}

	// 保存的平台参数也必须对应本次请求。
	var saved Config
	if err := json.Unmarshal(files["config.json"], &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Parameters.Epochs != 2 {
		t.Fatal("config.json 未保存本次修改后的轮数")
	}

	// 不能把不匹配的数据版本静默替换为示例数据。
	config.Dataset.Version = "sha256:wrong"
	if _, err := BuildSmokeBundle(config, paths); err == nil {
		t.Fatal("数据版本不匹配时应返回错误")
	}
}
