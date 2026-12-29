//go:build !windows

package launch

import "errors"

// setPlatform は、Windows でない所の口。アプリは Windows だけにあり、launcher はここまで来る前に、JSON だけを渡すよう案内して終わる。
func setPlatform(d *Deps) {
	d.AppVersion = func(string) (string, error) { return "", errors.ErrUnsupported }
	d.Lock = func(string) (func(), error) { return nil, errors.ErrUnsupported }
	d.Ancestors = func() ([]Proc, error) { return nil, errors.ErrUnsupported }
	d.Alive = func(Proc) bool { return false }
	d.Console = func(Proc) (uint32, error) { return 0, errors.ErrUnsupported }
	d.Watch = func([]Proc) (<-chan struct{}, error) { return nil, errors.ErrUnsupported }
	d.StartWindow = func(Window) (Proc, error) { return Proc{}, errors.ErrUnsupported }
	d.Contain = func() error { return errors.ErrUnsupported }
}
