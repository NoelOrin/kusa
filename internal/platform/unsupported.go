package platform

// unsupportedOS 用于尚未适配的平台：Name 如实上报，其余能力返回 ErrUnsupported。
type unsupportedOS struct {
	unsupportedCapabilities
	name string
}

func (u unsupportedOS) Name() string { return u.name }
