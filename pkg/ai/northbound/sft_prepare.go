package northbound

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/oam-dev/kubevela/pkg/ai/training"
)

type sftPrepareResult struct {
	RunID           string `json:"runId"`
	Container       string `json:"container"`
	DatasetDir      string `json:"datasetDir"`
	OutputDir       string `json:"outputDir"`
	Prepared        bool   `json:"prepared"`
	TrainingStarted bool   `json:"trainingStarted"`
}

// prepareLocalSFT 是本机 Docker 实验用的文件准备逻辑。
// 容器和路径由后端控制，不接受客户端指定命令或目录。
// 调用方必须完成身份与本地实验功能的访问控制。
func prepareLocalSFT(
	ctx context.Context,
	config training.Config,
) (sftPrepareResult, error) {
	const container = "kubevela-sft-lab"

	// 时间用于阅读，随机后缀用于避免并发请求目录冲突。
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return sftPrepareResult{}, fmt.Errorf("生成运行编号失败: %w", err)
	}

	runID := fmt.Sprintf(
		"sft-%s-%x",
		time.Now().UTC().Format("20060102-150405"),
		suffix[:],
	)

	result := sftPrepareResult{
		RunID:      runID,
		Container:  container,
		DatasetDir: "/app/data/" + runID,
		OutputDir:  "/app/saves/" + runID,
	}

	// 使用本次请求参数生成配置。
	files, err := training.BuildSmokeBundle(
		config,
		training.LLaMAFactoryPaths{
			DatasetDir: result.DatasetDir,
			TrainFile:  "alpaca.json",
			OutputDir:  result.OutputDir,
		},
	)
	if err != nil {
		return result, err
	}

	localDir, err := writeSFTBundleToTemp(files)
	if err != nil {
		return result, err
	}
	// 只清理本次创建的本机临时目录。
	defer os.RemoveAll(localDir)

	// 限制准备操作的总等待时间。
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	runDocker := func(args ...string) error {
		// 直接传参数，不通过 PowerShell 或 bash 拼接执行。
		output, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf(
				"Docker 操作失败: %w；%s",
				err,
				strings.TrimSpace(string(output)),
			)
		}
		return nil
	}

	// 不使用 mkdir -p，已有同名目录时直接失败。
	err = runDocker(
		"exec", container, "mkdir",
		result.DatasetDir, result.OutputDir,
	)
	if err != nil {
		return result, fmt.Errorf(
			"运行 %s 创建目录失败，可能留下部分目录: %w",
			runID, err,
		)
	}

	// 复制目录里的四个文件，而不是再套一层目录。
	source := filepath.ToSlash(localDir) + "/."
	destination := container + ":" + result.DatasetDir + "/"

	if err := runDocker("cp", source, destination); err != nil {
		return result, fmt.Errorf(
			"运行 %s 复制失败，容器目录可能包含不完整文件: %w",
			runID, err,
		)
	}

	result.Prepared = true
	result.TrainingStarted = false
	return result, nil
}
