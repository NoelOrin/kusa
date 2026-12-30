package install

// Stage 是安装管线的阶段标识，用于检查点与 install.progress 事件。
type Stage string

// 安装管线的固定阶段，按顺序推进。
const (
	StageValidate  Stage = "validate"
	StageManifest  Stage = "manifest"
	StagePlan      Stage = "plan"
	StageDownload  Stage = "download"
	StageInstaller Stage = "installer"
	StageFinalize  Stage = "finalize"
)

func validStage(s Stage) bool {
	switch s {
	case StageValidate, StageManifest, StagePlan, StageDownload, StageInstaller, StageFinalize:
		return true
	default:
		return false
	}
}
