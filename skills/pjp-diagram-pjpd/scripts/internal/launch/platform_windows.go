//go:build windows

package launch

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	processCreateProcess = 0x0080
	processQueryLimited  = 0x1000
	synchronize          = 0x00100000

	detachedProcess        = 0x00000008
	createBreakawayFromJob = 0x01000000

	jobExtendedLimitInformation = 9
	jobLimitBreakawayOK         = 0x0800
	jobLimitKillOnClose         = 0x2000

	errorSharingViolation = syscall.Errno(32)
)

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procIsProcessInJob        = kernel32.NewProc("IsProcessInJob")
	procCreateJobObject       = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJob     = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJob    = kernel32.NewProc("AssignProcessToJobObject")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")

	ntdll            = syscall.NewLazyDLL("ntdll.dll")
	procQueryProcess = ntdll.NewProc("NtQueryInformationProcess")

	user32                    = syscall.NewLazyDLL("user32.dll")
	procGetShellWindow        = user32.NewProc("GetShellWindow")
	procGetWindowThreadProcID = user32.NewProc("GetWindowThreadProcessId")

	version                = syscall.NewLazyDLL("version.dll")
	procGetFileVersionSize = version.NewProc("GetFileVersionInfoSizeW")
	procGetFileVersionInfo = version.NewProc("GetFileVersionInfoW")
	procVerQueryValue      = version.NewProc("VerQueryValueW")
)

func setPlatform(d *Deps) {
	d.AppVersion = appVersion
	d.Lock = lockFile
	d.Ancestors = ancestors
	d.Alive = alive
	d.Console = consoleOf
	d.Watch = watch
	d.StartWindow = startWindow
	d.Contain = contain
}

// appVersion は、実行ファイルのバージョン情報の FILEVERSION を読む。
func appVersion(path string) (string, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	var ignored uint32
	size, _, err := procGetFileVersionSize.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&ignored)))
	if size == 0 {
		return "", fmt.Errorf("バージョン情報がない: %w", err)
	}
	info := make([]byte, size)
	if ok, _, err := procGetFileVersionInfo.Call(uintptr(unsafe.Pointer(name)), 0, size, uintptr(unsafe.Pointer(&info[0]))); ok == 0 {
		return "", err
	}
	root, err := syscall.UTF16PtrFromString(`\`)
	if err != nil {
		return "", err
	}
	// VS_FIXEDFILEINFO の頭
	var fixed *struct{ signature, structVersion, fileMS, fileLS uint32 }
	var length uint32
	ok, _, err := procVerQueryValue.Call(uintptr(unsafe.Pointer(&info[0])), uintptr(unsafe.Pointer(root)),
		uintptr(unsafe.Pointer(&fixed)), uintptr(unsafe.Pointer(&length)))
	if ok == 0 || length < uint32(unsafe.Sizeof(*fixed)) {
		return "", fmt.Errorf("バージョン情報を読めない: %w", err)
	}
	v := fmt.Sprintf("%d.%d.%d", fixed.fileMS>>16, fixed.fileMS&0xffff, fixed.fileLS>>16)
	if build := fixed.fileLS & 0xffff; build != 0 {
		v += fmt.Sprintf(".%d", build)
	}
	runtime.KeepAlive(info)
	return v, nil
}

// lockFile は、path を誰とも共有せずに開く。開いている間、ほかの launcher は開けない。プロセスが落ちても、開いたままにならない。
func lockFile(path string) (func(), error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if err == nil {
			return func() { _ = syscall.CloseHandle(h) }, nil
		}
		if !errors.Is(err, errorSharingViolation) || time.Now().After(end) {
			return nil, err
		}
	}
}

func startOf(h syscall.Handle) (uint64, error) {
	var created, exited, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return 0, err
	}
	return uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime), nil
}

type entry struct {
	parent uint32
	name   string
}

// ancestors は、自分から上へ親子を並べる。
//
// Git Bash で timeout・env・script を挟むと、途中のプロセスが先に終わり、親子が切れる。打ったコマンドの、まだ動いているシェルは同じ
// コンソールに残っているので、同じコンソールの仲間から上へ並べたものがもっと長ければ、自分をそれにつなぐ。
func ancestors() ([]Proc, error) {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = syscall.CloseHandle(snapshot) }()
	all := map[uint32]entry{}
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snapshot, &e); err == nil; err = syscall.Process32Next(snapshot, &e) {
		all[e.ProcessID] = entry{e.ParentProcessID, syscall.UTF16ToString(e.ExeFile[:])}
	}

	chain := chainFrom(uint32(os.Getpid()), all)
	if len(chain) == 0 {
		return nil, errors.New("自分のプロセスが一覧にない")
	}
	mates := make([]uint32, 256)
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&mates[0])), uintptr(len(mates)))
	if int(n) > len(mates) {
		n = 0 // 入りきらなければ、何も書かれない
	}
	longest := chain
	for _, pid := range mates[:n] {
		if c := chainFrom(pid, all); len(c) > len(longest) {
			longest = append([]Proc{chain[0]}, c...)
		}
	}
	return longest, nil
}

func chainFrom(pid uint32, all map[uint32]entry) (chain []Proc) {
	for {
		p, ok := all[pid]
		if !ok {
			return chain
		}
		next := Proc{PID: pid, Name: p.name}
		h, err := syscall.OpenProcess(processQueryLimited, false, pid)
		if err == nil {
			next.Start, err = startOf(h)
			_ = syscall.CloseHandle(h)
		}
		if n := len(chain); err == nil && n > 0 && next.Start > chain[n-1].Start {
			// 子より後に起動した「親」: 本当の親は終わっていて、pid が使い回された
			return chain
		}
		chain = append(chain, next)
		if err != nil {
			return chain // 権限の要るプロセス。ここから上は、使い回しかを確かめられない
		}
		pid = p.parent
	}
}

// consoleOf は、p のコンソールを、その持ち主 (conhost・OpenConsole) の pid で表す。
func consoleOf(p Proc) (uint32, error) {
	h, err := openRunning(p)
	if err != nil {
		return 0, err
	}
	defer func() { _ = syscall.CloseHandle(h) }()
	const processConsoleHostProcess = 49
	var host uintptr
	if status, _, _ := procQueryProcess.Call(uintptr(h), processConsoleHostProcess, uintptr(unsafe.Pointer(&host)), unsafe.Sizeof(host), 0); status != 0 {
		return 0, fmt.Errorf("NtQueryInformationProcess が %#x を返した", status)
	}
	return uint32(host &^ 3), nil // 下の 2 ビットは pid でなく印
}

// openRunning は、p がまだ動いていれば、終わるのを待てるハンドルを返す。終わっていれば errAgentGone。
func openRunning(p Proc) (syscall.Handle, error) {
	h, err := syscall.OpenProcess(processQueryLimited|synchronize, false, p.PID)
	if errors.Is(err, syscall.Errno(87)) { // ERROR_INVALID_PARAMETER: その pid のプロセスがない
		return 0, errAgentGone
	}
	if err != nil {
		return 0, err
	}
	start, err := startOf(h)
	if err == nil && start != p.Start {
		err = errAgentGone
	}
	if err == nil {
		// 終わったプロセスも、誰かがハンドルを持っている間は開ける
		var event uint32
		if event, err = syscall.WaitForSingleObject(h, 0); err == nil && event != syscall.WAIT_TIMEOUT {
			err = errAgentGone
		}
	}
	if err != nil {
		_ = syscall.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

func alive(p Proc) bool {
	h, err := openRunning(p)
	if err != nil {
		return false
	}
	_ = syscall.CloseHandle(h)
	return true
}

// watch のハンドルは閉じない: 開いている間は pid が使い回されない。橋は 1 回の送信で終わる。
func watch(procs []Proc) (<-chan struct{}, error) {
	gone := make(chan struct{})
	var once sync.Once
	for _, p := range procs {
		h, err := openRunning(p)
		if err != nil {
			return nil, err
		}
		go func() {
			_, _ = syscall.WaitForSingleObject(h, syscall.INFINITE)
			once.Do(func() { close(gone) })
		}()
	}
	return gone, nil
}

func inJob() bool {
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	var in int32
	ok, _, _ := procIsProcessInJob.Call(uintptr(self), 0, uintptr(unsafe.Pointer(&in)))
	return ok != 0 && in != 0
}

// openShell は、デスクトップの explorer を、窓の親にできるハンドルで開く。
func openShell() (syscall.Handle, error) {
	window, _, err := procGetShellWindow.Call()
	if window == 0 {
		return 0, err
	}
	var pid uint32
	if thread, _, err := procGetWindowThreadProcID.Call(window, uintptr(unsafe.Pointer(&pid))); thread == 0 {
		return 0, err
	}
	return syscall.OpenProcess(processCreateProcess, false, pid)
}

// startWindow は、窓を、どの端末・どのコマンドの物でもないプロセスとして起こす。
func startWindow(w Window) (Proc, error) {
	sys := &syscall.SysProcAttr{
		CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP,
		// 打った側のパイプを窓が握ると、agent のコマンドが、窓を閉じるまで返らない
		NoInheritHandles: true,
	}
	if inJob() {
		// コマンドが終わるたびに、それが起こしたプロセスを job ごと終わらせる agent がある (Windows の Antigravity)。親を explorer にすると、
		// この job に入らない
		if shell, err := openShell(); err == nil {
			defer func() { _ = syscall.CloseHandle(shell) }()
			sys.ParentProcess = shell
		} else {
			sys.CreationFlags |= createBreakawayFromJob
		}
	}
	pid, handle, err := syscall.StartProcess(w.App, append([]string{w.App}, w.Args...), &syscall.ProcAttr{
		Dir:   w.Dir, // 窓は、動いている間その作業ディレクトリを消させない。図の worktree や skill の clone に置かない
		Env:   w.Env,
		Files: []uintptr{0, 0, 0},
		Sys:   sys,
	})
	if err != nil {
		return Proc{}, err
	}
	h := syscall.Handle(handle)
	defer func() { _ = syscall.CloseHandle(h) }()
	start, err := startOf(h)
	if err != nil {
		return Proc{}, err
	}
	// 起きてすぐ落ちたのを「開いた」と言わない
	if event, err := syscall.WaitForSingleObject(h, 500); err == nil && event == syscall.WAIT_OBJECT_0 {
		var code uint32
		_ = syscall.GetExitCodeProcess(h, &code)
		return Proc{}, fmt.Errorf("すぐに終わった (終了コード %d): %s", code, w.App)
	}
	return Proc{PID: uint32(pid), Start: start}, nil
}

// contain は、このプロセスが終わるときに、起こしたものも終わらせる。orca.exe は中で別のプロセスを起こすので、それだけを止めても、先の
// プロセスが文を打ってしまう。
func contain() error {
	job, _, err := procCreateJobObject.Call(0, 0)
	if job == 0 {
		return err
	}
	var limits struct {
		perProcessTime, perJobTime       int64
		flags                            uint32
		minWorkingSet, maxWorkingSet     uintptr
		activeProcesses                  uint32
		affinity                         uintptr
		priority, scheduling             uint32
		io                               [6]uint64
		processMemory, jobMemory         uintptr
		peakProcessMemory, peakJobMemory uintptr
	}
	limits.flags = jobLimitKillOnClose | jobLimitBreakawayOK
	if ok, _, err := procSetInformationJob.Call(job, jobExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits)); ok == 0 {
		return err
	}
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		return err
	}
	if ok, _, err := procAssignProcessToJob.Call(job, uintptr(self)); ok == 0 {
		return err
	}
	return nil // job のハンドルは、このプロセスが終わるときに閉じる
}
