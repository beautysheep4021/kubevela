package northbound

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestSFTRunRegistryClaimStart(t *testing.T) {
	registry := newSFTRunRegistry()

	if _, err := registry.claimStart("unknown"); err == nil {
		t.Fatal("未登记的运行不应允许启动")
	}

	for _, id := range []string{"sft-first", "sft-second"} {
		err := registry.register(sftPrepareResult{
			RunID:      id,
			Container:  "kubevela-sft-lab",
			DatasetDir: "/app/data/" + id,
			OutputDir:  "/app/saves/" + id,
			Prepared:   true,
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	// 模拟多个请求同时启动同一个运行。
	var successes atomic.Int32
	var group sync.WaitGroup

	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := registry.claimStart("sft-first"); err == nil {
				successes.Add(1)
			}
		}()
	}
	group.Wait()

	if successes.Load() != 1 {
		t.Fatalf("应只有一个启动请求成功，实际为 %d", successes.Load())
	}

	record, ok := registry.get("sft-first")
	if !ok || record.Status != sftRunStarting {
		t.Fatalf("启动后的记录不正确: %+v", record)
	}

	if _, err := registry.claimStart("sft-second"); err == nil {
		t.Fatal("已有运行占用启动资格时，不应启动另一项训练")
	}

	// 重复登记不能把 starting 状态重置成 prepared。
	if err := registry.register(record.Preparation); err == nil {
		t.Fatal("不应允许重复登记运行编号")
	}
}

func TestSFTRunRegistryStatusUpdates(t *testing.T) {
	registry := newSFTRunRegistry()

	for _, id := range []string{"sft-first", "sft-second"} {
		if err := registry.register(sftPrepareResult{
			RunID:    id,
			Prepared: true,
		}); err != nil {
			t.Fatal(err)
		}
	}

	// 未取得启动资格，不能直接变成 running。
	if err := registry.updateStatus("sft-first", sftRunRunning); err == nil {
		t.Fatal("prepared 不应直接变为 running")
	}

	if _, err := registry.claimStart("sft-first"); err != nil {
		t.Fatal(err)
	}
	if err := registry.updateStatus("sft-first", sftRunRunning); err != nil {
		t.Fatal(err)
	}
	if err := registry.updateStatus("sft-first", sftRunUnknown); err != nil {
		t.Fatal(err)
	}

	// 状态不确定时，不得释放占用。
	if _, err := registry.claimStart("sft-second"); err == nil {
		t.Fatal("unknown 状态下不应允许启动另一项训练")
	}

	// 模拟核对后确认训练已成功结束。
	if err := registry.updateStatus("sft-first", sftRunSucceeded); err != nil {
		t.Fatal(err)
	}

	record, _ := registry.get("sft-first")
	if record.Status != sftRunSucceeded {
		t.Fatalf("状态应为 succeeded，实际为 %s", record.Status)
	}

	// 已完成的运行不能重复启动。
	if _, err := registry.claimStart("sft-first"); err == nil {
		t.Fatal("已完成的运行不应再次启动")
	}

	// 已释放占用，另一项训练可以取得启动资格。
	if _, err := registry.claimStart("sft-second"); err != nil {
		t.Fatal(err)
	}

	// 第一项运行的迟到更新不能影响第二项运行。
	if err := registry.updateStatus("sft-first", sftRunFailed); err == nil {
		t.Fatal("不应接受已结束运行的迟到状态更新")
	}
}
