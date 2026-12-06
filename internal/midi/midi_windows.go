//go:build windows

package midi

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

type windowsServiceRegistry struct{}

func (windowsServiceRegistry) GetStart(keyPath string) (uint32, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return 0, fmt.Errorf("%w: %v", errServiceNotExist, err)
		}
		return 0, err
	}
	defer k.Close()

	val, _, err := k.GetIntegerValue("Start")
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return 0, fmt.Errorf("%w: %v", errServiceNotExist, err)
		}
		return 0, err
	}
	return uint32(val), nil
}

func (windowsServiceRegistry) SetStart(keyPath string, startValue uint32) error {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("%w: %v", errServiceNotExist, err)
		}
		return err
	}
	defer k.Close()

	return k.SetDWordValue("Start", startValue)
}

// IsMIDI2Disabled checks whether MIDI 2.0 services are currently disabled.
// Returns true if the main Midi2.MidiSrv service has Start == 4 (disabled).
func IsMIDI2Disabled() (bool, error) {
	return isMIDI2DisabledWith(windowsServiceRegistry{})
}

// DisableMIDI2 records each existing MIDI 2.0 service's original Start DWORD
// into setting.json and sets Start=4 (disabled). The classic MIDI 1.0 service
// (midisrv / Windows.MIDI.Services) is NOT touched.
func DisableMIDI2() (int, error) {
	return disableMIDI2With(windowsServiceRegistry{}, settingsStartsStore{})
}

// EnableMIDI2 restores each MIDI 2.0 service's saved original Start DWORD
// (falling back to Start=3 demand/manual when no saved value exists) and clears
// the saved map upon full restoration.
func EnableMIDI2() (int, error) {
	return enableMIDI2With(windowsServiceRegistry{}, settingsStartsStore{})
}
