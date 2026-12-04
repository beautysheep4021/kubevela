package northbound

import (
	"fmt"
	"os"
	"path/filepath"
)

// writeSFTBundleToTemp 将配置包写入新的本机临时目录。
// 成功后由调用方负责删除该目录；失败时自动清理。
func writeSFTBundleToTemp(files map[string][]byte) (string, error) {
	names := []string{
		"config.json",
		"train.yaml",
		"dataset_info.json",
		"alpaca.json",
	}

	// 只允许这四个固定文件名。
	if len(files) != len(names) {
		return "", fmt.Errorf("训练配置包必须包含四个文件")
	}
	for _, name := range names {
		if len(files[name]) == 0 {
			return "", fmt.Errorf("训练文件缺失或为空: %s", name)
		}
	}

	// 每次创建独立目录，不覆盖已有文件。
	dir, err := os.MkdirTemp("", "kubevela-sft-")
	if err != nil {
		return "", fmt.Errorf("创建临时目录失败: %w", err)
	}

	for _, name := range names {
		err := os.WriteFile(filepath.Join(dir, name), files[name], 0600)
		if err != nil {
			// 只清理本函数刚创建的临时目录。
			cleanupErr := os.RemoveAll(dir)
			if cleanupErr != nil {
				return "", fmt.Errorf(
					"写入 %s 失败: %w；清理目录 %s 失败: %v",
					name, err, dir, cleanupErr,
				)
			}
			return "", fmt.Errorf("写入 %s 失败: %w", name, err)
		}
	}

	return dir, nil
}
