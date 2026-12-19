package appui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"gostc-sub/internal/common"
	rpcService "gostc-sub/internal/service"
	visitor "gostc-sub/internal/service/visitor"
	"gostc-sub/pkg/fs"
	"gostc-sub/pkg/logger"
	"gostc-sub/pkg/utils"
	"gostc-sub/webui/backend/global"
	"gostc-sub/webui/backend/model"

	clientSvc "gostc-sub/webui/backend/service/client"
	p2pSvc "gostc-sub/webui/backend/service/p2p"
	tunnelSvc "gostc-sub/webui/backend/service/tunnel"

	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
)

// Kind 是服务的三种类型，对应「添加服务」页的三个选项。
type Kind string

const (
	KindClient Kind = "client" // 客户端：把本机端口暴露给持有同一个 key 的访问者
	KindTunnel Kind = "tunnel" // 私有隧道：连接管理端，转发规则由服务端下发
	KindP2P    Kind = "p2p"    // P2P 隧道：与访问者直连，无需服务端中转流量
)

// Label 是界面上显示的类型名。
func (k Kind) Label() string {
	switch k {
	case KindClient:
		return "客户端"
	case KindTunnel:
		return "私有隧道"
	case KindP2P:
		return "P2P 隧道"
	}
	return string(k)
}

// Hint 是「服务类型」卡片下随选中项变化的说明。
func (k Kind) Hint() string {
	switch k {
	case KindClient:
		return "把本机端口暴露给持有同一个 key 的访问者"
	case KindTunnel:
		return "连接管理端，转发规则由服务端下发"
	case KindP2P:
		return "与访问者 P2P 直连，无需服务端中转流量"
	}
	return ""
}

// NeedsListen 报告该类型是否需要「本地监听」卡片。
// 客户端由服务端下发转发规则，不需要本地监听端口。
func (k Kind) NeedsListen() bool {
	return k == KindTunnel || k == KindP2P
}

// Service 是界面上的一条服务，合并了三种后端模型的公共字段。
type Service struct {
	Kind      Kind
	Key       string
	Name      string
	Address   string
	Bind      string
	Port      string
	Tls       bool
	AutoStart bool
	Running   bool
}

// Title 是列表里显示的名称，没填备注时退回地址。
func (s Service) Title() string {
	if strings.TrimSpace(s.Name) != "" {
		return s.Name
	}
	return s.Address
}

// Form 是添加/编辑服务表单的字段。
// 编辑已有服务时同时给出旧标识（OldKind/OldKey），Update 据此定位原记录，
// 支持把密钥与类型改成新的。
type Form struct {
	Kind      Kind
	Name      string
	Address   string
	Key       string
	Bind      string
	Port      string
	Tls       bool
	AutoStart bool
	OldKind   Kind
	OldKey    string
}

// Validate 按界面上的提示校验表单。
func (f Form) Validate() error {
	if strings.TrimSpace(f.Key) == "" {
		return errors.New("密钥不能为空")
	}
	if strings.TrimSpace(f.Address) == "" {
		return errors.New("管理端地址不能为空")
	}
	if err := validateAddress(f.Address); err != nil {
		return err
	}
	if f.Kind.NeedsListen() {
		if strings.TrimSpace(f.Port) == "" {
			return errors.New("监听端口不能为空")
		}
		if !utils.ValidatePort(f.Port) {
			return errors.New("监听端口格式错误")
		}
	}
	return nil
}

// validateAddress 检查管理端地址能不能解析，提前把畸形输入挡在表单，
// 而不是等到建连接时让底层解析失败（更糟的是触发 panic）。
// 允许带 http:// 或 https:// 前缀，前缀由 common 层识别成实际协议。
func validateAddress(raw string) error {
	addr := strings.TrimSpace(raw)
	lower := strings.ToLower(addr)
	switch {
	case strings.HasPrefix(lower, "https://"):
		addr = strings.TrimSpace(addr[len("https://"):])
	case strings.HasPrefix(lower, "http://"):
		addr = strings.TrimSpace(addr[len("http://"):])
	}
	if addr == "" || strings.ContainsAny(addr, " \t\r\n") {
		return errors.New("管理端地址格式错误")
	}
	u, err := url.Parse("https://" + addr)
	if err != nil || u == nil || u.Host == "" {
		return errors.New("管理端地址格式错误")
	}
	return nil
}

// tlsFlag 把界面的开关转成后端的 0/1。
func tlsFlag(on bool) int {
	if on {
		return 1
	}
	return 0
}

// autoStartFlag 同理。
func autoStartFlag(on bool) int {
	if on {
		return 1
	}
	return 0
}

// Settings 是「设置」页的开关，持久化在数据目录的 settings.json。
type Settings struct {
	// KeepAlive 有服务运行时挂上 Android 前台服务与 WAKE_LOCK。
	KeepAlive bool `json:"keepAlive"`
	// LogLevel 是 error / info / debug。
	LogLevel string `json:"logLevel"`
}

// defaultSettings：后台保活开、日志级别 info。
// 新装或从未保存过设置的设备会用这组默认值；已保存的设置文件里显式写的值优先。
// App 启动后自启服务是常开行为，不在这里提供开关（旧的 autoStart 字段会被忽略）。
func defaultSettings() Settings {
	return Settings{KeepAlive: true, LogLevel: "info"}
}

// backend 持有后端初始化状态。初始化只能做一次。
//
// 这些字段由后台协程写、界面协程读（Ready、List、SaveSettings），
// 所以一律在 backend.mu 下面读写，不能裸访问。
var backend struct {
	once sync.Once
	mu   sync.RWMutex
	// basePath 是数据目录。界面一启动就记下来（SetDataDir），
	// 这样后端初始化完成之前也能保存设置。
	basePath string
	// ready 在三个文件存储都建好之后才为 true；初始化前与失败后都是 false。
	ready bool
	err   error
}

// SetDataDir 记下数据目录，界面启动时在初始化后端之前调用。
func SetDataDir(basePath string) {
	backend.mu.Lock()
	defer backend.mu.Unlock()
	backend.basePath = basePath
}

func backendBasePath() string {
	backend.mu.RLock()
	defer backend.mu.RUnlock()
	return backend.basePath
}

// InitBackend 初始化日志、文件存储与定时任务，并按配置恢复服务。
// basePath 是应用的数据目录，配置与日志都落在这里。
//
// 刻意不复用 webui/backend/bootstrap：它会拖进 gin 路由和 web 静态资源，
// 而安卓端不需要 HTTP 服务。
//
// restore 会逐个启动自启的服务，每个阻塞约两秒并发起网络连接，
// 所以调用方必须在后台协程里跑，绝不能挡住首帧渲染。
func InitBackend(basePath string) error {
	backend.once.Do(func() {
		if basePath == "" {
			basePath = "."
		}
		if err := os.MkdirAll(basePath, 0o755); err != nil {
			backend.mu.Lock()
			backend.err = err
			backend.mu.Unlock()
			return
		}
		SetDataDir(basePath)

		global.Logger = logger.NewLogger(logger.Option{
			To:         []string{"console"},
			Level:      "info",
			MaxSize:    100,
			MaxAge:     30,
			MaxBackups: 10,
			Compress:   true,
		})

		var err error
		if global.ClientFS, err = fs.NewFileStorage(filepath.Join(basePath, "client.json")); err != nil {
			backend.mu.Lock()
			backend.err = err
			backend.mu.Unlock()
			return
		}
		global.ClientFS.SetAutoPersistInterval(0)
		if global.TunnelFS, err = fs.NewFileStorage(filepath.Join(basePath, "tunnel.json")); err != nil {
			backend.mu.Lock()
			backend.err = err
			backend.mu.Unlock()
			return
		}
		global.TunnelFS.SetAutoPersistInterval(0)
		if global.P2PFS, err = fs.NewFileStorage(filepath.Join(basePath, "p2p.json")); err != nil {
			backend.mu.Lock()
			backend.err = err
			backend.mu.Unlock()
			return
		}
		global.P2PFS.SetAutoPersistInterval(0)

		global.Cron = cron.New()
		global.Cron.Start()

		// 存储都就位了，界面才可以开始读列表。
		backend.mu.Lock()
		backend.ready = true
		backend.mu.Unlock()

		// 恢复已保存的服务，按各服务的自动运行标记自启。
		restore()
	})
	backend.mu.RLock()
	defer backend.mu.RUnlock()
	return backend.err
}

// restore 从文件存储重建服务对象，并按需自启。
//
// 每个 Start 会阻塞约两秒，所以自启的服务并发启动：串行的话，
// 5 个服务就要卡住界面 10 秒。
func restore() {
	var wg sync.WaitGroup
	start := func(svc rpcService.Service) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					Log(fmt.Sprintf("启动服务崩溃：%v", r))
				}
			}()
			if err := svc.Start(); err != nil {
				Log("启动服务失败：" + err.Error())
			}
		}()
	}
	for _, key := range global.ClientFS.ListKeys() {
		var m model.Client
		if !decode(global.ClientFS, key, &m) {
			continue
		}
		svc := rpcService.NewClient(common.NewGenerateUrl(m.Tls == 1, m.Address), m.Key)
		global.ClientMap.Store(m.Key, svc)
		if m.AutoStart == 1 {
			start(svc)
		}
	}
	for _, key := range global.TunnelFS.ListKeys() {
		var m model.Tunnel
		if !decode(global.TunnelFS, key, &m) {
			continue
		}
		port, _ := strconv.Atoi(m.Port)
		svc := visitor.NewTunnel(common.NewGenerateUrl(m.Tls == 1, m.Address), m.Key, m.Bind, port)
		global.TunnelMap.Store(m.Key, svc)
		if m.AutoStart == 1 {
			start(svc)
		}
	}
	for _, key := range global.P2PFS.ListKeys() {
		var m model.P2P
		if !decode(global.P2PFS, key, &m) {
			continue
		}
		port, _ := strconv.Atoi(m.Port)
		svc := visitor.NewP2P(common.NewGenerateUrl(m.Tls == 1, m.Address), m.Key, m.Bind, port)
		global.P2PMap.Store(m.Key, svc)
		if m.AutoStart == 1 {
			start(svc)
		}
	}
	// 不等它们连完：连接状态由界面定时刷新，这里只负责发起。
	wg.Wait()
}

// decode 把文件存储里的一条记录解进 v。
func decode(store *fs.FileStorage, key string, v any) bool {
	value, ok := store.Get(key)
	if !ok {
		return false
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return false
	}
	return json.Unmarshal(raw, v) == nil
}

// List 读取全部服务，按添加顺序返回。
// 后端还没初始化好（或初始化失败）时返回空列表，绝不能解引用空的存储。
func List() []Service {
	if !Ready() {
		return nil
	}
	var result []Service
	for _, item := range clientSvc.Service.List() {
		result = append(result, Service{
			Kind:      KindClient,
			Key:       item.Key,
			Name:      item.Name,
			Address:   item.Address,
			Tls:       item.Tls == 1,
			AutoStart: item.AutoStart == 1,
			Running:   item.Status == 1,
		})
	}
	for _, item := range tunnelSvc.Service.List() {
		result = append(result, Service{
			Kind:      KindTunnel,
			Key:       item.Key,
			Name:      item.Name,
			Address:   item.Address,
			Bind:      item.Bind,
			Port:      item.Port,
			Tls:       item.Tls == 1,
			AutoStart: item.AutoStart == 1,
			Running:   item.Status == 1,
		})
	}
	for _, item := range p2pSvc.Service.List() {
		result = append(result, Service{
			Kind:      KindP2P,
			Key:       item.Key,
			Name:      item.Name,
			Address:   item.Address,
			Bind:      item.Bind,
			Port:      item.Port,
			Tls:       item.Tls == 1,
			AutoStart: item.AutoStart == 1,
			Running:   item.Status == 1,
		})
	}
	return result
}

// keyTaken 报告三种类型里是否已经有这个 key。
// 不同类型共用同一个 key 时，服务器端会互相顶掉（同一把钥匙只能挂一条连接），
// 所以界面上直接拒绝，而不是等到连不上才让用户猜。
func keyTaken(key string) bool {
	if !Ready() {
		return false
	}
	for _, store := range []*fs.FileStorage{global.ClientFS, global.TunnelFS, global.P2PFS} {
		if store == nil {
			continue
		}
		if _, ok := store.Get(key); ok {
			return true
		}
	}
	return false
}

// requireReady 保证后端存储已经建好；初始化期间或失败后调用存储会空指针。
func requireReady() error {
	if !Ready() {
		return errors.New("后端尚未就绪，请稍后再试")
	}
	return nil
}

// Create 新增一条服务。
func (f Form) Create() error {
	if err := f.Validate(); err != nil {
		return err
	}
	if err := requireReady(); err != nil {
		return err
	}
	if keyTaken(f.Key) {
		return fmt.Errorf("密钥 %s 已被其它服务使用，不同类型的服务不能共用同一个密钥", f.Key)
	}
	switch f.Kind {
	case KindClient:
		return clientSvc.Service.Create(clientSvc.CreateReq{
			Name:      f.Name,
			Address:   f.Address,
			Tls:       tlsFlag(f.Tls),
			Key:       f.Key,
			AutoStart: autoStartFlag(f.AutoStart),
		})
	case KindTunnel:
		return tunnelSvc.Service.Create(tunnelSvc.CreateReq{
			Name:      f.Name,
			Key:       f.Key,
			Bind:      f.Bind,
			Port:      f.Port,
			Address:   f.Address,
			Tls:       tlsFlag(f.Tls),
			AutoStart: autoStartFlag(f.AutoStart),
		})
	case KindP2P:
		return p2pSvc.Service.Create(p2pSvc.CreateReq{
			Name:      f.Name,
			Key:       f.Key,
			Bind:      f.Bind,
			Port:      f.Port,
			Address:   f.Address,
			Tls:       tlsFlag(f.Tls),
			AutoStart: autoStartFlag(f.AutoStart),
		})
	}
	return errors.New("未知的服务类型")
}

// Update 修改一条已存在的服务，可以改全部字段（含密钥与服务类型）。
// 运行中的服务要先停止。旧标识（OldKind/OldKey）为空时退化为按当前 Kind/Key 原地保存。
func (f Form) Update() error {
	if err := f.Validate(); err != nil {
		return err
	}
	if err := requireReady(); err != nil {
		return err
	}
	oldKind, oldKey := f.OldKind, f.OldKey
	if oldKind == "" || oldKey == "" {
		oldKind, oldKey = f.Kind, f.Key
	}
	if !oldKind.valid() {
		return errors.New("未知的服务类型")
	}
	// 原记录必须存在：防止编辑页停留期间记录被删掉后保存出一条「幽灵」记录。
	if !serviceExists(oldKind, oldKey) {
		return errors.New("服务不存在，可能已被删除")
	}
	// 新密钥被别的服务占用：不同类型不能共用密钥，同类型会覆盖。
	if f.Key != oldKey && keyTaken(f.Key) {
		return fmt.Errorf("密钥 %s 已被其它服务使用，不同类型的服务不能共用同一个密钥", f.Key)
	}
	// 运行中的服务不能改：先停掉再改。
	if running(oldKind, oldKey) {
		return errors.New("服务正在运行中，请停止运行后修改")
	}
	if oldKind != f.Kind {
		// 改类型：从旧类型迁到新类型。新类型先创建成功，再删旧记录；
		// 创建失败（例如端口被占用）时旧记录原样保留，不会丢服务。
		if err := f.Create(); err != nil {
			return err
		}
		return Delete(oldKind, oldKey)
	}
	switch f.Kind {
	case KindClient:
		return clientSvc.Service.Update(clientSvc.UpdateReq{
			Name:      f.Name,
			Address:   f.Address,
			Tls:       tlsFlag(f.Tls),
			Key:       f.Key,
			OldKey:    oldKey,
			AutoStart: autoStartFlag(f.AutoStart),
		})
	case KindTunnel:
		return tunnelSvc.Service.Update(tunnelSvc.UpdateReq{
			Name:      f.Name,
			Key:       f.Key,
			OldKey:    oldKey,
			Bind:      f.Bind,
			Port:      f.Port,
			Address:   f.Address,
			Tls:       tlsFlag(f.Tls),
			AutoStart: autoStartFlag(f.AutoStart),
		})
	case KindP2P:
		return p2pSvc.Service.Update(p2pSvc.UpdateReq{
			Name:      f.Name,
			Key:       f.Key,
			OldKey:    oldKey,
			Bind:      f.Bind,
			Port:      f.Port,
			Address:   f.Address,
			Tls:       tlsFlag(f.Tls),
			AutoStart: autoStartFlag(f.AutoStart),
		})
	}
	return errors.New("未知的服务类型")
}

// valid 报告类型是否属于三种已知服务。
func (k Kind) valid() bool {
	return k == KindClient || k == KindTunnel || k == KindP2P
}

// serviceExists 报告指定类型的存储里是否存在这条记录。
func serviceExists(kind Kind, key string) bool {
	var store *fs.FileStorage
	switch kind {
	case KindClient:
		store = global.ClientFS
	case KindTunnel:
		store = global.TunnelFS
	case KindP2P:
		store = global.P2PFS
	}
	if store == nil {
		return false
	}
	_, ok := store.Get(key)
	return ok
}

// running 报告这条服务当前是否在运行（按运行状态表判断）。
func running(kind Kind, key string) bool {
	switch kind {
	case KindClient:
		return rpcService.State.Get(rpcService.ClientStateKey(key))
	case KindTunnel:
		return rpcService.State.Get(rpcService.TunnelStateKey(key))
	case KindP2P:
		return rpcService.State.Get(rpcService.P2PStateKey(key))
	}
	return false
}

// Delete 删除一条服务并停止它。
func Delete(kind Kind, key string) error {
	if err := requireReady(); err != nil {
		return err
	}
	switch kind {
	case KindClient:
		return clientSvc.Service.Delete(clientSvc.DeleteReq{Key: key})
	case KindTunnel:
		return tunnelSvc.Service.Delete(tunnelSvc.DeleteReq{Key: key})
	case KindP2P:
		return p2pSvc.Service.Delete(p2pSvc.DeleteReq{Key: key})
	}
	return errors.New("未知的服务类型")
}

// SetRunning 启动或停止一条服务。
// 后端的 Start 会阻塞约两秒并发起网络连接，调用方必须在后台协程里跑。
func SetRunning(kind Kind, key string, run bool) error {
	if err := requireReady(); err != nil {
		return err
	}
	status := 2
	if run {
		status = 1
	}
	switch kind {
	case KindClient:
		return clientSvc.Service.Status(clientSvc.StatusReq{Key: key, Status: status})
	case KindTunnel:
		return tunnelSvc.Service.Status(tunnelSvc.StatusReq{Key: key, Status: status})
	case KindP2P:
		return p2pSvc.Service.Status(p2pSvc.StatusReq{Key: key, Status: status})
	}
	return errors.New("未知的服务类型")
}

// StopAll 停止本应用启动的全部服务，配置保留。对应「设置 → 停止全部服务」。
func StopAll() {
	global.ClientMap.Range(func(_, value any) bool {
		value.(rpcService.Service).Stop()
		return true
	})
	global.TunnelMap.Range(func(_, value any) bool {
		value.(rpcService.Service).Stop()
		return true
	})
	global.P2PMap.Range(func(_, value any) bool {
		value.(rpcService.Service).Stop()
		return true
	})
}

// RunningCount 统计运行中的服务数。
func RunningCount(list []Service) int {
	n := 0
	for _, s := range list {
		if s.Running {
			n++
		}
	}
	return n
}

// LogItem 是日志页的一行。
type LogItem struct {
	Time    string
	Type    string
	Message string
}

// Logs 读取内存里的环形日志，最新的在最后。
func Logs() []LogItem {
	entries := common.Logger.GetLogs()
	result := make([]LogItem, 0, len(entries))
	for _, e := range entries {
		result = append(result, LogItem{
			Time:    e.Timestamp.Format("15:04:05"),
			Type:    e.Type,
			Message: strings.TrimRight(e.Message, "\n"),
		})
	}
	return result
}

// ClearLogs 清空日志。
func ClearLogs() {
	common.Logger.ClearLogs()
}

// SetLogLevel 调整日志级别并记一条日志，对应「设置 → 日志级别」。
func SetLogLevel(level string) {
	common.SetLogLevel(level)
	common.Logger.AddLog("gostc", "日志级别已调整为 "+level)
}

// SetLogLevelQuiet 只调整级别，不记日志：启动时按保存的设置恢复用。
func SetLogLevelQuiet(level string) {
	common.SetLogLevel(level)
}

// Version 是「设置 → SDK → 版本」显示的版本号。
func Version() string {
	return common.VERSION
}

// Ready 报告后端是否就绪，对应「设置 → SDK → 状态」。
// 初始化完成之前为 false，失败之后也为 false。
func Ready() bool {
	backend.mu.RLock()
	defer backend.mu.RUnlock()
	return backend.ready
}

// LoadSettingsFrom 从指定数据目录读取设置文件，缺失或损坏时返回默认值。
// 后端初始化之前就要读它：设置页在后端就绪前也要能显示当前设置。
func LoadSettingsFrom(basePath string) Settings {
	s := defaultSettings()
	raw, err := os.ReadFile(filepath.Join(basePath, "settings.json"))
	if err != nil {
		return s
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return defaultSettings()
	}
	switch s.LogLevel {
	case "error", "info", "debug":
	default:
		s.LogLevel = "info"
	}
	return s
}

// SaveSettings 写回设置文件。
func SaveSettings(s Settings) error {
	basePath := backendBasePath()
	if basePath == "" {
		return errors.New("数据目录未初始化")
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	// 先写临时文件再改名：中途被杀也不会留下半截 JSON，下次启动读不出来。
	target := filepath.Join(basePath, "settings.json")
	tmp, err := os.CreateTemp(basePath, "settings.json.tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpName)
	}()
	if _, err := tmp.Write(raw); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, target)
}

// commonLog 往环形日志里记一行，用于启动阶段的异常。
func Log(msg string) {
	common.Logger.AddLog("gostc", msg)
}

// release 收尾：停止全部服务并落盘。
func Release() {
	StopAll()
	if global.ClientFS != nil {
		global.ClientFS.Close()
	}
	if global.TunnelFS != nil {
		global.TunnelFS.Close()
	}
	if global.P2PFS != nil {
		global.P2PFS.Close()
	}
	if global.Cron != nil {
		global.Cron.Stop()
	}
	if global.Logger != nil {
		_ = global.Logger.Sync()
	}
}

// 保持 zap 被引用：global.Logger 的类型来自这里。
var _ = zap.NewNop
