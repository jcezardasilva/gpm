package msix

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
)

// TaskID is the startup task declared in msix/AppxManifest.xml.
const TaskID = "GPMStartup"

var (
	iidStartupTaskStatics = ole.NewGUID("{EE5B60BD-A148-41A7-B26E-E8B88A1E62F8}")
	iidAppInstanceStatics = ole.NewGUID("{9D11E77F-9EA6-47AF-A6EC-46784C5BA254}")
	iidAsyncInfo          = ole.NewGUID("{00000036-0000-0000-C000-000000000046}")
)

// Positions in the method tables. The first 6 are those of IInspectable.
const (
	staticsGetAsync          = 7
	taskRequestEnable        = 6
	taskDisable              = 7
	taskState                = 8
	asyncGetResults          = 8
	asyncInfoStatus          = 7
	appGetActivatedEventArgs = 7
	argsKind                 = 6
)

const (
	stateDisabledByUser   = 1
	stateEnabled          = 2
	stateDisabledByPolicy = 3
	stateEnabledByPolicy  = 4

	asyncStarted   = 0
	asyncCompleted = 1

	activationStartupTask = 1020

	asyncTimeout = 10 * time.Second
)

// invoke calls a method of a COM object by its position.
func invoke(obj *ole.IUnknown, method int, args ...uintptr) error {
	table := (*[16]uintptr)(unsafe.Pointer(obj.RawVTable))
	hr, _, _ := syscall.SyscallN(table[method], append([]uintptr{uintptr(unsafe.Pointer(obj))}, args...)...)
	if int32(hr) < 0 {
		return ole.NewError(hr)
	}
	return nil
}

// withFactory runs f with the static methods of a Windows Runtime class.
func withFactory(class string, iid *ole.GUID, f func(*ole.IUnknown) error) error {
	done := make(chan error, 1)
	go func() {
		// Its own thread, so as not to change the COM mode of any other.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		done <- func() error {
			if err := ole.RoInitialize(1); err != nil { // multithreaded
				var oe *ole.OleError
				if !errors.As(err, &oe) || oe.Code() != 1 { // S_FALSE: already done
					return err
				}
			}
			defer ole.CoUninitialize()
			factory, err := ole.RoGetActivationFactory(class, iid)
			if err != nil {
				return err
			}
			defer factory.Release()
			return f(&factory.IUnknown)
		}()
	}()
	return <-done
}

// wait blocks until an IAsyncOperation completes.
func wait(op *ole.IUnknown) error {
	disp, err := op.QueryInterface(iidAsyncInfo)
	if err != nil {
		return err
	}
	info := &disp.IUnknown
	defer info.Release()
	for end := time.Now().Add(asyncTimeout); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		var status int32
		if err := invoke(info, asyncInfoStatus, uintptr(unsafe.Pointer(&status))); err != nil {
			return err
		}
		switch status {
		case asyncStarted:
		case asyncCompleted:
			return nil
		default:
			return fmt.Errorf("the operation ended with status %d", status)
		}
	}
	return errors.New("the operation timed out")
}

func withTask(f func(task *ole.IUnknown) error) error {
	return withFactory("Windows.ApplicationModel.StartupTask", iidStartupTaskStatics, func(statics *ole.IUnknown) error {
		id, err := ole.NewHString(TaskID)
		if err != nil {
			return err
		}
		defer ole.DeleteHString(id)
		var op, task *ole.IUnknown
		if err := invoke(statics, staticsGetAsync, uintptr(id), uintptr(unsafe.Pointer(&op))); err != nil {
			return err
		}
		defer op.Release()
		if err := wait(op); err != nil {
			return err
		}
		if err := invoke(op, asyncGetResults, uintptr(unsafe.Pointer(&task))); err != nil {
			return err
		}
		defer task.Release()
		return f(task)
	})
}

// Autostart tells if the package starts with Windows.
func Autostart() (on bool, err error) {
	err = withTask(func(task *ole.IUnknown) error {
		var state int32
		err := invoke(task, taskState, uintptr(unsafe.Pointer(&state)))
		on = state == stateEnabled || state == stateEnabledByPolicy
		return err
	})
	return on, err
}

// SetAutostart changes if the package starts with Windows. Once the user turns
// it off in Windows, only they can turn it on again, also there.
func SetAutostart(on bool) error {
	return withTask(func(task *ole.IUnknown) error {
		if !on {
			return invoke(task, taskDisable)
		}
		var op *ole.IUnknown
		if err := invoke(task, taskRequestEnable, uintptr(unsafe.Pointer(&op))); err != nil {
			return err
		}
		defer op.Release()
		if err := wait(op); err != nil {
			return err
		}
		var state int32
		if err := invoke(op, asyncGetResults, uintptr(unsafe.Pointer(&state))); err != nil {
			return err
		}
		switch state {
		case stateEnabled, stateEnabledByPolicy:
			return nil
		case stateDisabledByUser:
			return errors.New("o início do GPM foi desativado no Windows. Ative em Configurações > Aplicativos > Inicialização")
		case stateDisabledByPolicy:
			return errors.New("o administrador deste computador não permite")
		}
		return fmt.Errorf("o Windows não ativou o início automático (estado %d)", state)
	})
}

// StartedWithWindows tells if Windows opened the package at login, and not the user.
func StartedWithWindows() (yes bool, err error) {
	err = withFactory("Windows.ApplicationModel.AppInstance", iidAppInstanceStatics, func(statics *ole.IUnknown) error {
		var args *ole.IUnknown
		if err := invoke(statics, appGetActivatedEventArgs, uintptr(unsafe.Pointer(&args))); err != nil {
			return err
		}
		if args == nil { // not opened by an activation
			return nil
		}
		defer args.Release()
		var kind int32
		err := invoke(args, argsKind, uintptr(unsafe.Pointer(&kind)))
		yes = kind == activationStartupTask
		return err
	})
	return yes, err
}
