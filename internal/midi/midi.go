package midi

import (
	"EngineTools/internal/storage"
	"errors"
	"fmt"
)

// MIDI 2.0 driver service registry paths (Windows 11 24H2+).
// Disabling these does NOT affect the classic Windows MIDI 1.0 service (midisrv / Windows MIDI).
var midi2Services = []string{
	`SYSTEM\CurrentControlSet\Services\Midi2.MidiSrv`,
	`SYSTEM\CurrentControlSet\Services\Midi2.BS2UMP`,
	`SYSTEM\CurrentControlSet\Services\Midi2.UMP2BS`,
	`SYSTEM\CurrentControlSet\Services\Midi2.KSTransport`,
	`SYSTEM\CurrentControlSet\Services\Midi2.VirtualMidi`,
	`SYSTEM\CurrentControlSet\Services\Midi2.DiagTransport`,
	`SYSTEM\CurrentControlSet\Services\Midi2.KSAbstraction`,
	`SYSTEM\CurrentControlSet\Services\Midi2.NetworkMidi`,
}

const (
	// startDisabled marks a driver as disabled (won't load).
	startDisabled uint32 = 4
	// startDemand marks a driver as manual/demand-start (fallback when no saved value exists).
	startDemand uint32 = 3
)

var errServiceNotExist = errors.New("service does not exist")

type serviceRegistry interface {
	GetStart(keyPath string) (uint32, error)
	SetStart(keyPath string, startValue uint32) error
}

type startsStore interface {
	Load() (map[string]uint32, error)
	Save(starts map[string]uint32) error
}

type settingsStartsStore struct{}

func (settingsStartsStore) Load() (map[string]uint32, error) {
	s, err := storage.ReadSettings()
	if err != nil {
		return nil, err
	}
	if len(s.MIDI2OriginalStarts) == 0 {
		return map[string]uint32{}, nil
	}
	out := make(map[string]uint32, len(s.MIDI2OriginalStarts))
	for k, v := range s.MIDI2OriginalStarts {
		out[k] = v
	}
	return out, nil
}

func (settingsStartsStore) Save(starts map[string]uint32) error {
	return storage.UpdateSettings(func(s *storage.Settings) {
		if len(starts) == 0 {
			s.MIDI2OriginalStarts = nil
			return
		}
		cp := make(map[string]uint32, len(starts))
		for k, v := range starts {
			cp[k] = v
		}
		s.MIDI2OriginalStarts = cp
	})
}

func isMIDI2DisabledWith(reg serviceRegistry) (bool, error) {
	val, err := reg.GetStart(midi2Services[0])
	if err != nil {
		if errors.Is(err, errServiceNotExist) {
			return false, fmt.Errorf("MIDI 2.0 not found")
		}
		return false, fmt.Errorf("failed to read MIDI 2.0 service Start value: %w", err)
	}
	return val == startDisabled, nil
}

func disableMIDI2With(reg serviceRegistry, store startsStore) (int, error) {
	saved, err := store.Load()
	if err != nil {
		return 0, fmt.Errorf("failed to load saved MIDI 2.0 start types: %w", err)
	}
	if saved == nil {
		saved = make(map[string]uint32)
	}

	var (
		toDisable []string
		errs      []error
		dirty     bool
	)

	for _, path := range midi2Services {
		orig, err := reg.GetStart(path)
		if err != nil {
			if errors.Is(err, errServiceNotExist) {
				continue
			}
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		if _, exists := saved[path]; !exists && orig != startDisabled {
			saved[path] = orig
			dirty = true
		}
		toDisable = append(toDisable, path)
	}

	if dirty {
		if err := store.Save(saved); err != nil {
			return 0, fmt.Errorf("failed to persist original MIDI 2.0 start types: %w", err)
		}
	}

	count := 0
	for _, path := range toDisable {
		if err := reg.SetStart(path, startDisabled); err != nil {
			if errors.Is(err, errServiceNotExist) {
				continue
			}
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		count++
	}

	if len(errs) > 0 {
		return count, fmt.Errorf("failed to disable MIDI 2.0 services: %w", errors.Join(errs...))
	}
	if count == 0 {
		return 0, fmt.Errorf("no MIDI 2.0 services found on this system")
	}
	return count, nil
}

func enableMIDI2With(reg serviceRegistry, store startsStore) (int, error) {
	saved, err := store.Load()
	if err != nil || saved == nil {
		saved = map[string]uint32{}
	}

	count := 0
	var errs []error
	for _, path := range midi2Services {
		target := startDemand
		if orig, ok := saved[path]; ok && orig != startDisabled {
			target = orig
		}
		if err := reg.SetStart(path, target); err != nil {
			if errors.Is(err, errServiceNotExist) {
				continue
			}
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		count++
	}

	if len(errs) > 0 {
		return count, fmt.Errorf("failed to enable MIDI 2.0 services: %w", errors.Join(errs...))
	}
	if count == 0 {
		return 0, fmt.Errorf("no MIDI 2.0 services found on this system")
	}

	if len(saved) > 0 {
		if err := store.Save(nil); err != nil {
			return count, fmt.Errorf("MIDI 2.0 services restored, but failed to clear saved start types: %w", err)
		}
	}
	return count, nil
}
