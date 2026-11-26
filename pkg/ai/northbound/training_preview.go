package northbound

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/oam-dev/kubevela/pkg/ai/training"
)

type trainingPreviewResponse struct {
	PreviewOnly     bool            `json:"previewOnly"`
	PathsResolved   bool            `json:"pathsResolved"`
	TrainYAML       string          `json:"trainYaml"`
	DatasetInfoJSON json.RawMessage `json:"datasetInfo"`
	Note            string          `json:"note"`
}

func trainingPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// 读取请求内容，复用现有的请求体大小限制。
	content, err := readBody(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// 将 JSON 转为训练配置，并校验参数。
	config, err := training.DecodeJSON(bytes.NewReader(content))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// 首版只预览参数转换，下面是占位路径。
	// 尚未解析、授权或准备 dataset.uri 和 output.uri 对应的资源。
	bundle, err := training.GenerateLLaMAFactory(
		config,
		training.LLaMAFactoryPaths{
			DatasetDir: "/workspace/data",
			TrainFile:  "alpaca.json",
			OutputDir:  "/workspace/output",
		},
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, trainingPreviewResponse{
		PreviewOnly:     true,
		PathsResolved:   false,
		TrainYAML:       string(bundle.TrainYAML),
		DatasetInfoJSON: json.RawMessage(bundle.DatasetInfoJSON),
		Note:           "仅预览参数转换；数据和输出路径是占位值，执行前需要解析并准备资源。",
	})
}