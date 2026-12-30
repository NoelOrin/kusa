package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var scutilLine = regexp.MustCompile("(?m)^\\s*([A-Za-z]+)\\s*:\\s*(.+?)\\s*$")

// proxyInfoEmpty 判断代理配置是否为空。
func proxyInfoEmpty(p ProxyInfo) bool {
	return p.HTTP == "" && p.HTTPS == "" && p.SOCKS == "" && len(p.Bypass) == 0
}

// parseEnvProxy 读取环境变量中的代理配置。
func parseEnvProxy() ProxyInfo {
	get := func(keys ...string) string {
		for _, key := range keys {
			if v := os.Getenv(key); v != "" {
				return v
			}
		}
		return ""
	}
	noProxy := get("NO_PROXY", "no_proxy")
	var bypass []string
	for _, entry := range strings.Split(noProxy, ",") {
		entry = strings.TrimSpace(entry)
		if entry != "" {
			bypass = append(bypass, entry)
		}
	}
	return ProxyInfo{
		HTTP:   get("HTTP_PROXY", "http_proxy"),
		HTTPS:  get("HTTPS_PROXY", "https_proxy"),
		SOCKS:  get("ALL_PROXY", "all_proxy"),
		Bypass: bypass,
	}
}

// parseWindowsProxy 解析 WinINET 注册表代理配置（ProxyEnable/ProxyServer/ProxyOverride）。
func parseWindowsProxy(enable, server, override string) ProxyInfo {
	if enable != "1" {
		return ProxyInfo{}
	}
	var info ProxyInfo
	if strings.Contains(server, "=") {
		for _, segment := range strings.Split(server, ";") {
			protocol, addr, ok := strings.Cut(strings.TrimSpace(segment), "=")
			if !ok || protocol == "" || addr == "" {
				continue
			}
			switch strings.ToLower(protocol) {
			case "http":
				info.HTTP = addr
			case "https":
				info.HTTPS = addr
			case "socks":
				info.SOCKS = addr
			}
		}
	} else if server = strings.TrimSpace(server); server != "" {
		info.HTTP = server
	}
	for _, entry := range strings.Split(override, ";") {
		entry = strings.TrimSpace(entry)
		if entry != "" {
			info.Bypass = append(info.Bypass, entry)
		}
	}
	return info
}

// parseScutilProxy 解析 macOS scutil --proxy 输出。
func parseScutilProxy(text string) ProxyInfo {
	values := make(map[string]string)
	for _, match := range scutilLine.FindAllStringSubmatch(text, -1) {
		values[match[1]] = strings.Trim(match[2], "\"")
	}
	readInt := func(key string) int {
		v, _ := strconv.Atoi(values[key])
		return v
	}
	add := func(enableKey, hostKey, portKey string) string {
		if readInt(enableKey) != 1 {
			return ""
		}
		host := values[hostKey]
		if host == "" {
			return ""
		}
		if port := readInt(portKey); port > 0 && port <= 65535 {
			return host + ":" + strconv.Itoa(port)
		}
		return host
	}
	return ProxyInfo{
		HTTP:  add("HTTPEnable", "HTTPProxy", "HTTPPort"),
		HTTPS: add("HTTPSEnable", "HTTPSProxy", "HTTPSPort"),
		SOCKS: add("SOCKSEnable", "SOCKSProxy", "SOCKSPort"),
	}
}

// windowsProxy 读取 WinINET 代理配置。
func windowsProxy() (ProxyInfo, error) {
	if err := guardOS("windows"); err != nil {
		return ProxyInfo{}, err
	}
	if env := parseEnvProxy(); !proxyInfoEmpty(env) {
		return env, nil
	}
	const root, sub = "HKCU", "Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings"
	enable, err := winRegQueryString(root, sub, "ProxyEnable")
	if errors.Is(err, errRegistryNotFound) {
		return ProxyInfo{}, nil
	}
	if err != nil {
		return ProxyInfo{}, err
	}
	server, err := winRegQueryString(root, sub, "ProxyServer")
	if err != nil && !errors.Is(err, errRegistryNotFound) {
		return ProxyInfo{}, err
	}
	override, err := winRegQueryString(root, sub, "ProxyOverride")
	if err != nil && !errors.Is(err, errRegistryNotFound) {
		return ProxyInfo{}, err
	}
	return parseWindowsProxy(enable, server, override), nil
}

// darwinProxy 读取 scutil --proxy 的代理配置。
func darwinProxy(ctx context.Context) (ProxyInfo, error) {
	if err := guardOS("darwin"); err != nil {
		return ProxyInfo{}, err
	}
	if env := parseEnvProxy(); !proxyInfoEmpty(env) {
		return env, nil
	}
	out, err := runCommandOutput(ctx, 3*time.Second, "scutil", "--proxy")
	if err != nil {
		return ProxyInfo{}, err
	}
	return parseScutilProxy(out), nil
}

// windowsHardware 通过 CIM 采集 Windows 硬件信息。
func windowsHardware(ctx context.Context) (HardwareInfo, error) {
	if err := guardOS("windows"); err != nil {
		return HardwareInfo{}, err
	}
	script := strings.Join([]string{
		"$cpu = Get-CimInstance Win32_Processor",
		"$mem = Get-CimInstance Win32_ComputerSystem | Select-Object -First 1",
		"$gpu = Get-CimInstance Win32_VideoController",
		"[Console]::Out.WriteLine(\"CPU=\" + ($cpu | Select-Object -First 1).Name)",
		"[Console]::Out.WriteLine(\"CORES=\" + ($cpu | Measure-Object -Property NumberOfCores -Sum).Sum)",
		"[Console]::Out.WriteLine(\"MEM=\" + $mem.TotalPhysicalMemory)",
		"foreach ($v in $gpu) { [Console]::Out.WriteLine(\"GPU=\" + $v.Name) }",
	}, "\n")
	out, err := runCommandOutput(ctx, 8*time.Second, "powershell", "-NoProfile", "-Command", script)
	if err != nil {
		return HardwareInfo{}, err
	}
	var info HardwareInfo
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch key {
		case "CPU":
			info.CPU = value
		case "CORES":
			info.Cores, _ = strconv.Atoi(value)
		case "MEM":
			info.MemoryBytes, _ = strconv.ParseUint(value, 10, 64)
		case "GPU":
			if value != "" {
				info.GPU = append(info.GPU, value)
			}
		}
	}
	return info, nil
}

// darwinHardware 通过 sysctl 与 system_profiler 采集 macOS 硬件信息。
func darwinHardware(ctx context.Context) (HardwareInfo, error) {
	if err := guardOS("darwin"); err != nil {
		return HardwareInfo{}, err
	}
	read := func(args ...string) (string, error) {
		out, err := runCommandOutput(ctx, 5*time.Second, args[0], args[1:]...)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(out), nil
	}
	cpu, err := read("sysctl", "-n", "machdep.cpu.brand_string")
	if err != nil {
		return HardwareInfo{}, err
	}
	coresText, err := read("sysctl", "-n", "hw.physicalcpu")
	if err != nil {
		return HardwareInfo{}, err
	}
	cores, err := strconv.Atoi(coresText)
	if err != nil {
		return HardwareInfo{}, fmt.Errorf("platform: 解析 CPU 核心数 %q: %w", coresText, err)
	}
	memText, err := read("sysctl", "-n", "hw.memsize")
	if err != nil {
		return HardwareInfo{}, err
	}
	mem, err := strconv.ParseUint(memText, 10, 64)
	if err != nil {
		return HardwareInfo{}, fmt.Errorf("platform: 解析内存大小 %q: %w", memText, err)
	}
	displays, err := read("system_profiler", "SPDisplaysDataType")
	if err != nil {
		return HardwareInfo{}, err
	}
	var gpus []string
	for _, line := range strings.Split(displays, "\n") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "Chipset Model: "); ok && name != "" {
			gpus = append(gpus, strings.TrimSpace(name))
		}
	}
	return HardwareInfo{CPU: cpu, Cores: cores, MemoryBytes: mem, GPU: gpus}, nil
}
