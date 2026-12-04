package northbound

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteSFTBundleToTemp(t *testing.T) {
	// 将本次测试的临时目录限定在测试专用目录内。
	t.Setenv("TMP", t.TempDir())
	t.Setenv("TEMP", os.Getenv("TMP"))
	t.Setenv("TMPDIR", os.Getenv("TMP"))

	files := map[string][]byte{
		"config.json":       []byte(`{"version":"v1alpha1"}`),
		"train.yaml":        []byte("num_train_epochs: 2\n"),
		"dataset_info.json": []byte(`{"sft_train":{}}`),
		"alpaca.json":       []byte(`[]`),
	}

	dir, err := writeSFTBundleToTemp(files)
	if err != nil {
		t.Fatal(err)
	}

	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s 写入内容不一致", name)
		}
	}

	// 再准备一次，应得到不同目录。
	secondDir, err := writeSFTBundleToTemp(files)
	if err != nil {
		t.Fatal(err)
	}
	if secondDir == dir {
		t.Fatal("不同配置包不应共用临时目录")
	}

	delete(files, "alpaca.json")
	if _, err := writeSFTBundleToTemp(files); err == nil {
		t.Fatal("缺少数据文件时应返回错误")
	}
}
