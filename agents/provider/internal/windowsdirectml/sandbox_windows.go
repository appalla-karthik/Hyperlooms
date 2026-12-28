//go:build windows

package windowsdirectml

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Only stage the app's own managed runtime. Never retry on the host.
func PrepareCircle(ctx context.Context, model, gpu string) (*CircleWorker, error) {
	python, err := SelectedManagedRuntime()
	if err != nil || python == "" {
		return nil, errors.New("Circle requires managed Python")
	}
	b, err := newCircleBox()
	if err != nil {
		return nil, err
	}
	if err = b.stage(ctx, filepath.Dir(python)); err != nil {
		return nil, errors.Join(err, b.close())
	}
	script, repository := approvedRecipe, BuiltinRepository
	if model == Intel620Model {
		script, repository = intelRecipe, IntelRepository
	}
	invoke := func(ctx context.Context, mode string, data []byte) ([]byte, error) {
		return b.invoke(ctx, []string{filepath.Join(b.root, "python.exe"), "-I", "-B", "-c", script, mode}, data)
	}
	worker, err := newCircleWorker(ctx, model, gpu, repository, invoke, b.close)
	if err != nil {
		return nil, errors.Join(err, b.close())
	}
	return worker, nil
}

// One disposable AppContainer for one fixed Preview Circle grant. No access
// changes to the provider's installed interpreter, working tree or profile.
type circleBox struct {
	name *uint16
	sid  *windows.SID
	root string
}

var (
	userenv       = windows.NewLazySystemDLL("userenv.dll")
	createProfile = userenv.NewProc("CreateAppContainerProfile")
	deleteProfile = userenv.NewProc("DeleteAppContainerProfile")
)

func newCircleBox() (*circleBox, error) {
	if runtime.GOARCH != "amd64" || createProfile.Find() != nil || deleteProfile.Find() != nil {
		return nil, errors.New("AppContainer requires Windows x64")
	}
	name, _ := windows.UTF16PtrFromString("Hyperlooms.Trial." + rand.Text())
	b := &circleBox{name: name}
	hr, _, _ := createProfile.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(name)), 0, 0, uintptr(unsafe.Pointer(&b.sid)))
	runtime.KeepAlive(name)
	if hr != 0 || b.sid == nil {
		return nil, fmt.Errorf("create isolated profile: %#x", hr)
	}
	if err := b.createDirectory(); err != nil {
		return nil, errors.Join(err, b.close())
	}
	return b, nil
}

func (b *circleBox) createDirectory() error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	// Explicit, protected DACL. Only the provider and SYSTEM can modify the
	// staged executable. The random package SID inherits read + execute.
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;GRGX;;;" + b.sid.String() + ")")
	if err != nil {
		return err
	}
	temp, err := filepath.Abs(os.TempDir())
	if err != nil {
		return err
	}
	root := filepath.Join(temp, "hl-box-"+rand.Text())
	path, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	if err = windows.CreateDirectory(path, &sa); err != nil {
		return err
	}
	b.root = root
	return nil
}

func (b *circleBox) close() error {
	var err error
	if b.root != "" {
		err = os.RemoveAll(b.root)
	}
	hr, _, _ := deleteProfile.Call(uintptr(unsafe.Pointer(b.name)))
	if hr != 0 {
		err = errors.Join(err, fmt.Errorf("delete isolated profile: %#x", hr))
	}
	return errors.Join(err, windows.FreeSid(b.sid))
}

// Stage only the managed interpreter. Reject links and junctions, bound
// temporary disk consumption and observe cancellation between files.
func (b *circleBox) stage(ctx context.Context, source string) error {
	const limit = 2 << 30
	free, err := availableDiskBytes(b.root)
	if err != nil || free < limit {
		return errors.New("need 2 GiB free for isolated runtime")
	}
	var total int64
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		attrs, ok := info.Sys().(*syscall.Win32FileAttributeData)
		if !ok || attrs.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return errors.New("runtime links are not allowed")
		}
		rel, err := filepath.Rel(source, path)
		if err != nil || !filepath.IsLocal(rel) {
			return errors.New("invalid runtime path")
		}
		dest := filepath.Join(b.root, rel)
		if entry.IsDir() {
			if rel == "." {
				return nil
			}
			// Build headers, static import libraries and package installers
			// are unnecessary for the pinned inference/training scripts.
			switch filepath.ToSlash(rel) {
			case "include", "libs", "Lib/ensurepip", "Lib/site-packages/pip", "Lib/site-packages/torch/include":
				return filepath.SkipDir
			}
			return os.Mkdir(dest, 0700)
		}
		if !info.Mode().IsRegular() || info.Size() > limit-total {
			return errors.New("invalid runtime file or size")
		}
		total += info.Size()
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, copyErr := io.CopyN(out, stagingReader{ctx, in}, info.Size())
		return errors.Join(copyErr, out.Close())
	})
}

// Check cancellation between chunks, including inside large runtime DLLs.
type stagingReader struct {
	ctx context.Context
	src io.Reader
}

func (r stagingReader) Read(buf []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(buf)
}

// SECURITY_CAPABILITIES, with no network, device or filesystem capabilities.
type securityCapabilities struct {
	sid             *windows.SID
	capabilities    *windows.SIDAndAttributes
	count, reserved uint32
}

func (b *circleBox) verify(process windows.Handle) error {
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	const tokenIsAppContainer, tokenCapabilities, tokenAppContainerSID = 29, 30, 31
	var buf [128]uintptr
	var size uint32
	ptr := unsafe.Pointer(&buf[0])
	for _, class := range []uint32{tokenIsAppContainer, tokenCapabilities, tokenAppContainerSID} {
		if err := windows.GetTokenInformation(token, class, (*byte)(ptr), uint32(unsafe.Sizeof(buf)), &size); err != nil {
			return err
		}
		if (class == tokenIsAppContainer && *(*uint32)(ptr) != 1) ||
			(class == tokenCapabilities && *(*uint32)(ptr) != 0) ||
			(class == tokenAppContainerSID && (buf[0] == 0 || !b.sid.Equals(*(**windows.SID)(ptr)))) {
			return errors.New("unexpected sandbox process token")
		}
	}
	return nil
}

// JOBOBJECT_CPU_RATE_CONTROL_INFORMATION, in hundredths of one percent.
type cpuRateLimit struct{ Flags, Rate uint32 }

const cpuEnableHardCap = 0x1 | 0x4
const circleCPURate = 5000

func newSandboxJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS | windows.JOB_OBJECT_LIMIT_JOB_MEMORY
	limits.BasicLimitInformation.ActiveProcessLimit = 1
	limits.JobMemoryLimit = 2 << 30
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err == nil {
		cpu := cpuRateLimit{Flags: cpuEnableHardCap, Rate: circleCPURate}
		_, err = windows.SetInformationJobObject(job, windows.JobObjectCpuRateControlInformation, uintptr(unsafe.Pointer(&cpu)), uint32(unsafe.Sizeof(cpu)))
	}
	if err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

// Both the job and the package identity apply at creation. A suspended
// process must pass the token check before any user code can execute.
func (b *circleBox) launch(job windows.Handle, args []string, files ...*os.File) (windows.ProcessInformation, error) {
	var pi windows.ProcessInformation
	attrs, err := windows.NewProcThreadAttributeList(3)
	if err != nil {
		return pi, err
	}
	defer attrs.Delete()
	var handles [3]windows.Handle
	self := windows.CurrentProcess()
	for i, f := range files {
		if err = windows.DuplicateHandle(self, windows.Handle(f.Fd()), self, &handles[i], 0, true, windows.DUPLICATE_SAME_ACCESS); err != nil {
			return pi, err
		}
		defer windows.CloseHandle(handles[i])
	}
	const securityCaps, jobList = 0x20009, 0x2000d
	caps := securityCapabilities{sid: b.sid}
	if err = attrs.Update(securityCaps, unsafe.Pointer(&caps), unsafe.Sizeof(caps)); err != nil {
		return pi, err
	}
	if err = attrs.Update(jobList, unsafe.Pointer(&job), unsafe.Sizeof(job)); err != nil {
		return pi, err
	}
	if err = attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), unsafe.Sizeof(handles)); err != nil {
		return pi, err
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = windows.STARTF_USESTDHANDLES
	si.StdInput, si.StdOutput, si.StdErr = handles[0], handles[1], handles[2]
	sys, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return pi, err
	}
	env := []uint16{}
	for _, v := range []string{"LOCALAPPDATA=" + os.Getenv("LOCALAPPDATA"), "OMP_NUM_THREADS=1", "PATH=" + b.root + ";" + filepath.Join(sys, "System32"), "SystemRoot=" + sys, "WINDIR=" + sys} {
		value, err := windows.UTF16FromString(v)
		if err != nil {
			return pi, err
		}
		env = append(env, value...)
	}
	env = append(env, 0)
	exe, err := windows.UTF16PtrFromString(args[0])
	if err != nil {
		return pi, err
	}
	cmd, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return pi, err
	}
	cwd, err := windows.UTF16PtrFromString(b.root)
	if err != nil {
		return pi, err
	}
	flags := uint32(windows.CREATE_SUSPENDED | windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_NO_WINDOW | windows.CREATE_UNICODE_ENVIRONMENT)
	err = windows.CreateProcess(exe, cmd, nil, nil, true, flags, &env[0], cwd, &si.StartupInfo, &pi)
	return pi, err
}

func (b *circleBox) invoke(ctx context.Context, args []string, input []byte) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	job, err := newSandboxJob()
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(job)
	stdin, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer stdin.Close()
	defer writer.Close()
	reader, stdout, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	defer stdout.Close()
	stderr, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return nil, err
	}
	defer stderr.Close()
	pi, err := b.launch(job, args, stdin, stdout, stderr)
	if err != nil {
		return nil, fmt.Errorf("create sandbox process: %w", err)
	}
	defer windows.CloseHandle(pi.Process)
	defer windows.CloseHandle(pi.Thread)
	stdin.Close()
	stdout.Close()
	if err = b.verify(pi.Process); err == nil {
		err = ctx.Err()
	}
	if err == nil {
		_, err = windows.ResumeThread(pi.Thread)
	}
	if err != nil {
		windows.TerminateProcess(pi.Process, 1)
		windows.WaitForSingleObject(pi.Process, 5000)
		return nil, err
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(done)
		windows.TerminateJobObject(job, 1)
	})
	written := make(chan error, 1)
	go func() {
		_, err := writer.Write(input)
		writer.Close()
		written <- err
	}()
	output, readErr := io.ReadAll(io.LimitReader(reader, 16385))
	if readErr != nil || len(output) > 16384 {
		windows.TerminateJobObject(job, 1)
	}
	_, err = windows.WaitForSingleObject(pi.Process, windows.INFINITE)
	if !stop() {
		<-done
	}
	writeErr := <-written
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var code uint32
	if err != nil || windows.GetExitCodeProcess(pi.Process, &code) != nil || code != 0 || readErr != nil || writeErr != nil || len(output) == 0 || len(output) > 16384 {
		return nil, fmt.Errorf("isolated worker failed (exit %#x)", code)
	}
	return output, nil
}
