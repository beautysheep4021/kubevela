package northbound

import (
	"bytes"
	"mime"
	"net/http"
	"net/url"

	"github.com/oam-dev/kubevela/pkg/ai/training"
)

func trainingPrepare(enabled bool, runs *sftRunRegistry) http.HandlerFunc {
	// 本机实验一次只处理一个文件准备请求。
	slots := make(chan struct{}, 1)

	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		if !enabled {
			writeError(w, http.StatusServiceUnavailable,
				"本地 SFT 文件准备未启用，请使用 -enable-local-sft 启动")
			return
		}

		// 当前共享实验容器只开放给本地默认使用方账号。
		// 暂不作为多租户训练执行接口。
		session, ok := requestSession(r)
		if !ok || session.Remote ||
			session.Role != consoleRoleUser ||
			session.Username != "admin" ||
			session.Tenant != "tenant-a" ||
			session.Namespace != "ai-tenant-a" {
			writeError(w, http.StatusForbidden,
				"当前仅支持本地默认使用方账号准备 SFT 文件")
			return
		}

		// 拒绝浏览器跨站写入；Postman 可以不携带 Origin。
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.User != nil ||
				(u.Scheme != "http" && u.Scheme != "https") ||
				u.Host != r.Host {
				writeError(w, http.StatusForbidden, "不允许跨来源请求")
				return
			}
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			writeError(w, http.StatusForbidden, "不允许跨站请求")
			return
		}

		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType,
				"Content-Type 必须为 application/json")
			return
		}

		content, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		config, err := training.DecodeJSON(bytes.NewReader(content))
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		// 先检查模型、数据版本和适配范围。
		// 这里仅在内存生成内容，不创建目录或访问 Docker。
		_, err = training.BuildSmokeBundle(
			config,
			training.LLaMAFactoryPaths{
				DatasetDir: "/app/data/preflight",
				TrainFile:  "alpaca.json",
				OutputDir:  "/app/saves/preflight",
			},
		)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			writeError(w, http.StatusTooManyRequests,
				"已有文件准备请求正在执行，请稍后再试")
			return
		}

		result, err := prepareLocalSFT(r.Context(), config)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"error":    err.Error(),
				"runId":    result.RunID,
				"prepared": false,
			})
			return
		}

		// 仅在文件准备成功后登记，失败的准备操作不能启动训练。
		if err := runs.register(result); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"error":    "文件已准备，但运行登记失败: " + err.Error(),
				"runId":    result.RunID,
				"prepared": true,
			})
			return
		}

		writeJSON(w, http.StatusCreated, result)
	}
}
