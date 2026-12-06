package midi

import (
	"errors"
	"strings"
	"testing"
)

type memServiceRegistry struct {
	starts      map[string]uint32
	accessError map[string]error
}

func (m *memServiceRegistry) GetStart(keyPath string) (uint32, error) {
	if err, ok := m.accessError[keyPath]; ok {
		return 0, err
	}
	v, ok := m.starts[keyPath]
	if !ok {
		return 0, errServiceNotExist
	}
	return v, nil
}

func (m *memServiceRegistry) SetStart(keyPath string, startValue uint32) error {
	if err, ok := m.accessError[keyPath]; ok {
		return err
	}
	if _, ok := m.starts[keyPath]; !ok {
		return errServiceNotExist
	}
	m.starts[keyPath] = startValue
	return nil
}

type memStartsStore struct {
	data map[string]uint32
}

func (s *memStartsStore) Load() (map[string]uint32, error) {
	out := make(map[string]uint32, len(s.data))
	for k, v := range s.data {
		out[k] = v
	}
	return out, nil
}

func (s *memStartsStore) Save(starts map[string]uint32) error {
	if len(starts) == 0 {
		s.data = nil
		return nil
	}
	s.data = make(map[string]uint32, len(starts))
	for k, v := range starts {
		s.data[k] = v
	}
	return nil
}

func TestDisableAndEnablePreservesOriginalStartTypes(t *testing.T) {
	reg := &memServiceRegistry{
		starts: map[string]uint32{
			midi2Services[0]: 2, // Automatic
			midi2Services[1]: 3, // Manual / Demand
			midi2Services[2]: 1, // System
		},
	}
	store := &memStartsStore{}

	disabledCount, err := disableMIDI2With(reg, store)
	if err != nil {
		t.Fatalf("disableMIDI2With unexpected error: %v", err)
	}
	if disabledCount != 3 {
		t.Fatalf("disabledCount = %d, want 3", disabledCount)
	}
	for _, svc := range midi2Services[:3] {
		if reg.starts[svc] != startDisabled {
			t.Errorf("service %s Start = %d, want %d", svc, reg.starts[svc], startDisabled)
		}
	}
	if store.data[midi2Services[0]] != 2 || store.data[midi2Services[1]] != 3 || store.data[midi2Services[2]] != 1 {
		t.Fatalf("unexpected saved original starts: %+v", store.data)
	}

	// Second disable must not overwrite original Start values with 4 (disabled).
	if _, err := disableMIDI2With(reg, store); err != nil {
		t.Fatalf("second disableMIDI2With unexpected error: %v", err)
	}
	if store.data[midi2Services[0]] != 2 {
		t.Fatalf("second disable clobbered original Start: %+v", store.data)
	}

	// Add a service without a saved value to verify fallback to Start=3.
	reg.starts[midi2Services[3]] = startDisabled

	enabledCount, err := enableMIDI2With(reg, store)
	if err != nil {
		t.Fatalf("enableMIDI2With unexpected error: %v", err)
	}
	if enabledCount != 4 {
		t.Fatalf("enabledCount = %d, want 4", enabledCount)
	}
	if reg.starts[midi2Services[0]] != 2 {
		t.Errorf("expected Midi2.MidiSrv restored to 2, got %d", reg.starts[midi2Services[0]])
	}
	if reg.starts[midi2Services[1]] != 3 {
		t.Errorf("expected Midi2.BS2UMP restored to 3, got %d", reg.starts[midi2Services[1]])
	}
	if reg.starts[midi2Services[2]] != 1 {
		t.Errorf("expected Midi2.UMP2BS restored to 1, got %d", reg.starts[midi2Services[2]])
	}
	if reg.starts[midi2Services[3]] != startDemand {
		t.Errorf("expected unsaved service fallback to 3, got %d", reg.starts[midi2Services[3]])
	}
	if store.data != nil {
		t.Fatalf("expected saved starts map cleared after full restore, got %+v", store.data)
	}
}

func TestDisableAndEnablePropagateAccessDenied(t *testing.T) {
	accessDenied := errors.New("access is denied")
	reg := &memServiceRegistry{
		starts: map[string]uint32{
			midi2Services[1]: 3,
		},
		accessError: map[string]error{
			midi2Services[0]: accessDenied,
		},
	}
	store := &memStartsStore{}

	count, err := disableMIDI2With(reg, store)
	if err == nil {
		t.Fatal("expected access denied error to be propagated, got nil")
	}
	if !strings.Contains(err.Error(), "access is denied") {
		t.Fatalf("expected access denied in error, got: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 accessible service disabled, got %d", count)
	}

	// Partial restore failure must propagate error and keep saved starts map intact.
	_, err = enableMIDI2With(reg, store)
	if err == nil || !strings.Contains(err.Error(), "access is denied") {
		t.Fatalf("expected access denied error on enable, got: %v", err)
	}
	if store.data[midi2Services[1]] != 3 {
		t.Fatalf("saved starts should remain intact after partial restore failure, got %+v", store.data)
	}
}
