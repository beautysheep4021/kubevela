package northbound

import (
	"fmt"
	"sync"
)

type sftRunStatus string

const (
	sftRunPrepared  sftRunStatus = "prepared"
	sftRunStarting  sftRunStatus = "starting"
	sftRunRunning   sftRunStatus = "running"
	sftRunSucceeded sftRunStatus = "succeeded"
	sftRunFailed    sftRunStatus = "failed"
	sftRunUnknown   sftRunStatus = "unknown"
)

type sftRunRecord struct {
	Preparation sftPrepareResult `json:"preparation"`
	Status      sftRunStatus     `json:"status"`
}

// 当前进程内的运行记录。
// 尚不具备重启恢复能力，后续执行接入需要持久化状态。
type sftRunRegistry struct {
	mu       sync.Mutex
	runs     map[string]sftRunRecord
	activeID string
}

func newSFTRunRegistry() *sftRunRegistry {
	return &sftRunRegistry{
		runs: make(map[string]sftRunRecord),
	}
}

// register 只能接收后端准备成功的结果，不能直接接收 HTTP 请求体。
func (s *sftRunRegistry) register(result sftPrepareResult) error {
	if result.RunID == "" || !result.Prepared || result.TrainingStarted {
		return fmt.Errorf("只能登记已准备且尚未启动的运行")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.runs[result.RunID]; exists {
		return fmt.Errorf("运行编号已登记: %s", result.RunID)
	}

	s.runs[result.RunID] = sftRunRecord{
		Preparation: result,
		Status:      sftRunPrepared,
	}
	return nil
}

// claimStart 原子地检查并占用启动资格。
// starting 只表示启动请求已被接收，不代表训练进程已经运行。
func (s *sftRunRegistry) claimStart(runID string) (sftRunRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, exists := s.runs[runID]
	if !exists {
		return sftRunRecord{}, fmt.Errorf("未找到已登记的运行: %s", runID)
	}
	if record.Status != sftRunPrepared {
		return sftRunRecord{}, fmt.Errorf(
			"运行 %s 当前状态为 %s，不能重复启动",
			runID, record.Status,
		)
	}
	if s.activeID != "" {
		return sftRunRecord{}, fmt.Errorf(
			"已有平台训练正在启动或运行: %s",
			s.activeID,
		)
	}

	record.Status = sftRunStarting
	s.runs[runID] = record
	s.activeID = runID

	return record, nil
}

func (s *sftRunRegistry) get(runID string) (sftRunRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, exists := s.runs[runID]
	return record, exists
}

// updateStatus 只能由后端执行器或状态核对逻辑调用，不能直接由客户端指定。
// failed 必须表示已确认启动失败或训练进程已退出。
// 无法确认进程状态时，应使用 unknown。
func (s *sftRunRegistry) updateStatus(
	runID string,
	next sftRunStatus,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, exists := s.runs[runID]
	if !exists {
		return fmt.Errorf("未找到运行记录: %s", runID)
	}
	if s.activeID != runID {
		return fmt.Errorf("运行 %s 未持有启动资格", runID)
	}

	allowed := false

	switch record.Status {
	case sftRunStarting:
		allowed = next == sftRunRunning ||
			next == sftRunFailed ||
			next == sftRunUnknown

	case sftRunRunning:
		allowed = next == sftRunSucceeded ||
			next == sftRunFailed ||
			next == sftRunUnknown

	case sftRunUnknown:
		// 后续核对实际进程后，才能恢复确定状态。
		allowed = next == sftRunRunning ||
			next == sftRunSucceeded ||
			next == sftRunFailed
	}

	if !allowed {
		return fmt.Errorf(
			"不允许将运行状态从 %s 改为 %s",
			record.Status, next,
		)
	}

	record.Status = next
	s.runs[runID] = record

	// 只有确认结束后才释放占用。
	if next == sftRunSucceeded || next == sftRunFailed {
		s.activeID = ""
	}

	return nil
}
