package training

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

// 将已验证的示例数据编译进程序，不依赖启动时的工作目录。
//go:embed examples/qwen25-smoke/alpaca.json
var smokeDataset []byte

// BuildSmokeBundle 根据传入参数生成四个文件的内容。
// 当前只支持已经验证的示例数据集。
// 本函数不写文件、不操作 Docker，也不启动训练。
// paths 必须由后端生成，不能直接使用客户端传入的路径。
func BuildSmokeBundle(
	config Config,
	paths LLaMAFactoryPaths,
) (map[string][]byte, error) {
	if config.Dataset.URI != "dataset://local/qwen25-smoke" {
		return nil, fmt.Errorf("当前只支持 qwen25-smoke 示例数据集")
	}

	// 确保请求中的数据版本与实际使用的数据一致。
	actualVersion := fmt.Sprintf("sha256:%x", sha256.Sum256(smokeDataset))
	if config.Dataset.Version != actualVersion {
		return nil, fmt.Errorf("数据集版本与内置示例数据不一致")
	}

	if paths.TrainFile != "alpaca.json" {
		return nil, fmt.Errorf("示例数据文件名必须为 alpaca.json")
	}

	// 复用已有校验器和 LLaMA-Factory 配置转换器。
	bundle, err := GenerateLLaMAFactory(config, paths)
	if err != nil {
		return nil, err
	}

	// 保存本次传入的平台参数，方便追溯。
	configJSON, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("序列化训练参数失败: %w", err)
	}

	// 返回数据副本，避免调用方修改内置样本。
	datasetCopy := append([]byte(nil), smokeDataset...)

	return map[string][]byte{
		"config.json":       append(configJSON, '\n'),
		"train.yaml":        bundle.TrainYAML,
		"dataset_info.json": bundle.DatasetInfoJSON,
		"alpaca.json":       datasetCopy,
	}, nil
}
