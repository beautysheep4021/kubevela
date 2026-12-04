package northbound

import (
	"net/http"
	"strings"
)

func trainingRunDetail(
	enabled bool,
	runs *sftRunRegistry,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		if !enabled {
			writeError(w, http.StatusServiceUnavailable,
				"本地 SFT 功能未启用")
			return
		}

		// 与准备接口保持相同的访问范围。
		session, ok := requestSession(r)
		if !ok || session.Remote ||
			session.Role != consoleRoleUser ||
			session.Username != "admin" ||
			session.Tenant != "tenant-a" ||
			session.Namespace != "ai-tenant-a" {
			writeError(w, http.StatusForbidden,
				"当前仅支持本地默认使用方账号查询 SFT 运行")
			return
		}

		const prefix = "/api/v1/ai/training/runs/"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			writeError(w, http.StatusNotFound, "运行接口不存在")
			return
		}

		runID := strings.TrimPrefix(r.URL.Path, prefix)
		if runID == "" || strings.Contains(runID, "/") {
			writeError(w, http.StatusNotFound, "运行接口不存在")
			return
		}

		// 只查询已登记记录，不根据请求内容访问容器路径。
		record, exists := runs.get(runID)
		if !exists {
			writeError(w, http.StatusNotFound,
				"未找到运行记录；当前记录仅在本次后端进程中保留")
			return
		}

		writeJSON(w, http.StatusOK, record)
	}
}
